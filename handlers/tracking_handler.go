package handlers

import (
	"context"
	"errors"
	"net/http"

	openapi "phishsheriff/common/openapi/generated-server/go"
)

// SimulationEventsEventIdTrackingGet - Get tracking events for a simulation event
func (s *DefaultAPIService) SimulationEventsEventIdTrackingGet(ctx context.Context, eventId string) (openapi.ImplResponse, error) {
	// TODO - update SimulationEventsEventIdTrackingGet with the required logic for this service method.
	// Add api_default_service.go to the .openapi-generator-ignore to avoid overwriting this service implementation when updating open api generation.

	// TODO: Uncomment the next line to return response Response(200, []SimulationEventsEventIdTrackingGet200ResponseInner{}) or use other options such as http.Ok ...
	// return Response(200, []SimulationEventsEventIdTrackingGet200ResponseInner{}), nil

	// TODO: Uncomment the next line to return response Response(400, ModelError{}) or use other options such as http.Ok ...
	// return Response(400, ModelError{}), nil

	// TODO: Uncomment the next line to return response Response(401, ModelError{}) or use other options such as http.Ok ...
	// return Response(401, ModelError{}), nil

	// TODO: Uncomment the next line to return response Response(403, ModelError{}) or use other options such as http.Ok ...
	// return Response(403, ModelError{}), nil

	// TODO: Uncomment the next line to return response Response(500, ModelError{}) or use other options such as http.Ok ...
	// return Response(500, ModelError{}), nil

	return openapi.Response(http.StatusNotImplemented, nil), errors.New("SimulationEventsEventIdTrackingGet method not implemented")
}
