package handlers

import (
	"context"
	"net/http"

	"phishsheriff/common/db"
	"phishsheriff/common/middleware"
	openapi "phishsheriff/common/openapi/generated-server/go"
)

// SimulationEventsGet - List simulation events
func (s *DefaultAPIService) SimulationEventsGet(ctx context.Context) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	events, err := db.GetSimulationEventDao().GetDataMany(s.DB, &tenantID, nil)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	return openapi.Response(200, events), nil
}

// TrackingEventsGet - List tracking events for a simulation event
func (s *DefaultAPIService) TrackingEventsGet(ctx context.Context, eventId string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	if eventId == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Event ID is required",
			Code:    400,
		}), nil
	}

	// Get tracking events for the specific simulation event
	filters := map[string]interface{}{
		"eventId": eventId,
	}

	events, err := db.GetTrackingEventDao().GetDataMany(s.DB, &tenantID, filters)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to retrieve tracking events",
			Code:    500,
		}), err
	}

	return openapi.Response(200, events), nil
}
