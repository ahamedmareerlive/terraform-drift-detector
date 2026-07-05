package state

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"

	"terraform-drift-detector/pkg/models"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

// StateReader defines the contract to read a Terraform state file.
type StateReader interface {
	ReadState(ctx context.Context) (*models.State, error)
}

// LocalStateReader reads Terraform state from a local file path.
type LocalStateReader struct {
	FilePath string
}

// NewLocalStateReader creates a new LocalStateReader.
func NewLocalStateReader(filePath string) *LocalStateReader {
	return &LocalStateReader{FilePath: filePath}
}

// ReadState reads and parses the local state file.
func (r *LocalStateReader) ReadState(ctx context.Context) (*models.State, error) {
	file, err := os.Open(r.FilePath)
	if err != nil {
		return nil, fmt.Errorf("failed to open local state file: %w", err)
	}
	defer file.Close()

	var state models.State
	if err := json.NewDecoder(file).Decode(&state); err != nil {
		return nil, fmt.Errorf("failed to decode state JSON: %w", err)
	}

	return &state, nil
}

// S3StateReader reads Terraform state from an AWS S3 bucket.
type S3StateReader struct {
	Bucket string
	Key    string
	Region string
}

// NewS3StateReader creates a new S3StateReader.
func NewS3StateReader(bucket, key, region string) *S3StateReader {
	if region == "" {
		region = "us-east-1"
	}
	return &S3StateReader{
		Bucket: bucket,
		Key:    key,
		Region: region,
	}
}

// ReadState reads and parses the state file stored in S3.
func (r *S3StateReader) ReadState(ctx context.Context) (*models.State, error) {
	cfg, err := config.LoadDefaultConfig(ctx, config.WithRegion(r.Region))
	if err != nil {
		return nil, fmt.Errorf("failed to load AWS configuration for state reader: %w", err)
	}

	client := s3.NewFromConfig(cfg)
	resp, err := client.GetObject(ctx, &s3.GetObjectInput{
		Bucket: aws.String(r.Bucket),
		Key:    aws.String(r.Key),
	})
	if err != nil {
		return nil, fmt.Errorf("failed to fetch state file from S3: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("failed to read state file payload from S3 response: %w", err)
	}

	var state models.State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("failed to parse S3 state JSON: %w", err)
	}

	return &state, nil
}

// ParseStateURI parses a state location string (e.g. file path or s3:// URL) and returns the corresponding reader.
func ParseStateURI(uri string) (StateReader, error) {
	if strings.HasPrefix(uri, "s3://") {
		parsed, err := url.Parse(uri)
		if err != nil {
			return nil, fmt.Errorf("invalid S3 URI: %w", err)
		}
		bucket := parsed.Host
		key := strings.TrimPrefix(parsed.Path, "/")
		if bucket == "" || key == "" {
			return nil, fmt.Errorf("invalid S3 URI format, expected s3://<bucket>/<key>")
		}
		// Look for optional region query parameter (e.g., s3://mybucket/state.tfstate?region=us-west-2)
		region := parsed.Query().Get("region")
		return NewS3StateReader(bucket, key, region), nil
	}

	// Default to local file reader
	return NewLocalStateReader(uri), nil
}
