package models

import "time"

// ResourceStatus represents the drift status of a resource.
type ResourceStatus string

const (
	StatusInSync    ResourceStatus = "IN_SYNC"
	StatusDrifted   ResourceStatus = "DRIFTED"
	StatusDeleted   ResourceStatus = "DELETED"
	StatusUnmanaged ResourceStatus = "UNMANAGED"
)

// Diff represents a single attribute drift.
type Diff struct {
	Path     string `json:"path"`
	Expected any    `json:"expected"`
	Actual   any    `json:"actual"`
}

// ResourceDrift represents the status and differences for a single resource.
type ResourceDrift struct {
	Type        string         `json:"type"`
	Name        string         `json:"name"`
	ID          string         `json:"id"`
	Provider    string         `json:"provider"`
	Status      ResourceStatus `json:"status"`
	Differences []Diff         `json:"differences,omitempty"`
}

// DriftReport represents a collection of drift checks.
type DriftReport struct {
	Timestamp        time.Time       `json:"timestamp"`
	TotalResources   int             `json:"total_resources"`
	InSyncCount      int             `json:"in_sync_count"`
	DriftedCount     int             `json:"drifted_count"`
	DeletedCount     int             `json:"deleted_count"`
	UnmanagedCount   int             `json:"unmanaged_count"`
	InSyncPercentage float64         `json:"in_sync_percentage"`
	Resources        []ResourceDrift `json:"resources"`
}
