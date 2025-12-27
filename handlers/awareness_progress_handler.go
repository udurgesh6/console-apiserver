package handlers

import (
	"context"
	"net/http"

	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	openapi "phishsheriff/common/openapi/generated-server/go"
)

// AwarenessProgressSummaryGet - Get awareness progress summary
func (s *DefaultAPIService) AwarenessProgressSummaryGet(ctx context.Context) (openapi.ImplResponse, error) {
	logging.GetLogger(map[string]interface{}{
		"handler": "AwarenessProgressSummaryGet",
	}).Debug("handling request")

	// Extract tenant ID from context
	tenantID, ok := ctx.Value(middleware.TenantIDKey).(string)
	if !ok {
		logging.GetLogger(map[string]interface{}{
			"handler": "AwarenessProgressSummaryGet",
		}).Error("tenant ID not found in context")
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Tenant ID not found in context",
			Code:    401,
		}), nil
	}

	summary, err := s.awarenessProgressService.GetProgressSummary(tenantID)
	if err != nil {
		logging.GetLogger(map[string]interface{}{
			"handler": "AwarenessProgressSummaryGet",
		}).WithError(err).Error("failed to get progress summary")
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: err.Error(),
			Code:    500,
		}), nil
	}

	// Build response - need to check the generated response type
	// Based on OpenAPI spec, response should have totalAssigned, totalInProgress, totalNotStarted, totalCompleted
	response := map[string]interface{}{
		"totalAssigned":   summary.TotalAssigned,
		"totalInProgress": summary.TotalInProgress,
		"totalNotStarted": summary.TotalNotStarted,
		"totalCompleted":  summary.TotalCompleted,
	}

	logging.GetLogger(map[string]interface{}{
		"handler":         "AwarenessProgressSummaryGet",
		"totalAssigned":   summary.TotalAssigned,
		"totalInProgress": summary.TotalInProgress,
		"totalNotStarted": summary.TotalNotStarted,
		"totalCompleted":  summary.TotalCompleted,
	}).Debug("successfully built summary response")

	return openapi.Response(http.StatusOK, response), nil
}
