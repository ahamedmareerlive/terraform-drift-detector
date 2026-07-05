package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

// MockCloudState represents the schema of our mock_cloud.json file.
type MockCloudState struct {
	Resources map[string]map[string]map[string]any `json:"resources"` // ResourceType -> ID -> Attributes
}

// MockProvider is a CloudProvider that simulates a cloud by reading from a local JSON file.
type MockProvider struct {
	mu        sync.RWMutex
	filePath  string
	mockState *MockCloudState
}

// NewMockProvider creates a new MockProvider.
func NewMockProvider(filePath string) (*MockProvider, error) {
	p := &MockProvider{filePath: filePath}
	if err := p.reload(); err != nil {
		return nil, err
	}
	return p, nil
}

// reload reads and parses the mock_cloud.json file.
func (p *MockProvider) reload() error {
	p.mu.Lock()
	defer p.mu.Unlock()

	file, err := os.Open(p.filePath)
	if err != nil {
		return fmt.Errorf("failed to open mock cloud file %s: %w", p.filePath, err)
	}
	defer file.Close()

	var state MockCloudState
	if err := json.NewDecoder(file).Decode(&state); err != nil {
		return fmt.Errorf("failed to parse mock cloud JSON: %w", err)
	}

	p.mockState = &state
	return nil
}

// FetchResource satisfies the CloudProvider interface.
func (p *MockProvider) FetchResource(ctx context.Context, resourceType string, id string) (map[string]any, error) {
	// Proactively reload from disk on each fetch to catch user modifications in mock_cloud.json
	if err := p.reload(); err != nil {
		return nil, err
	}

	p.mu.RLock()
	defer p.mu.RUnlock()

	if p.mockState == nil || p.mockState.Resources == nil {
		return nil, ResourceNotFoundError{Type: resourceType, ID: id}
	}

	typeMap, exists := p.mockState.Resources[resourceType]
	if !exists {
		return nil, ResourceNotFoundError{Type: resourceType, ID: id}
	}

	attributes, exists := typeMap[id]
	if !exists {
		return nil, ResourceNotFoundError{Type: resourceType, ID: id}
	}

	// Return a copy to avoid external mutations
	copiedAttributes := make(map[string]any)
	for k, v := range attributes {
		copiedAttributes[k] = v
	}

	return copiedAttributes, nil
}

// ListResources satisfies the CloudProvider interface for listing mock resources.
func (p *MockProvider) ListResources(ctx context.Context, resourceType string) ([]string, error) {
	if err := p.reload(); err != nil {
		return nil, err
	}

	p.mu.RLock()
	defer p.mu.RUnlock()

	if p.mockState == nil || p.mockState.Resources == nil {
		return nil, nil
	}

	typeMap, exists := p.mockState.Resources[resourceType]
	if !exists {
		return nil, nil
	}

	var ids []string
	for id := range typeMap {
		ids = append(ids, id)
	}

	return ids, nil
}
