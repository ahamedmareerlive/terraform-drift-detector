package models

// State represents a Terraform v4 state file.
type State struct {
	Version          int             `json:"version"`
	TerraformVersion string          `json:"terraform_version"`
	Serial           int             `json:"serial"`
	Lineage          string          `json:"lineage"`
	Resources        []ResourceState `json:"resources"`
}

// ResourceState represents a resource block in the state.
type ResourceState struct {
	Mode      string             `json:"mode"`
	Type      string             `json:"type"`
	Name      string             `json:"name"`
	Provider  string             `json:"provider"`
	Instances []ResourceInstance `json:"instances"`
}

// ResourceInstance represents an instance of a resource in the state.
type ResourceInstance struct {
	SchemaVersion uint32         `json:"schema_version"`
	Attributes    map[string]any `json:"attributes"`
}
