package handlers

import (
	"context"
	"encoding/json"
	"net/http"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	openapi "phishsheriff/common/openapi/generated-server/go"

	"github.com/google/uuid"
)

// QueryPost implements a generic query endpoint for all supported object types.
func (s *DefaultAPIService) QueryPost(ctx context.Context, request openapi.QueryRequest) (openapi.ImplResponse, error) {
	logging.Debugf("QueryPost called: %+v", request)

	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), nil
	}

	// Convert strongly-typed request to a generic map to reuse flexible filter handling
	var raw map[string]interface{}
	if data, err := json.Marshal(request); err == nil {
		if err := json.Unmarshal(data, &raw); err != nil {
			logging.Errorf("QueryPost: failed to re-decode request: %v", err)
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Invalid query payload",
				Code:    http.StatusBadRequest,
			}), nil
		}
	} else {
		logging.Errorf("QueryPost: failed to encode request: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid query payload",
			Code:    http.StatusBadRequest,
		}), nil
	}

	// Extract objectType
	rawObjectType, ok := raw["objectType"]
	if !ok {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "objectType is required",
			Code:    http.StatusBadRequest,
		}), nil
	}

	objectType, ok := rawObjectType.(string)
	if !ok || objectType == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "objectType must be a non-empty string",
			Code:    http.StatusBadRequest,
		}), nil
	}

	queryService := db.NewQueryService(s.DB)

	// Extract filters (optional)
	filters := db.QueryFilters{}
	if rawFilters, ok := raw["filters"]; ok {
		if filterMap, ok := rawFilters.(map[string]interface{}); ok {
			for field, v := range filterMap {
				match := db.MatchTypeExact
				value := v
				fieldName := field // Default to map key

				// Support { key, value, match } structure per field
				if mv, ok := v.(map[string]interface{}); ok {
					// If key is specified in the filter object, use it instead of the map key
					if key, ok := mv["key"].(string); ok && key != "" {
						fieldName = key
					}
					if m, ok := mv["match"].(string); ok && m != "" {
						switch m {
						case "exact":
							match = db.MatchTypeExact
						case "contains":
							match = db.MatchTypeContains
						default:
							return openapi.Response(http.StatusBadRequest, openapi.ModelError{
								Message: "Invalid match type for field " + fieldName,
								Code:    http.StatusBadRequest,
							}), nil
						}
					}
					if val, ok := mv["value"]; ok {
						value = val
					}
				}

				filters[fieldName] = db.QueryFilterInput{
					Value: value,
					Match: match,
				}
			}
		}
	}

	// Pagination with defaults
	limit := int(request.Limit)
	offset := int(request.Offset)
	if limit <= 0 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	result, err := queryService.QueryObjects(objectType, tenantID, filters, limit, offset)
	if err != nil {
		logging.Errorf("QueryPost error: %v", err)

		// Validation errors should return 400
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    http.StatusBadRequest,
		}), nil
	}

	// Use a generic map response compatible with QueryResponse schema
	response := map[string]interface{}{
		"results": result.Results,
		"total":   result.Total,
		"limit":   limit,
		"offset":  offset,
	}

	return openapi.Response(http.StatusOK, response), nil
}

// FiltersGet implements GET /filters endpoint
func (s *DefaultAPIService) FiltersGet(ctx context.Context, objectType string) (openapi.ImplResponse, error) {
	logging.Debugf("FiltersGet called with objectType: %s", objectType)

	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), nil
	}

	// Validate objectType
	validObjectTypes := map[string]bool{
		"attackVector":      true,
		"simulationProfile": true,
		"trainingProfile":   true,
		"course":            true,
		"landingPage":       true,
		"submissionForm":    true,
	}
	if !validObjectTypes[objectType] {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid objectType. Must be one of: attackVector, simulationProfile, trainingProfile, course, landingPage, submissionForm",
			Code:    http.StatusBadRequest,
		}), nil
	}

	// Get filters using filter service
	filterService := db.NewFilterService(s.DB)
	result, err := filterService.GetFiltersForObjectType(tenantID, objectType)
	if err != nil {
		logging.Errorf("FiltersGet error: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to retrieve filters",
			Code:    http.StatusInternalServerError,
		}), nil
	}

	// Convert to OpenAPI response format
	response := map[string]interface{}{
		"categories":  result.Categories,
		"attackTypes": result.AttackTypes,
	}

	return openapi.Response(http.StatusOK, response), nil
}
