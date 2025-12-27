package handlers

import (
	"context"
	"net/http"

	"phishsheriff/common/middleware"
	openapi "phishsheriff/common/openapi/generated-server/go"
)

// SenderProfilesGet - List sender profiles
// Deprecated: Sender profiles have been removed. Email templates now have sender fields directly.
func (s *DefaultAPIService) SenderProfilesGet(ctx context.Context) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	return openapi.Response(http.StatusGone, openapi.ModelError{
		Message: "Sender profiles have been deprecated. Use EmailTemplate sender fields directly.",
		Code:    410,
	}), nil
}

// SenderProfilesPost - Create sender profile
// Deprecated: Sender profiles have been removed. Email templates now have sender fields directly.
func (s *DefaultAPIService) SenderProfilesPost(ctx context.Context, senderProfile interface{}) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	return openapi.Response(http.StatusGone, openapi.ModelError{
		Message: "Sender profiles have been deprecated. Use EmailTemplate sender fields directly.",
		Code:    410,
	}), nil
}

// SenderProfilesIdGet - Get sender profile by ID
// Deprecated: Sender profiles have been removed. Email templates now have sender fields directly.
func (s *DefaultAPIService) SenderProfilesIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	return openapi.Response(http.StatusGone, openapi.ModelError{
		Message: "Sender profiles have been deprecated. Use EmailTemplate sender fields directly.",
		Code:    410,
	}), nil
}

// SenderProfilesIdPut - Update sender profile
// Deprecated: Sender profiles have been removed. Email templates now have sender fields directly.
func (s *DefaultAPIService) SenderProfilesIdPut(ctx context.Context, id string, senderProfile interface{}) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	return openapi.Response(http.StatusGone, openapi.ModelError{
		Message: "Sender profiles have been deprecated. Use EmailTemplate sender fields directly.",
		Code:    410,
	}), nil
}

// SenderProfilesIdDelete - Delete sender profile
// Deprecated: Sender profiles have been removed. Email templates now have sender fields directly.
func (s *DefaultAPIService) SenderProfilesIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	return openapi.Response(http.StatusGone, openapi.ModelError{
		Message: "Sender profiles have been deprecated. Use EmailTemplate sender fields directly.",
		Code:    410,
	}), nil
}
