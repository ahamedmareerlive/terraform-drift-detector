package provider

import (
	"context"
	"fmt"
)

// CloudProvider defines the interface for interacting with various cloud provider APIs to fetch resource details.
type CloudProvider interface {
	// FetchResource queries the cloud provider API to get the current state of a resource.
	// It returns the resource attributes as a map[string]any.
	// If the resource does not exist, it should return a nil map and nil error, or a specific not-found error.
	FetchResource(ctx context.Context, resourceType string, id string) (map[string]any, error)

	// ListResources queries the cloud provider API to list all resource IDs of a given resource type.
	ListResources(ctx context.Context, resourceType string) ([]string, error)
}

// IsNotFoundError returns true if the error indicates that the resource does not exist in the cloud.
type IsNotFoundError interface {
	NotFound() bool
}

// ResourceNotFoundError is returned when a resource is not found in the cloud.
type ResourceNotFoundError struct {
	Type string
	ID   string
}

func (e ResourceNotFoundError) Error() string {
	return fmt.Sprintf("resource %s with ID %s not found in cloud", e.Type, e.ID)
}

// NotFound implements IsNotFoundError.
func (e ResourceNotFoundError) NotFound() bool {
	return true
}
