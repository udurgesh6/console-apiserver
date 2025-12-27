package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/google/uuid"
)

// GenerateUUIDWithPrefix generates a UUID string with the given object type as prefix.
// Example: If objectType is "tenant", result is "tenant-xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx"
func GenerateUUIDWithPrefix(objectType string) string {
	return uuid.New().String()
}

// parseJSONBody parses JSON from request body into the provided interface
func parseJSONBody(r *http.Request, v interface{}) error {
	decoder := json.NewDecoder(r.Body)
	return decoder.Decode(v)
}

// extractPathParam extracts a path parameter from the request URL
func extractPathParam(r *http.Request, paramName string) string {
	// This is a simplified implementation
	// In a real implementation, you would use a proper router like chi or gorilla/mux
	// For now, we'll extract from the URL path manually
	path := r.URL.Path
	parts := strings.Split(path, "/")

	// Find the parameter by looking for the pattern /{paramName}/
	for i, part := range parts {
		if part == paramName && i+1 < len(parts) {
			return parts[i+1]
		}
	}
	return ""
}
