package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	openapi "phishsheriff/common/openapi/generated-server/go"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// OperationsIdGet - Get operation status
func (s *DefaultAPIService) OperationsIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	logging.Debugf("OperationsIdGet: Starting operation status retrieval for ID: %s", id)
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		logging.Debugf("OperationsIdGet: Authentication failed: %v", err)
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}
	logging.Debugf("OperationsIdGet: Authentication successful, tenantID: %s", tenantID)

	// Get operation from database
	logging.Debugf("OperationsIdGet: Retrieving operation from database")
	operation, err := db.GetOperationDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"id": id})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			logging.Debugf("OperationsIdGet: Operation not found: %s", id)
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "Operation not found",
				Code:    404,
			}), nil
		}
		logging.Debugf("OperationsIdGet: Error retrieving operation: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	if operation == nil {
		logging.Debugf("OperationsIdGet: Operation is nil for ID: %s", id)
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Operation not found",
			Code:    404,
		}), nil
	}

	logging.Debugf("OperationsIdGet: Found operation: %s with status: %s", operation.Name, operation.Status)

	// Convert datatypes.JSON to map[string]interface{}
	var inputMap, outputMap map[string]interface{}
	if operation.Input != nil {
		json.Unmarshal(operation.Input, &inputMap)
	}
	if operation.Output != nil {
		json.Unmarshal(operation.Output, &outputMap)
	}

	// Convert input and output maps to array format
	inputArray := convertMapToOutputArray(inputMap)
	var outputArray []map[string]interface{}
	if outputMap != nil {
		outputArray = convertMapToOutputArray(outputMap)
	}

	// Build response as map to match updated OpenAPI spec (array format for input/output)
	response := map[string]interface{}{
		"id":            operation.Id,
		"name":          operation.Name,
		"operationType": string(operation.OperationType),
		"status":        string(operation.Status),
		"input":         inputArray,
		"output":        outputArray,
		"errorMessage":  operation.ErrorMessage,
		"createdAt":     operation.CreatedAt,
		"updatedAt":     operation.UpdatedAt,
	}

	// Return operation data
	return openapi.Response(http.StatusOK, response), nil
}

// OperationsPost - Create a new operation
func (s *DefaultAPIService) OperationsPost(ctx context.Context, request openapi.OperationsPostRequest) (openapi.ImplResponse, error) {
	logging.Debugf("OperationsPost: Starting operation creation")

	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		logging.Debugf("OperationsPost: Authentication failed: %v", err)
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}
	logging.Debugf("OperationsPost: Authentication successful, tenantID: %s", tenantID)

	// Validate request
	if request.ObjectType == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "objectType is required",
			Code:    400,
		}), nil
	}

	if request.OperationType == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "operationType is required",
			Code:    400,
		}), nil
	}

	if len(request.Input) == 0 {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "input is required and cannot be empty",
			Code:    400,
		}), nil
	}

	// Convert input array to map[string]interface{}
	inputMap := make(map[string]interface{})
	for _, inputItem := range request.Input {
		if inputItem.Key == "" {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "input items must have a key",
				Code:    400,
			}), nil
		}

		// Extract the actual value from the generated struct using JSON marshaling/unmarshaling
		// The OperationsPostRequestInputInnerValue is an empty struct wrapper for oneOf types
		// We need to marshal the entire inputItem to JSON and extract the value field
		itemJSON, err := json.Marshal(inputItem)
		if err != nil {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: fmt.Sprintf("failed to marshal input item for key '%s': %v", inputItem.Key, err),
				Code:    400,
			}), nil
		}

		var itemMap map[string]interface{}
		if err := json.Unmarshal(itemJSON, &itemMap); err != nil {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: fmt.Sprintf("failed to unmarshal input item for key '%s': %v", inputItem.Key, err),
				Code:    400,
			}), nil
		}

		// Extract the value from the map
		value, exists := itemMap["value"]
		if !exists {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: fmt.Sprintf("value field missing for key '%s'", inputItem.Key),
				Code:    400,
			}), nil
		}

		// Convert value based on valueType
		var convertedValue interface{}
		switch inputItem.ValueType {
		case "string":
			// Try to convert to string
			if strVal, ok := value.(string); ok {
				convertedValue = strVal
			} else {
				// If not a string, convert to string representation
				convertedValue = fmt.Sprintf("%v", value)
			}
		case "number":
			// Try to convert to number (float64 for JSON)
			switch v := value.(type) {
			case float64:
				convertedValue = v
			case int:
				convertedValue = float64(v)
			case int64:
				convertedValue = float64(v)
			default:
				// Try to parse as number
				if numVal, ok := value.(json.Number); ok {
					if floatVal, err := numVal.Float64(); err == nil {
						convertedValue = floatVal
					} else {
						return openapi.Response(http.StatusBadRequest, openapi.ModelError{
							Message: fmt.Sprintf("invalid number value for key '%s'", inputItem.Key),
							Code:    400,
						}), nil
					}
				} else {
					return openapi.Response(http.StatusBadRequest, openapi.ModelError{
						Message: fmt.Sprintf("invalid number value for key '%s'", inputItem.Key),
						Code:    400,
					}), nil
				}
			}
		case "array":
			// Keep as array
			if arrVal, ok := value.([]interface{}); ok {
				convertedValue = arrVal
			} else {
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: fmt.Sprintf("invalid array value for key '%s'", inputItem.Key),
					Code:    400,
				}), nil
			}
		case "object":
			// Keep as object/map
			if objVal, ok := value.(map[string]interface{}); ok {
				convertedValue = objVal
			} else {
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: fmt.Sprintf("invalid object value for key '%s'", inputItem.Key),
					Code:    400,
				}), nil
			}
		default:
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: fmt.Sprintf("invalid valueType '%s' for key '%s'. Must be one of: string, number, array, object", inputItem.ValueType, inputItem.Key),
				Code:    400,
			}), nil
		}

		inputMap[inputItem.Key] = convertedValue
	}

	// Add objectType and operationType to input map for reference
	inputMap["_objectType"] = request.ObjectType
	inputMap["_operationType"] = request.OperationType

	// Marshal input data to JSON
	inputJSON, err := json.Marshal(inputMap)
	if err != nil {
		logging.Debugf("OperationsPost: Failed to marshal input data: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to process request data",
			Code:    500,
		}), err
	}

	// Generate operation name
	operationName := fmt.Sprintf("%s: %s", request.OperationType, request.ObjectType)

	// Create operation record
	operationData := db.OperationData{
		Name:          operationName,
		OperationType: request.OperationType,
		Status:        db.OperationStatusPending,
		Input:         datatypes.JSON(inputJSON),
		TenantId:      tenantID,
		CreatedAt:     time.Now().Unix(),
		UpdatedAt:     time.Now().Unix(),
	}

	logging.Debugf("OperationsPost: Creating operation record")
	err = db.GetOperationDao().Create(s.DB, &tenantID, &operationData)
	if err != nil {
		logging.Debugf("OperationsPost: Failed to create operation: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to create operation",
			Code:    500,
		}), err
	}

	logging.Debugf("OperationsPost: Operation created with ID: %s", operationData.Id)

	// Convert input map back to array format for response using original request.Input
	inputArrayResponse := convertRequestInputToArray(request.Input, inputMap)

	// Convert output map to array format if it exists
	var outputArrayResponse []map[string]interface{}
	if operationData.Output != nil {
		var outputMap map[string]interface{}
		if err := json.Unmarshal(operationData.Output, &outputMap); err == nil {
			// Convert output map to array format
			outputArrayResponse = convertMapToOutputArray(outputMap)
		}
	}

	// Build response
	response := map[string]interface{}{
		"id":            operationData.Id,
		"name":          operationData.Name,
		"operationType": operationData.OperationType,
		"status":        operationData.Status,
		"input":         inputArrayResponse,
		"output":        outputArrayResponse,
		"createdAt":     operationData.CreatedAt,
		"updatedAt":     operationData.UpdatedAt,
	}

	logging.Debugf("OperationsPost: Successfully created operation")
	return openapi.Response(http.StatusCreated, response), nil
}

// convertRequestInputToArray converts the input map back to array format using the original request.Input
// This preserves the order and valueType from the original request
func convertRequestInputToArray(requestInput interface{}, inputMap map[string]interface{}) []map[string]interface{} {
	result := make([]map[string]interface{}, 0)

	// Create a map to track which keys we've processed
	processed := make(map[string]bool)

	// Convert requestInput to a slice we can iterate over
	// The generated type will be a slice, so we use reflection or type assertion
	// For now, we'll marshal and unmarshal to work with it generically
	inputJSON, err := json.Marshal(requestInput)
	if err == nil {
		var inputArray []map[string]interface{}
		if err := json.Unmarshal(inputJSON, &inputArray); err == nil {
			// First, process original input items to preserve order and valueType
			for _, item := range inputArray {
				key, keyOk := item["key"].(string)
				valueType, typeOk := item["valueType"].(string)

				if keyOk && typeOk && inputMap[key] != nil {
					result = append(result, map[string]interface{}{
						"key":       key,
						"value":     inputMap[key],
						"valueType": valueType,
					})
					processed[key] = true
				}
			}
		}
	}

	// Add any remaining keys from inputMap that weren't in original input (like _objectType, _operationType)
	for key, value := range inputMap {
		if !processed[key] {
			valueType := inferValueType(value)
			result = append(result, map[string]interface{}{
				"key":       key,
				"value":     value,
				"valueType": valueType,
			})
		}
	}

	return result
}

// convertMapToOutputArray converts output map to array format
func convertMapToOutputArray(outputMap map[string]interface{}) []map[string]interface{} {
	result := make([]map[string]interface{}, 0, len(outputMap))

	for key, value := range outputMap {
		valueType := inferValueType(value)
		result = append(result, map[string]interface{}{
			"key":       key,
			"value":     value,
			"valueType": valueType,
		})
	}

	return result
}

// inferValueType determines the valueType from the value
func inferValueType(value interface{}) string {
	switch value.(type) {
	case string:
		return "string"
	case float64, int, int64, json.Number:
		return "number"
	case []interface{}:
		return "array"
	case map[string]interface{}:
		return "object"
	default:
		return "string" // default to string
	}
}
