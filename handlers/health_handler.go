package handlers

import (
	"context"
	"net/http"

	openapi "phishsheriff/common/openapi/generated-server/go"
)

// HealthGet - Simple health check endpoint
func (s *DefaultAPIService) HealthGet(ctx context.Context) (openapi.ImplResponse, error) {
	healthResponse := map[string]string{
		"status":  "ok",
		"message": "Service is running",
	}

	return openapi.Response(http.StatusOK, healthResponse), nil
} 