package handlers

import (
	"context"
	"net/http"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	openapi "phishsheriff/common/openapi/generated-server/go"
	"phishsheriff/common/utils"

	"github.com/google/uuid"
)

// RealAttackClonesSettingsPost - Create or update real attack clone settings
func (s *DefaultAPIService) RealAttackClonesSettingsPost(ctx context.Context, request openapi.RealAttackClonesSettingsPostRequest) (openapi.ImplResponse, error) {
	logging.Debugf("RealAttackClonesSettingsPost: Starting settings update")
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		logging.Debugf("RealAttackClonesSettingsPost: Authentication failed: %v", err)
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		logging.Debugf("RealAttackClonesSettingsPost: Invalid tenant ID: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), nil
	}

	settingsRepo := db.NewSettingsRepository(s.DB)

	// Encrypt app password
	encryptedPassword, err := utils.Encrypt(request.AppPassword)
	if err != nil {
		logging.Errorf("RealAttackClonesSettingsPost: Failed to encrypt app password: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to encrypt app password",
			Code:    500,
		}), err
	}

	// Store settings with real_attack_clone.* key pattern
	if err := settingsRepo.SetSetting(tenantUUID, "real_attack_clone.imap_server", request.ImapServer); err != nil {
		logging.Errorf("RealAttackClonesSettingsPost: Failed to save IMAP server: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to save settings",
			Code:    500,
		}), err
	}

	if err := settingsRepo.SetSetting(tenantUUID, "real_attack_clone.email_address", request.EmailAddress); err != nil {
		logging.Errorf("RealAttackClonesSettingsPost: Failed to save email address: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to save settings",
			Code:    500,
		}), err
	}

	if err := settingsRepo.SetSetting(tenantUUID, "real_attack_clone.app_password", encryptedPassword); err != nil {
		logging.Errorf("RealAttackClonesSettingsPost: Failed to save app password: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to save settings",
			Code:    500,
		}), err
	}

	safeLink := request.SafeLink
	if safeLink == "" {
		safeLink = "https://example.com/phishing-training-link"
	}

	if err := settingsRepo.SetSetting(tenantUUID, "real_attack_clone.safe_link", safeLink); err != nil {
		logging.Errorf("RealAttackClonesSettingsPost: Failed to save safe link: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to save settings",
			Code:    500,
		}), err
	}

	response := openapi.RealAttackClonesSettingsGet200Response{
		ImapServer:   request.ImapServer,
		EmailAddress: request.EmailAddress,
		AppPassword:  nil, // Masked
		SafeLink:     safeLink,
		IsConfigured: true,
	}

	logging.Debugf("RealAttackClonesSettingsPost: Successfully saved settings for tenant %s", tenantID)
	return openapi.Response(http.StatusOK, response), nil
}

// RealAttackClonesSettingsGet - Get real attack clone settings
func (s *DefaultAPIService) RealAttackClonesSettingsGet(ctx context.Context) (openapi.ImplResponse, error) {
	logging.Debugf("RealAttackClonesSettingsGet: Starting settings retrieval")
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		logging.Debugf("RealAttackClonesSettingsGet: Authentication failed: %v", err)
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		logging.Debugf("RealAttackClonesSettingsGet: Invalid tenant ID: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), nil
	}

	settingsRepo := db.NewSettingsRepository(s.DB)

	// Get all real_attack_clone.* settings
	settings, err := settingsRepo.GetSettingsByPrefix(tenantUUID, "real_attack_clone.")
	if err != nil {
		logging.Errorf("RealAttackClonesSettingsGet: Failed to get settings: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to retrieve settings",
			Code:    500,
		}), err
	}

	// Build response from settings
	response := openapi.RealAttackClonesSettingsGet200Response{
		IsConfigured: false,
	}

	for _, setting := range settings {
		switch setting.Key {
		case "real_attack_clone.imap_server":
			response.ImapServer = setting.Value
			response.IsConfigured = true
		case "real_attack_clone.email_address":
			response.EmailAddress = setting.Value
		case "real_attack_clone.app_password":
			// Password is masked - don't include in response
			response.AppPassword = nil
		case "real_attack_clone.safe_link":
			response.SafeLink = setting.Value
		}
	}

	if !response.IsConfigured {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Real attack clone settings not configured",
			Code:    404,
		}), nil
	}

	// Set default safe link if not configured
	if response.SafeLink == "" {
		response.SafeLink = "https://example.com/phishing-training-link"
	}

	logging.Debugf("RealAttackClonesSettingsGet: Successfully retrieved settings for tenant %s", tenantID)
	return openapi.Response(http.StatusOK, response), nil
}
