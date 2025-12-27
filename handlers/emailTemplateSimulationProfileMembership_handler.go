package handlers

import (
	"context"
	"net/http"

	"phishsheriff/common/middleware"
	openapi "phishsheriff/common/openapi/generated-server/go"
)

// EmailTemplateSimulationProfileMembershipsGet - List email template simulation profile memberships
// Deprecated: This endpoint has been replaced by SimulationProfileAttackVectorMemberships
func (s *DefaultAPIService) EmailTemplateSimulationProfileMembershipsGet(ctx context.Context) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Return empty list - this feature has been deprecated
	return openapi.Response(200, []interface{}{}), nil
}

// EmailTemplateSimulationProfileMembershipsPost - Create email template simulation profile membership
// Deprecated: This endpoint has been replaced by SimulationProfileAttackVectorMemberships
func (s *DefaultAPIService) EmailTemplateSimulationProfileMembershipsPost(ctx context.Context, membership interface{}) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	return openapi.Response(http.StatusGone, openapi.ModelError{
		Message: "This endpoint has been deprecated. Use SimulationProfileAttackVectorMemberships instead.",
		Code:    410,
	}), nil
}

// EmailTemplateSimulationProfileMembershipsIdGet - Get email template simulation profile membership
// Deprecated: This endpoint has been replaced by SimulationProfileAttackVectorMemberships
func (s *DefaultAPIService) EmailTemplateSimulationProfileMembershipsIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	return openapi.Response(http.StatusGone, openapi.ModelError{
		Message: "This endpoint has been deprecated. Use SimulationProfileAttackVectorMemberships instead.",
		Code:    410,
	}), nil
}

// EmailTemplateSimulationProfileMembershipsIdPut - Update email template simulation profile membership
// Deprecated: This endpoint has been replaced by SimulationProfileAttackVectorMemberships
func (s *DefaultAPIService) EmailTemplateSimulationProfileMembershipsIdPut(ctx context.Context, id string, membership interface{}) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	return openapi.Response(http.StatusGone, openapi.ModelError{
		Message: "This endpoint has been deprecated. Use SimulationProfileAttackVectorMemberships instead.",
		Code:    410,
	}), nil
}

// EmailTemplateSimulationProfileMembershipsIdDelete - Delete email template simulation profile membership
// Deprecated: This endpoint has been replaced by SimulationProfileAttackVectorMemberships
func (s *DefaultAPIService) EmailTemplateSimulationProfileMembershipsIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	return openapi.Response(http.StatusGone, openapi.ModelError{
		Message: "This endpoint has been deprecated. Use SimulationProfileAttackVectorMemberships instead.",
		Code:    410,
	}), nil
}
