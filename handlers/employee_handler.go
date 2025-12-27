package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	"phishsheriff/common/models"
	openapi "phishsheriff/common/openapi/generated-server/go"
	"phishsheriff/common/utils"
	"phishsheriff/common/validation"

	"github.com/google/uuid"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// EmployeesGet - List employees
func (s *DefaultAPIService) EmployeesGet(ctx context.Context, limit int32, offset int32, query string, sortKey string, sortDirection string, groupId string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Set defaults if not provided
	nameQuery := query

	// Validate and set sort key
	validSortKeys := map[string]bool{
		"name":          true,
		"email":         true,
		"department":    true,
		"positionTitle": true,
		"createdAt":     true,
		"updatedAt":     true,
		"riskScore":     true,
	}
	sortKeyValue := "name" // default
	if sortKey != "" {
		if validSortKeys[sortKey] {
			sortKeyValue = sortKey
		} else {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: fmt.Sprintf("Invalid sortKey: %s. Valid values are: name, email, department, positionTitle, createdAt, updatedAt, riskScore", sortKey),
				Code:    400,
			}), nil
		}
	}

	// Validate and set sort direction
	sortDirValue := "asc" // default
	if sortDirection != "" {
		if sortDirection == "asc" || sortDirection == "desc" {
			sortDirValue = sortDirection
		} else {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Invalid sortDirection. Valid values are: asc, desc",
				Code:    400,
			}), nil
		}
	}

	logging.Debugf("EmployeesGet: tenantId=%s limit=%d offset=%d query=%s sortKey=%s sortDirection=%s groupId=%s", tenantID, limit, offset, nameQuery, sortKeyValue, sortDirValue, groupId)
	if limit <= 0 {
		limit = 20
	}
	if limit > 500 {
		limit = 500
	}
	if offset < 0 {
		offset = 0
	}
	logging.Debugf("EmployeesGet: tenantId=%s limit=%d offset=%d query=%s sortKey=%s sortDirection=%s groupId=%s", tenantID, limit, offset, nameQuery, sortKeyValue, sortDirValue, groupId)

	// Prepare groupId pointer for repository method
	var groupIDPtr *string
	if groupId != "" {
		groupIDPtr = &groupId
	}

	// Use paginated repository method with optional name filter, sorting, and group filter
	employees, total, err := db.GetEmployeesByTenantPaginatedWithQueryAndSort(s.DB, tenantID, int(limit), int(offset), nameQuery, sortKeyValue, sortDirValue, groupIDPtr)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Convert to OpenAPI format (inner type)
	employeeDataList := make([]db.EmployeeData, 0, len(employees))
	for i := range employees {
		employeeDataList = append(employeeDataList, *db.EmployeeToData(&employees[i]))
	}

	// Build typed paginated response
	resp := openapi.EmployeesGet200Response{
		Employees: make([]openapi.EmployeesGet200ResponseEmployeesInner, len(employeeDataList)),
		Total:     int32(total),
		Limit:     limit,
		Offset:    offset,
	}

	for i, emp := range employeeDataList {
		resp.Employees[i] = openapi.EmployeesGet200ResponseEmployeesInner(emp)
	}

	return openapi.Response(http.StatusOK, resp), nil
}

func (s *DefaultAPIService) EmployeesPost(ctx context.Context, employee db.EmployeeData) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Get tenant using new repository
	tenant, err := db.GetTenantByIDHelper(s.DB, tenantID)
	if err != nil {
		return openapi.Response(500, nil), err
	}
	if tenant == nil {
		return openapi.Response(404, openapi.ModelError{Message: "Tenant not found", Code: 404}), nil
	}

	// Get default employee group
	tenantUUID, _ := uuid.Parse(tenantID)
	groupRepo := db.NewEmployeeGroupRepository(s.DB)
	defaultEmployeeGroup, err := groupRepo.GetByName(tenantUUID, utils.GetDefaultTenantObjectName(tenant.Name))
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return openapi.Response(500, nil), err
	}

	// Normalize input
	employee.Id = uuid.New().String()
	employee.Name = validation.FormatName(employee.Name)
	employee.Email = validation.NormalizeEmail(employee.Email)
	employee.IsActive = true
	employee.TenantId = tenantID
	if employee.EmployeeGroupId == "" && defaultEmployeeGroup != nil {
		employee.EmployeeGroupId = defaultEmployeeGroup.ID.String()
	}

	// Validate employee fields
	if err := validation.ValidateEmployee(employee, tenant); err != nil {
		return openapi.Response(400, openapi.ModelError{
			Message: err.Error(),
			Code:    400,
		}), nil
	}

	// Check if email already exists
	empRepo := db.NewEmployeeRepository(s.DB)
	exists, err := empRepo.ExistsByEmail(tenantUUID, employee.Email)
	if err != nil {
		return openapi.Response(500, nil), err
	}
	if exists {
		return openapi.Response(400, openapi.ModelError{
			Message: fmt.Sprintf("Email already exists: %v", employee.Email),
			Code:    400,
		}), nil
	}

	// Convert to models.Employee and save
	emp, err := db.DataToEmployee(&employee)
	if err != nil {
		return openapi.Response(400, openapi.ModelError{Message: "Invalid employee data", Code: 400}), err
	}

	if err := empRepo.Create(emp); err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	return openapi.Response(201, *db.EmployeeToData(emp)), nil
}

// EmployeesIdGet - Get employee by ID
func (s *DefaultAPIService) EmployeesIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	emp, err := db.GetEmployeeByID(s.DB, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, nil), nil
		}
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if emp == nil {
		return openapi.Response(http.StatusNotFound, nil), nil
	}

	// Verify employee belongs to tenant
	if emp.TenantID.String() != tenantID {
		return openapi.Response(http.StatusForbidden, nil), nil
	}

	return openapi.Response(200, *db.EmployeeToData(emp)), nil
}

// EmployeesIdPut - Update employee
func (s *DefaultAPIService) EmployeesIdPut(ctx context.Context, id string, employee db.EmployeeData) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Get existing employee
	existingEmp, err := db.GetEmployeeByID(s.DB, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, nil), nil
		}
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if existingEmp == nil {
		return openapi.Response(http.StatusNotFound, nil), nil
	}

	// Verify employee belongs to tenant
	if existingEmp.TenantID.String() != tenantID {
		return openapi.Response(http.StatusForbidden, nil), nil
	}

	// Update fields
	existingEmp.Name = validation.FormatName(employee.Name)
	existingEmp.Department = employee.Department
	existingEmp.PositionTitle = employee.PositionTitle
	existingEmp.IsActive = employee.IsActive

	if employee.EmployeeGroupId != "" {
		groupUUID, err := uuid.Parse(employee.EmployeeGroupId)
		if err == nil {
			existingEmp.GroupId = &groupUUID
		}
	}

	empRepo := db.NewEmployeeRepository(s.DB)
	if err := empRepo.Update(existingEmp); err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	return openapi.Response(http.StatusAccepted, nil), nil
}

// EmployeesIdDelete - Delete employee
func (s *DefaultAPIService) EmployeesIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Verify employee exists and belongs to tenant
	emp, err := db.GetEmployeeByID(s.DB, id)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, nil), nil
		}
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if emp == nil {
		return openapi.Response(http.StatusNotFound, nil), nil
	}
	if emp.TenantID.String() != tenantID {
		return openapi.Response(http.StatusForbidden, nil), nil
	}

	// Delete employee
	if err := db.DeleteEmployee(s.DB, id); err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	return openapi.Response(204, nil), nil
}

func (s *DefaultAPIService) EmployeesOperationImportPost(ctx context.Context, file *os.File) (openapi.ImplResponse, error) {

	userID, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Ensure storage directory exists: prefer /shared, fallback to /tmp
	sharedRoot := os.Getenv("PHISH_SHARED_DIR")
	if sharedRoot == "" {
		sharedRoot = "/home/shared"
	}
	sharedDir := filepath.Join(sharedRoot, "imports", tenantID)
	if err := os.MkdirAll(sharedDir, 0o755); err != nil {
		logging.Errorf("Failed to create shared dir: %v", err)
		// Fallback to /tmp if /shared not writable
		sharedRoot = "/tmp/phishsheriff"
		sharedDir = filepath.Join(sharedRoot, "imports", tenantID)
		if err2 := os.MkdirAll(sharedDir, 0o755); err2 != nil {
			logging.Errorf("Fallback storage create failed: %v", err2)
			return openapi.Response(http.StatusInternalServerError, openapi.ModelError{Message: "Failed to prepare storage", Code: 500}), err
		}
	}

	// Open the uploaded temp file for streaming copy
	src, err := os.Open(file.Name())
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{Message: "Failed to open uploaded file", Code: 400}), err
	}
	defer src.Close()

	// Determine original filename if available (best-effort)
	origName := filepath.Base(file.Name())

	// Validate size (<= 10MB). File type will be validated by parser in worker.
	if stat, err := src.Stat(); err == nil {
		const maxSize = int64(10 * 1024 * 1024) // 10MB
		if stat.Size() <= 0 || stat.Size() > maxSize {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{Message: "Invalid file size. Max 10MB", Code: 400}), fmt.Errorf("invalid file size")
		}
	}

	// Create destination path with timestamp
	// Save using temp file + atomic rename to final dest
	destPath := filepath.Join(sharedDir, fmt.Sprintf("employees_%d.xlsx", time.Now().UnixNano()))
	tempPath := destPath + ".tmp"
	dst, err := os.Create(tempPath)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{Message: "Failed to create storage file", Code: 500}), err
	}
	defer dst.Close()

	// Buffered copy
	if _, err := io.Copy(dst, src); err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{Message: "Failed to save uploaded file", Code: 500}), err
	}
	if err := dst.Sync(); err == nil {
		_ = dst.Close()
	}
	if err := os.Rename(tempPath, destPath); err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{Message: "Failed to finalize saved file", Code: 500}), err
	}

	// Enqueue async operation: employee_import
	input := map[string]interface{}{
		"filePath":          destPath,
		"originalFilename":  origName,
		"startedAt":         time.Now().Unix(),
		"initiatedByUserId": userID,
	}
	inputJSON, _ := json.Marshal(input)
	op := db.OperationData{
		TenantId:      tenantID,
		Name:          "Employee Import",
		OperationType: db.OperationTypeEmployeeImport,
		Status:        db.OperationStatusPending,
		Input:         datatypes.JSON(inputJSON),
		CreatedAt:     time.Now().Unix(),
		UpdatedAt:     time.Now().Unix(),
	}
	if err := db.GetOperationDao().Create(s.DB, &tenantID, &op); err != nil {
		logging.Errorf("Failed to create operation: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{Message: "Failed to enqueue operation", Code: 500}), err
	}

	// Return 202 Accepted with message about email notification
	resp := map[string]interface{}{
		"message": "Employee import started. Import results will be sent to your email once processing is complete.",
	}
	return openapi.Response(http.StatusAccepted, resp), nil
}

func (s *DefaultAPIService) EmployeesOperationExportPost(ctx context.Context, exportQuery openapi.EmployeesOperationExportPostRequest) (openapi.ImplResponse, error) {
	userID, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	userRepo := db.NewUserRepository(s.DB)
	userUUID, err := uuid.Parse(userID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid user ID",
			Code:    400,
		}), err
	}
	user, err := userRepo.GetByID(userUUID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get user",
			Code:    500,
		}), err
	}
	if user.Role != models.RoleAdmin && user.Role != models.RoleSuperAdmin {
		return openapi.Response(http.StatusForbidden, openapi.ModelError{
			Message: "Forbidden",
			Code:    403,
		}), fmt.Errorf("forbidden")
	}
	// Prepare operation input with filter parameters and email
	input := map[string]interface{}{
		"email":             user.Email,
		"department":        exportQuery.Department,
		"positionTitle":     exportQuery.PositionTitle,
		"employeeGroupId":   exportQuery.EmployeeGroupId,
		"managerEmployeeId": exportQuery.ManagerEmployeeId,
		"startedAt":         time.Now().Unix(),
	}
	inputJSON, _ := json.Marshal(input)

	// Create operation for employee export
	op := db.OperationData{
		TenantId:      tenantID,
		Name:          "Employee Export",
		OperationType: db.OperationTypeEmployeeExport,
		Status:        db.OperationStatusPending,
		Input:         datatypes.JSON(inputJSON),
		CreatedAt:     time.Now().Unix(),
		UpdatedAt:     time.Now().Unix(),
	}

	if err := db.GetOperationDao().Create(s.DB, &tenantID, &op); err != nil {
		logging.Errorf("Failed to create operation: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to enqueue operation",
			Code:    500,
		}), err
	}

	// Return success response with message
	resp := openapi.EmployeesOperationExportPost200Response{
		Message:     "Employee Report will be sent on your email",
		OperationId: op.Id,
	}
	return openapi.Response(http.StatusAccepted, resp), nil
}

// EmployeesSummaryGet - Get employee summary statistics
func (s *DefaultAPIService) EmployeesSummaryGet(ctx context.Context) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	logging.Debugf("EmployeesSummaryGet: tenantId=%s (length=%d)", tenantID, len(tenantID))
	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		logging.Errorf("EmployeesSummaryGet: Failed to parse tenantID '%s' (length=%d) as UUID: %v", tenantID, len(tenantID), err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: fmt.Sprintf("Invalid tenant ID: %v", err),
			Code:    400,
		}), nil
	}
	logging.Debugf("EmployeesSummaryGet: Parsed tenantUUID=%s", tenantUUID.String())

	// Get employee summary
	empRepo := db.NewEmployeeRepository(s.DB)
	logging.Debugf("EmployeesSummaryGet: Calling GetEmployeeSummary with tenantUUID=%s", tenantUUID.String())
	empSummary, err := empRepo.GetEmployeeSummary(tenantUUID)
	if err != nil {
		logging.Errorf("EmployeesSummaryGet: GetEmployeeSummary failed: %v", err)
	} else {
		logging.Debugf("EmployeesSummaryGet: GetEmployeeSummary succeeded - total=%d, active=%d, inactive=%d", empSummary.Total, empSummary.Active, empSummary.Inactive)
	}
	if err != nil {
		logging.Errorf("Failed to get employee summary: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get employee summary",
			Code:    500,
		}), err
	}

	// Build response
	response := map[string]interface{}{
		"total":    empSummary.Total,
		"active":   empSummary.Active,
		"inactive": empSummary.Inactive,
		"riskLevels": map[string]interface{}{
			"low":    empSummary.RiskLevels.Low,
			"medium": empSummary.RiskLevels.Medium,
			"high":   empSummary.RiskLevels.High,
		},
	}

	return openapi.Response(http.StatusOK, response), nil
}
