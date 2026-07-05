package detector

import (
	"context"
	"fmt"
	"math"
	"reflect"
	"strings"
	"time"

	"terraform-drift-detector/pkg/models"
	"terraform-drift-detector/pkg/provider"
	"terraform-drift-detector/pkg/state"
)

// Detector orchestrates the drift detection process.
type Detector struct {
	stateReader state.StateReader
	providers   map[string]provider.CloudProvider
}

// NewDetector creates a new Detector instance.
func NewDetector(reader state.StateReader, providers map[string]provider.CloudProvider) *Detector {
	return &Detector{
		stateReader: reader,
		providers:   providers,
	}
}

// Run executes the drift detection scan.
func (d *Detector) Run(ctx context.Context) (*models.DriftReport, error) {
	tfState, err := d.stateReader.ReadState(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to read terraform state: %w", err)
	}

	report := &models.DriftReport{
		Timestamp: time.Now(),
	}

	// Maps to track expected resources for unmanaged discovery
	expectedIDs := make(map[string]map[string]bool)
	resourceProviders := make(map[string]string)
	resourceCloudProviders := make(map[string]provider.CloudProvider)

	for _, resource := range tfState.Resources {
		// Only check managed resources (skip data sources)
		if resource.Mode != "managed" {
			continue
		}

		// Resolve provider key (e.g. from 'provider["registry.terraform.io/hashicorp/aws"]' to 'aws')
		provName := parseProviderName(resource.Provider)
		
		// Fallback lookup: if mock is registered, we can route all to mock for local testing
		cp, ok := d.providers[provName]
		if !ok {
			// Check if we have a default "mock" provider registered
			if mockCP, hasMock := d.providers["mock"]; hasMock {
				cp = mockCP
			} else {
				// No provider configured for this resource type, skip or record warning
				continue
			}
		}

		// Initialize maps for this type
		if expectedIDs[resource.Type] == nil {
			expectedIDs[resource.Type] = make(map[string]bool)
			resourceProviders[resource.Type] = provName
			resourceCloudProviders[resource.Type] = cp
		}

		for _, inst := range resource.Instances {
			idVal, exists := inst.Attributes["id"]
			if !exists || idVal == nil {
				continue
			}
			idStr, ok := idVal.(string)
			if !ok || idStr == "" {
				continue
			}

			// Record expected ID for unmanaged check
			expectedIDs[resource.Type][idStr] = true
			report.TotalResources++

			// Fetch actual resource from Cloud Provider
			actualAttrs, err := cp.FetchResource(ctx, resource.Type, idStr)

			var resDrift models.ResourceDrift
			resDrift.Type = resource.Type
			resDrift.Name = resource.Name
			resDrift.ID = idStr
			resDrift.Provider = provName

			if err != nil {
				if _, isNotFound := err.(provider.ResourceNotFoundError); isNotFound {
					resDrift.Status = models.StatusDeleted
					report.DeletedCount++
					report.Resources = append(report.Resources, resDrift)
					continue
				}
				// Log other system errors, but continue scanning other resources
				fmt.Printf("Error fetching resource %s (%s): %v\n", resource.Type, idStr, err)
				continue
			}

			// Compare state attributes against actual cloud attributes.
			// We only compare keys that the cloud provider returned to avoid false positives.
			diffs := compareAttributes("", inst.Attributes, actualAttrs)

			if len(diffs) > 0 {
				resDrift.Status = models.StatusDrifted
				resDrift.Differences = diffs
				report.DriftedCount++
			} else {
				resDrift.Status = models.StatusInSync
				report.InSyncCount++
			}

			report.Resources = append(report.Resources, resDrift)
		}
	}

	// Scan for unmanaged resources (exists in cloud but not present in state)
	for resourceType, expectedSet := range expectedIDs {
		cp := resourceCloudProviders[resourceType]
		provName := resourceProviders[resourceType]

		cloudIDs, err := cp.ListResources(ctx, resourceType)
		if err != nil {
			fmt.Printf("Warning: failed to list resources for type %s: %v\n", resourceType, err)
			continue
		}

		for _, cloudID := range cloudIDs {
			if !expectedSet[cloudID] {
				// Fetch actual resource attributes to try and extract a friendly name tag
				actualAttrs, err := cp.FetchResource(ctx, resourceType, cloudID)

				var resDrift models.ResourceDrift
				resDrift.Type = resourceType
				resDrift.ID = cloudID
				resDrift.Provider = provName
				resDrift.Status = models.StatusUnmanaged
				
				resDrift.Name = "(Unmanaged)"
				if err == nil && actualAttrs != nil {
					// Check if there's a Name tag
					if tags, hasTags := actualAttrs["tags"].(map[string]any); hasTags {
						if nameTag, hasName := tags["Name"].(string); hasName {
							resDrift.Name = nameTag
						}
					}
				}

				report.UnmanagedCount++
				report.Resources = append(report.Resources, resDrift)
			}
		}
	}

	if report.TotalResources > 0 {
		report.InSyncPercentage = float64(report.InSyncCount) / float64(report.TotalResources) * 100
	} else {
		report.InSyncPercentage = 100.0
	}

	return report, nil
}

// parseProviderName parses provider strings like 'provider["registry.terraform.io/hashicorp/aws"]' and returns 'aws'.
func parseProviderName(providerStr string) string {
	parts := strings.Split(providerStr, "/")
	lastPart := parts[len(parts)-1]
	// Remove trailing characters like `"]`
	lastPart = strings.TrimSuffix(lastPart, `"]`)
	return lastPart
}

// compareAttributes recursively calculates differences between expected (state) and actual (cloud) attributes.
func compareAttributes(parentPath string, expectedMap, actualMap map[string]any) []models.Diff {
	var diffs []models.Diff

	for k, actualVal := range actualMap {
		expectedVal, exists := expectedMap[k]

		currentPath := k
		if parentPath != "" {
			currentPath = parentPath + "." + k
		}

		if !exists {
			// Property exists in cloud but not recorded in state (or was omitted from state attributes)
			// Generally we treat state as the source of truth, but if it is missing in state, let's flag it.
			diffs = append(diffs, models.Diff{
				Path:     currentPath,
				Expected: nil,
				Actual:   actualVal,
			})
			continue
		}

		// Handle nested maps (like tags)
		expectedSubMap, expectedIsMap := expectedVal.(map[string]any)
		actualSubMap, actualIsMap := actualVal.(map[string]any)

		if expectedIsMap && actualIsMap {
			subDiffs := compareAttributes(currentPath, expectedSubMap, actualSubMap)
			diffs = append(diffs, subDiffs...)
			continue
		}

		// Direct value comparison with type normalization
		if !valuesEqual(expectedVal, actualVal) {
			diffs = append(diffs, models.Diff{
				Path:     currentPath,
				Expected: expectedVal,
				Actual:   actualVal,
			})
		}
	}

	return diffs
}

// valuesEqual checks for equality between two interface values with basic type normalization.
func valuesEqual(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}

	// Normalize numeric types (JSON unmarshals everything as float64, while Go structs might use int, float, etc.)
	valA := reflect.ValueOf(a)
	valB := reflect.ValueOf(b)

	if isNumeric(valA.Kind()) && isNumeric(valB.Kind()) {
		floatA := toFloat64(valA)
		floatB := toFloat64(valB)
		// Account for small precision differences
		return math.Abs(floatA-floatB) < 1e-9
	}

	// If types are different, check if string representations match (e.g. bool parsed differently)
	if valA.Kind() != valB.Kind() {
		return fmt.Sprintf("%v", a) == fmt.Sprintf("%v", b)
	}

	return reflect.DeepEqual(a, b)
}

func isNumeric(k reflect.Kind) bool {
	switch k {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64,
		reflect.Float32, reflect.Float64:
		return true
	}
	return false
}

func toFloat64(v reflect.Value) float64 {
	switch v.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(v.Int())
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return float64(v.Uint())
	case reflect.Float32, reflect.Float64:
		return v.Float()
	}
	return 0
}
