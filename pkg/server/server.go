package server

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"sync"
	"time"

	"terraform-drift-detector/pkg/detector"
	"terraform-drift-detector/pkg/models"
	"terraform-drift-detector/pkg/provider"
	"terraform-drift-detector/pkg/state"
)

// WebFS embeds the static web assets
//
//go:embed all:web
var webFS embed.FS

// Server hosts the HTTP API and dashboard.
type Server struct {
	port         int
	stateURI     string
	providerType string
	mockCloudPath string
	awsRegion    string
	
	detectorMu   sync.Mutex
	reportsMu    sync.RWMutex
	reports      []*models.DriftReport
}

// NewServer creates a new Server instance.
func NewServer(port int, stateURI, providerType, mockCloudPath, awsRegion string) *Server {
	return &Server{
		port:          port,
		stateURI:      stateURI,
		providerType:  providerType,
		mockCloudPath: mockCloudPath,
		awsRegion:     awsRegion,
		reports:       make([]*models.DriftReport, 0),
	}
}

// Start boots the HTTP server and runs an initial scan.
func (s *Server) Start(ctx context.Context) error {
	// Run initial scan in the background
	go func() {
		fmt.Println("Running initial drift detection scan...")
		if _, err := s.runScan(ctx); err != nil {
			fmt.Printf("Initial scan error: %v\n", err)
		} else {
			fmt.Println("Initial scan completed successfully.")
		}
	}()

	mux := http.NewServeMux()

	// API endpoints
	mux.HandleFunc("/api/config", s.handleConfig)
	mux.HandleFunc("/api/scans", s.handleScans)
	mux.HandleFunc("/api/scans/run", s.handleRunScan)

	// Embed static file server
	webSubFS, err := fs.Sub(webFS, "web")
	if err != nil {
		return fmt.Errorf("failed to locate embedded web files: %w", err)
	}
	fileServer := http.FileServer(http.FS(webSubFS))
	mux.Handle("/", fileServer)

	server := &http.Server{
		Addr:    fmt.Sprintf(":%d", s.port),
		Handler: mux,
	}

	fmt.Printf("Starting drift detector dashboard on http://localhost:%d\n", s.port)
	
	// Graceful shutdown listener
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		server.Shutdown(shutdownCtx)
	}()

	if err := server.ListenAndServe(); err != http.ErrServerClosed {
		return err
	}
	return nil
}

func (s *Server) runScan(ctx context.Context) (*models.DriftReport, error) {
	s.detectorMu.Lock()
	defer s.detectorMu.Unlock()

	// Parse state reader
	reader, err := state.ParseStateURI(s.stateURI)
	if err != nil {
		return nil, fmt.Errorf("invalid state source: %w", err)
	}

	// Initialize providers
	providers := make(map[string]provider.CloudProvider)
	
	if s.providerType == "mock" || s.providerType == "" {
		mockP, err := provider.NewMockProvider(s.mockCloudPath)
		if err != nil {
			return nil, fmt.Errorf("failed to init mock provider: %w", err)
		}
		providers["mock"] = mockP
		providers["aws"] = mockP // Direct AWS to mock for local testing
	} else if s.providerType == "aws" {
		awsP, err := provider.NewAWSProvider(ctx, s.awsRegion)
		if err != nil {
			return nil, fmt.Errorf("failed to init aws provider: %w", err)
		}
		providers["aws"] = awsP
	} else {
		return nil, fmt.Errorf("unsupported provider: %s", s.providerType)
	}

	det := detector.NewDetector(reader, providers)
	report, err := det.Run(ctx)
	if err != nil {
		return nil, err
	}

	s.reportsMu.Lock()
	// Limit report history to 50
	if len(s.reports) >= 50 {
		s.reports = s.reports[1:]
	}
	s.reports = append(s.reports, report)
	s.reportsMu.Unlock()

	return report, nil
}

// JSON helper
func respondWithJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(payload)
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	config := map[string]any{
		"state_uri":     s.stateURI,
		"provider":      s.providerType,
		"mock_cloud":    s.mockCloudPath,
		"aws_region":    s.awsRegion,
		"server_time":   time.Now(),
	}
	respondWithJSON(w, http.StatusOK, config)
}

func (s *Server) handleScans(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	s.reportsMu.RLock()
	defer s.reportsMu.RUnlock()
	respondWithJSON(w, http.StatusOK, s.reports)
}

func (s *Server) handleRunScan(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
		return
	}
	report, err := s.runScan(r.Context())
	if err != nil {
		respondWithJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	respondWithJSON(w, http.StatusOK, report)
}
