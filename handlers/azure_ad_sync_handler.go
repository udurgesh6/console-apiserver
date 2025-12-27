package handlers

import (
	"context"
	"encoding/json"
	"net/http"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	openapi "phishsheriff/common/openapi/generated-server/go"
	"phishsheriff/common/utils"

	"github.com/google/uuid"
	"gorm.io/datatypes"
)

// AzureAdSyncSettingsPost - Create or update Azure AD sync settings
func (s *DefaultAPIService) AzureAdSyncSettingsPost(ctx context.Context, request openapi.AzureAdSyncSettingsPostRequest) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), nil
	}

	settingsRepo := db.NewSettingsRepository(s.DB)

	// Encrypt client secret
	encryptedSecret, err := utils.Encrypt(request.ClientSecret)
	if err != nil {
		logging.Errorf("Failed to encrypt client secret: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to encrypt client secret",
			Code:    500,
		}), err
	}

	// Store settings with adSync.* key pattern
	if err := settingsRepo.SetSetting(tenantUUID, "adSync.ClientID", request.ClientId); err != nil {
		logging.Errorf("Failed to save client ID: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to save settings",
			Code:    500,
		}), err
	}

	if err := settingsRepo.SetSetting(tenantUUID, "adSync.ClientSecret", encryptedSecret); err != nil {
		logging.Errorf("Failed to save client secret: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to save settings",
			Code:    500,
		}), err
	}

	if err := settingsRepo.SetSetting(tenantUUID, "adSync.TenantID", request.TenantIdAzure); err != nil {
		logging.Errorf("Failed to save tenant ID: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to save settings",
			Code:    500,
		}), err
	}

	response := openapi.AzureAdSyncSettingsGet200Response{
		ClientId:      request.ClientId,
		ClientSecret:  nil, // Masked
		TenantIdAzure: request.TenantIdAzure,
		IsConfigured:  true,
	}

	return openapi.Response(http.StatusOK, response), nil
}

// AzureAdSyncSettingsGet - Get Azure AD sync settings
func (s *DefaultAPIService) AzureAdSyncSettingsGet(ctx context.Context) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), nil
	}

	settingsRepo := db.NewSettingsRepository(s.DB)

	// Get all adSync.* settings
	settings, err := settingsRepo.GetSettingsByPrefix(tenantUUID, "adSync.")
	if err != nil {
		logging.Errorf("Failed to get settings: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to retrieve settings",
			Code:    500,
		}), err
	}

	// Build response from settings
	response := openapi.AzureAdSyncSettingsGet200Response{
		IsConfigured: false,
	}

	for _, setting := range settings {
		switch setting.Key {
		case "adSync.ClientID":
			response.ClientId = setting.Value
			response.IsConfigured = true
		case "adSync.TenantID":
			response.TenantIdAzure = setting.Value
		case "adSync.ClientSecret":
			// Secret is masked - don't include in response
			response.ClientSecret = nil
		}
	}

	if !response.IsConfigured {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Azure AD sync settings not configured",
			Code:    404,
		}), nil
	}

	return openapi.Response(http.StatusOK, response), nil
}

// AzureAdSyncSyncPost - Trigger Azure AD sync
func (s *DefaultAPIService) AzureAdSyncSyncPost(ctx context.Context) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), nil
	}

	// Check if settings are configured
	settingsRepo := db.NewSettingsRepository(s.DB)
	clientIDSetting, err := settingsRepo.GetSetting(tenantUUID, "adSync.ClientID")
	if err != nil || clientIDSetting == nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Azure AD sync settings not configured. Please configure settings first.",
			Code:    400,
		}), nil
	}

	// Create operation
	operationData := db.OperationData{
		Name:          "Azure AD Sync",
		OperationType: db.OperationTypeAzureAdSync,
		Status:        db.OperationStatusPending,
		Input:         datatypes.JSON("{}"),
		TenantId:      tenantID,
	}

	err = db.GetOperationDao().Create(s.DB, &tenantID, &operationData)
	if err != nil {
		logging.Errorf("Failed to create sync operation: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to create sync operation",
			Code:    500,
		}), err
	}

	response := openapi.AzureAdSyncSyncPost202Response{
		OperationId: operationData.Id,
		Message:     "Azure AD sync started",
	}

	return openapi.Response(http.StatusAccepted, response), nil
}

// AzureAdSyncSyncedEmployeesGet - List synced employees
func (s *DefaultAPIService) AzureAdSyncSyncedEmployeesGet(ctx context.Context, limit int32, offset int32, query string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), nil
	}

	// Set defaults
	if limit <= 0 {
		limit = 20
	}
	if limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}

	syncedEmployeeRepo := db.NewAzureAdSyncedEmployeeRepository(s.DB)
	employees, total, err := syncedEmployeeRepo.GetByTenantPaginated(tenantUUID, int(limit), int(offset), query)
	if err != nil {
		logging.Errorf("Failed to get synced employees: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to retrieve synced employees",
			Code:    500,
		}), err
	}

	// Convert to OpenAPI format
	employeeList := make([]openapi.AzureAdSyncSyncedEmployeesGet200ResponseEmployeesInner, len(employees))
	for i, emp := range employees {
		employeeList[i] = openapi.AzureAdSyncSyncedEmployeesGet200ResponseEmployeesInner{
			Id:          emp.ID.String(),
			AzureId:     emp.AzureID,
			DisplayName: emp.DisplayName,
			Email:       emp.Email,
			JobTitle:    &emp.JobTitle,
			Department:  &emp.Department,
			SyncedAt:    emp.SyncedAt.Unix(),
		}
	}

	response := openapi.AzureAdSyncSyncedEmployeesGet200Response{
		Employees: employeeList,
		Total:     int32(total),
		Limit:     limit,
		Offset:    offset,
	}

	return openapi.Response(http.StatusOK, response), nil
}

// AzureAdSyncSyncedEmployeesBulkAddPost - Bulk add synced employees to main employees table
func (s *DefaultAPIService) AzureAdSyncSyncedEmployeesBulkAddPost(ctx context.Context, request openapi.AzureAdSyncSyncedEmployeesBulkAddPostRequest) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	if len(request.SyncedEmployeeIds) == 0 {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "synced_employee_ids cannot be empty",
			Code:    400,
		}), nil
	}

	// Create operation input
	inputData := map[string]interface{}{
		"syncedEmployeeIds": request.SyncedEmployeeIds,
	}

	inputJSON, err := json.Marshal(inputData)
	if err != nil {
		logging.Errorf("Failed to marshal input data: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to process request",
			Code:    500,
		}), err
	}

	// Create operation
	operationData := db.OperationData{
		Name:          "Azure AD Sync Bulk Add",
		OperationType: db.OperationTypeAzureAdSyncBulkAdd,
		Status:        db.OperationStatusPending,
		Input:         datatypes.JSON(inputJSON),
		TenantId:      tenantID,
	}

	err = db.GetOperationDao().Create(s.DB, &tenantID, &operationData)
	if err != nil {
		logging.Errorf("Failed to create bulk add operation: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to create bulk add operation",
			Code:    500,
		}), err
	}

	response := map[string]interface{}{
		"operation_id": operationData.Id,
		"message":      "Bulk add operation started",
	}

	return openapi.Response(http.StatusAccepted, response), nil
}
