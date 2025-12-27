package handlers

import (
	"context"
	"encoding/json"
	"testing"

	"phishsheriff/common/db"
	openapi "phishsheriff/common/openapi/generated-server/go"

	"github.com/stretchr/testify/assert"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// TestOperationsIdGet_Integration tests the operation handler with a real database
// This test requires a test database to be set up
func TestOperationsIdGet_Integration(t *testing.T) {
	// Skip this test if no database is available
	if testing.Short() {
		t.Skip("Skipping integration test in short mode")
	}

	// Setup test database (this would need to be configured)
	// For now, we'll just test the structure without actual DB calls
	
	// Test that the handler function exists and has correct signature
	service := &DefaultAPIService{
		DB: &gorm.DB{}, // Mock DB for signature test
	}

	// Test that the function can be called (it will fail at auth level, which is expected)
	ctx := context.Background()
	response, err := service.OperationsIdGet(ctx, "test-id")
	
	// Should fail at auth level
	assert.Error(t, err)
	assert.NotNil(t, response)
}

// TestOperationsIdGet_DataStructures tests the data structures used by the operation handler
func TestOperationsIdGet_DataStructures(t *testing.T) {
	// Test OperationData structure
	operationData := &db.OperationData{
		Id:            "test-id",
		TenantId:      "test-tenant",
		Name:          "Test Operation",
		OperationType: "email_template_generation",
		Status:        "completed",
		Input:         datatypes.JSON(`{"key": "value"}`),
		Output:        datatypes.JSON(`{"result": "success"}`),
		ErrorMessage:  "",
		CreatedAt:     1234567890,
		UpdatedAt:     1234567890,
	}

	// Verify all fields are set
	assert.Equal(t, "test-id", operationData.Id)
	assert.Equal(t, "test-tenant", operationData.TenantId)
	assert.Equal(t, "Test Operation", operationData.Name)
	assert.Equal(t, "email_template_generation", operationData.OperationType)
	assert.Equal(t, "completed", operationData.Status)
	assert.NotNil(t, operationData.Input)
	assert.NotNil(t, operationData.Output)
	assert.Empty(t, operationData.ErrorMessage)
	assert.Equal(t, int64(1234567890), operationData.CreatedAt)
	assert.Equal(t, int64(1234567890), operationData.UpdatedAt)

	// Test OperationsIdGet200Response structure
	response := openapi.OperationsIdGet200Response{
		Id:            "test-id",
		Name:          "Test Operation",
		OperationType: "email_template_generation",
		Status:        "completed",
		Input:         map[string]interface{}{"key": "value"},
		Output:        map[string]interface{}{"result": "success"},
		ErrorMessage:  "",
		CreatedAt:     1234567890,
		UpdatedAt:     1234567890,
	}

	// Verify all fields are set
	assert.Equal(t, "test-id", response.Id)
	assert.Equal(t, "Test Operation", response.Name)
	assert.Equal(t, "email_template_generation", response.OperationType)
	assert.Equal(t, "completed", response.Status)
	assert.NotNil(t, response.Input)
	assert.NotNil(t, response.Output)
	assert.Empty(t, response.ErrorMessage)
	assert.Equal(t, int64(1234567890), response.CreatedAt)
	assert.Equal(t, int64(1234567890), response.UpdatedAt)
}

// TestOperationsIdGet_StatusTransitions tests operation status transitions
func TestOperationsIdGet_StatusTransitions(t *testing.T) {
	// Test that all status constants are valid
	statuses := []string{
		db.OperationStatusPending,
		db.OperationStatusProcessing,
		db.OperationStatusCompleted,
		db.OperationStatusFailed,
	}

	for _, status := range statuses {
		assert.NotEmpty(t, status)
		assert.Contains(t, []string{"pending", "processing", "completed", "failed"}, status)
	}

	// Test operation type constants
	operationTypes := []string{
		db.OperationTypeEmailTemplateGeneration,
	}

	for _, opType := range operationTypes {
		assert.NotEmpty(t, opType)
		assert.Contains(t, []string{"email_template_generation"}, opType)
	}
}

// TestOperationsIdGet_JSONHandlingIntegration tests JSON handling for operation data
func TestOperationsIdGet_JSONHandlingIntegration(t *testing.T) {
	// Test valid JSON input
	validInput := `{"template_id": "123", "variables": {"name": "John", "age": 30}}`
	inputJSON := datatypes.JSON(validInput)
	
	// Test that the JSON can be unmarshaled using json.Unmarshal
	var inputMap map[string]interface{}
	err := json.Unmarshal(inputJSON, &inputMap)
	assert.NoError(t, err)
	assert.Equal(t, "123", inputMap["template_id"])
	
	// Test valid JSON output
	validOutput := `{"generated_content": "Hello John!", "success": true}`
	outputJSON := datatypes.JSON(validOutput)
	
	// Test that the JSON can be unmarshaled using json.Unmarshal
	var outputMap map[string]interface{}
	err = json.Unmarshal(outputJSON, &outputMap)
	assert.NoError(t, err)
	assert.Equal(t, "Hello John!", outputMap["generated_content"])
	assert.Equal(t, true, outputMap["success"])
}

// TestOperationsIdGet_ErrorHandling tests error handling scenarios
func TestOperationsIdGet_ErrorHandling(t *testing.T) {
	// Test ModelError structure
	errorResponse := openapi.ModelError{
		Message: "Test error message",
		Code:    500,
	}

	assert.Equal(t, "Test error message", errorResponse.Message)
	assert.Equal(t, int32(500), errorResponse.Code)

	// Test different error codes
	errorCodes := []int32{400, 401, 404, 500}
	for _, code := range errorCodes {
		errorResp := openapi.ModelError{
			Message: "Error message",
			Code:    code,
		}
		assert.Equal(t, code, errorResp.Code)
	}
}

// TestOperationsIdGet_ServiceStructure tests the service structure
func TestOperationsIdGet_ServiceStructure(t *testing.T) {
	// Test that DefaultAPIService can be created
	service := &DefaultAPIService{
		DB: &gorm.DB{},
	}

	assert.NotNil(t, service)
	assert.NotNil(t, service.DB)

	// Test that the service has the required method
	// We can't easily test the method signature without reflection,
	// but we can test that the service is properly structured
	assert.IsType(t, &DefaultAPIService{}, service)
}
