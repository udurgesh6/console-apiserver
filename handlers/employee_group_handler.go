package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	"phishsheriff/common/models"
	openapi "phishsheriff/common/openapi/generated-server/go"
	"phishsheriff/common/validation"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// EmployeeGroupsGet - List employee groups
func (s *DefaultAPIService) EmployeeGroupsGet(ctx context.Context, limit int32, offset int32, query string, sortKey string, sortDirection string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse tenantID to UUID
	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), err
	}

	// Set defaults if not provided
	nameQuery := query

	// Validate and set sort key
	validSortKeys := map[string]bool{
		"name":      true,
		"createdAt": true,
		"updatedAt": true,
		"status":    true,
	}
	sortKeyValue := "name" // default
	if sortKey != "" {
		if validSortKeys[sortKey] {
			sortKeyValue = sortKey
		} else {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: fmt.Sprintf("Invalid sortKey: %s. Valid values are: name, createdAt, updatedAt, status", sortKey),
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

	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	// Get employee groups with stats using paginated helper function
	helper := db.GetEmployeeGroupHelper()
	employeeGroups, statsMap, total, err := helper.GetAllEmployeeGroupsWithStatsPaginatedWithQueryAndSort(s.DB, tenantUUID, int(limit), int(offset), nameQuery, sortKeyValue, sortDirValue)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Convert to OpenAPI response format
	var responseGroups []openapi.EmployeeGroupsGet200ResponseEmployeeGroupsInner
	for _, group := range employeeGroups {
		openAPIGroup := helper.ConvertToOpenAPI(&group)

		// Get stats from the map (already fetched in optimized query)
		if stats, exists := statsMap[group.ID]; exists {
			openAPIGroup.EmployeeCount = int32(stats.EmployeeCount)
			openAPIGroup.EmployeeIds = stats.EmployeeIDs
		} else {
			// Fallback (shouldn't happen, but safe)
			openAPIGroup.EmployeeCount = 0
			openAPIGroup.EmployeeIds = []string{}
		}

		responseGroups = append(responseGroups, *openAPIGroup)
	}

	// Build typed paginated response
	resp := openapi.EmployeeGroupsGet200Response{
		EmployeeGroups: responseGroups,
		Total:          int32(total),
		Limit:          limit,
		Offset:         offset,
	}

	return openapi.Response(http.StatusOK, resp), nil
}

// EmployeeGroupsPost - Create employee group
func (s *DefaultAPIService) EmployeeGroupsPost(ctx context.Context, employeeGroup openapi.EmployeeGroupsGet200ResponseEmployeeGroupsInner) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse tenantID to UUID
	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), err
	}

	// Use helper functions
	helper := db.GetEmployeeGroupHelper()

	// Check if name already exists for this tenant
	nameExists, err := helper.CheckGroupNameExists(s.DB, tenantUUID, employeeGroup.Name, nil)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if nameExists {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Employee group with this name already exists",
			Code:    400,
		}), nil
	}

	// Create new employee group using helper
	newGroup := helper.ConvertFromOpenAPI(&employeeGroup, tenantUUID)

	err = helper.ValidateEmployeeGroup(newGroup)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid employee group data: " + err.Error(),
			Code:    400,
		}), nil
	}

	err = helper.CreateEmployeeGroup(s.DB, newGroup)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Update employees to set the employee group id if they are not already in a group
	var employeeIDs []uuid.UUID
	for _, empIdStr := range employeeGroup.EmployeeIds {
		if empId, err := uuid.Parse(empIdStr); err == nil {
			employeeIDs = append(employeeIDs, empId)
		}
	}

	if len(employeeIDs) > 0 {
		err = helper.AssignEmployeesToGroup(s.DB, newGroup.ID, employeeIDs)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
	}

	// Convert back to OpenAPI format for response
	responseGroup := helper.ConvertToOpenAPI(newGroup)
	responseGroup.EmployeeIds = employeeGroup.EmployeeIds

	return openapi.Response(201, responseGroup), nil
}

// EmployeeGroupsIdGet - Get employee group by ID
func (s *DefaultAPIService) EmployeeGroupsIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse IDs to UUIDs
	groupID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid employee group ID",
			Code:    400,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), err
	}

	// Use helper functions
	helper := db.GetEmployeeGroupHelper()
	group, err := helper.GetEmployeeGroupByID(s.DB, tenantUUID, groupID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, nil), nil
		}
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Get employee count and IDs using helper functions
	employeeCount, err := helper.GetEmployeeCountForGroup(s.DB, group.ID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	employeeIds, err := helper.GetEmployeeIDsInGroup(s.DB, group.ID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Convert to OpenAPI format
	responseGroup := helper.ConvertToOpenAPI(group)
	responseGroup.EmployeeCount = int32(employeeCount)
	responseGroup.EmployeeIds = employeeIds

	return openapi.Response(200, responseGroup), nil
}

// EmployeeGroupsIdPut - Update employee group
func (s *DefaultAPIService) EmployeeGroupsIdPut(ctx context.Context, id string, employeeGroup openapi.EmployeeGroupsGet200ResponseEmployeeGroupsInner) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse IDs to UUIDs
	groupID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid employee group ID",
			Code:    400,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), err
	}

	// Use helper functions
	helper := db.GetEmployeeGroupHelper()

	// Check if the employee group exists
	existingGroup, err := helper.GetEmployeeGroupByID(s.DB, tenantUUID, groupID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, nil), nil
		}
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Check if name already exists for this tenant (excluding current group)
	if employeeGroup.Name != "" && employeeGroup.Name != existingGroup.Name {
		nameExists, err := helper.CheckGroupNameExists(s.DB, tenantUUID, employeeGroup.Name, &groupID)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
		if nameExists {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Employee group with this name already exists",
				Code:    400,
			}), nil
		}

		err = validation.ValidateName(employeeGroup.Name)
		if err != nil {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Invalid employee group name: " + err.Error(),
				Code:    400,
			}), nil
		}
	}

	// Update the group
	existingGroup.Name = employeeGroup.Name
	if employeeGroup.Description != "" {
		existingGroup.Description = &employeeGroup.Description
	}

	// Get current employees in this group
	currentEmployees, err := helper.GetEmployeesInGroup(s.DB, existingGroup.ID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Build sets for easy lookup
	desiredEmployeeIds := make(map[uuid.UUID]bool)
	for _, empIdStr := range employeeGroup.EmployeeIds {
		if empId, err := uuid.Parse(empIdStr); err == nil {
			desiredEmployeeIds[empId] = true
		}
	}

	currentEmployeeIds := make(map[uuid.UUID]bool)
	for _, emp := range currentEmployees {
		currentEmployeeIds[emp.ID] = true
	}

	// Get tenant to find default employee group
	var tenant models.Tenant
	err = s.DB.Where("id = ? AND deleted_at IS NULL", tenantUUID).First(&tenant).Error
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	defaultEmployeeGroup, err := helper.GetDefaultEmployeeGroupForTenant(s.DB, tenantUUID, tenant.Name)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Default employee group not found for tenant",
			Code:    500,
		}), nil
	}

	// Employees to add to this group (in desiredEmployeeIds but not currently in group)
	var employeesToAdd []uuid.UUID
	for empId := range desiredEmployeeIds {
		if !currentEmployeeIds[empId] {
			employeesToAdd = append(employeesToAdd, empId)
		}
	}

	if len(employeesToAdd) > 0 {
		err = helper.AssignEmployeesToGroup(s.DB, existingGroup.ID, employeesToAdd)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
	}

	// Employees to remove from this group (currently in group but not in desiredEmployeeIds)
	var employeesToRemove []uuid.UUID
	for _, emp := range currentEmployees {
		if !desiredEmployeeIds[emp.ID] {
			employeesToRemove = append(employeesToRemove, emp.ID)
		}
	}

	if len(employeesToRemove) > 0 {
		err = helper.RemoveEmployeesFromGroup(s.DB, employeesToRemove, defaultEmployeeGroup.ID)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
	}

	// Save the updated group
	err = helper.UpdateEmployeeGroup(s.DB, existingGroup)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Convert back to OpenAPI format for response
	responseGroup := helper.ConvertToOpenAPI(existingGroup)
	responseGroup.EmployeeIds = employeeGroup.EmployeeIds

	return openapi.Response(200, responseGroup), nil
}

// EmployeeGroupsIdDelete - Delete employee group
func (s *DefaultAPIService) EmployeeGroupsIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse IDs to UUIDs
	groupID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid employee group ID",
			Code:    400,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), err
	}

	// Use helper functions
	helper := db.GetEmployeeGroupHelper()

	// Check if the employee group exists
	existingGroup, err := helper.GetEmployeeGroupByID(s.DB, tenantUUID, groupID)
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, nil), nil
		}
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Check if group has employees
	hasEmployees, err := helper.CheckGroupHasEmployees(s.DB, existingGroup.ID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if hasEmployees {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Employee group has employees",
			Code:    400,
		}), nil
	}

	// Check if the group is attached to any simulation profile
	// Note: This would need to be updated based on how simulation profiles reference employee groups
	// For now, we'll skip this check as the relationship structure may have changed

	// Soft delete the employee group
	err = helper.DeleteEmployeeGroup(s.DB, groupID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	return openapi.Response(204, nil), nil
}

// EmployeeGroupsAssignCoursePost - Assign courses to employee group
func (s *DefaultAPIService) EmployeeGroupsAssignCoursePost(ctx context.Context, employeeGroupsAssignCoursePostRequest openapi.EmployeeGroupsAssignCoursePostRequest) (openapi.ImplResponse, error) {
	logging.Debugf("EmployeeGroupsAssignCoursePost called with EmployeeGroupId: %s, CourseIds: %v", employeeGroupsAssignCoursePostRequest.EmployeeGroupId, employeeGroupsAssignCoursePostRequest.CourseIds)

	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		logging.Errorf("Authentication failed: %v", err)
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse IDs to UUIDs
	groupID, err := uuid.Parse(employeeGroupsAssignCoursePostRequest.EmployeeGroupId)
	if err != nil {
		logging.Errorf("Invalid employee group ID: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid employee group ID",
			Code:    400,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		logging.Errorf("Invalid tenant ID: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), err
	}

	// Use helper functions
	helper := db.GetEmployeeGroupHelper()

	// Validate employee group exists
	logging.Debugf("Checking if employee group exists: %s", employeeGroupsAssignCoursePostRequest.EmployeeGroupId)
	_, err = helper.GetEmployeeGroupByID(s.DB, tenantUUID, groupID)
	if err != nil {
		logging.Errorf("Error fetching employee group: %v", err)
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "Employee group not found",
				Code:    404,
			}), nil
		}
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Validate courses exist
	logging.Debugf("Validating courses: %v", employeeGroupsAssignCoursePostRequest.CourseIds)
	for _, courseIdStr := range employeeGroupsAssignCoursePostRequest.CourseIds {
		logging.Debugf("Validating course ID: %s", courseIdStr)
		courseId, err := uuid.Parse(courseIdStr)
		if err != nil {
			logging.Errorf("Invalid course ID format: %s", courseIdStr)
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Invalid course ID format: " + courseIdStr,
				Code:    400,
			}), nil
		}

		course, err := s.courseService.GetCourse(ctx, courseId)
		if err != nil {
			logging.Errorf("Error fetching course %s: %v", courseIdStr, err)
			if err.Error() == "course not found" {
				return openapi.Response(http.StatusNotFound, openapi.ModelError{
					Message: "Course not found: " + courseIdStr,
					Code:    404,
				}), nil
			}
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
		if course == nil {
			logging.Debugf("Course not found: %s", courseIdStr)
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "Course not found: " + courseIdStr,
				Code:    404,
			}), nil
		}
	}

	// Get all employees in the employee group
	logging.Debugf("Fetching employees in group: %s", employeeGroupsAssignCoursePostRequest.EmployeeGroupId)
	employees, err := helper.GetEmployeesInGroup(s.DB, groupID)
	if err != nil {
		logging.Errorf("Error fetching employees: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	logging.Debugf("Number of employees found: %d", len(employees))
	if len(employees) == 0 {
		logging.Debugf("No employees found in the employee group: %s", employeeGroupsAssignCoursePostRequest.EmployeeGroupId)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "No employees found in the employee group",
			Code:    400,
		}), nil
	}

	// Validate profile information
	if employeeGroupsAssignCoursePostRequest.ProfileType == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "profileType is required",
			Code:    400,
		}), nil
	}

	profileType := employeeGroupsAssignCoursePostRequest.ProfileType
	if profileType != "simulation" && profileType != "training" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "profileType must be either 'simulation' or 'training'",
			Code:    400,
		}), nil
	}

	if employeeGroupsAssignCoursePostRequest.ProfileId == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "profileId is required",
			Code:    400,
		}), nil
	}

	profileID, err := uuid.Parse(employeeGroupsAssignCoursePostRequest.ProfileId)
	if err != nil {
		logging.Errorf("Invalid profile ID format: %s", employeeGroupsAssignCoursePostRequest.ProfileId)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid profile ID format",
			Code:    400,
		}), nil
	}

	// Validate that the profile exists and belongs to the tenant
	if profileType == "training" {
		var trainingProfile models.TrainingProfile
		if err := s.DB.Where("id = ? AND tenant_id = ?", profileID, tenantUUID).First(&trainingProfile).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return openapi.Response(http.StatusNotFound, openapi.ModelError{
					Message: "Training profile not found",
					Code:    404,
				}), nil
			}
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
	} else if profileType == "simulation" {
		var simulationProfile models.SimulationProfile
		if err := s.DB.Where("id = ? AND tenant_id = ?", profileID, tenantUUID).First(&simulationProfile).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return openapi.Response(http.StatusNotFound, openapi.ModelError{
					Message: "Simulation profile not found",
					Code:    404,
				}), nil
			}
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
	}

	// Create individual employee-course assignments
	assignedCount := 0
	employeeCourseRepo := db.NewEmployeeCourseRepository(s.DB)

	for _, courseIdStr := range employeeGroupsAssignCoursePostRequest.CourseIds {
		logging.Debugf("Assigning course %s to employees", courseIdStr)
		courseId, err := uuid.Parse(courseIdStr)
		if err != nil {
			logging.Errorf("Invalid course ID format during assignment: %s", courseIdStr)
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Invalid course ID format: " + courseIdStr,
				Code:    400,
			}), nil
		}

		// Count total episodes for this course
		var episodeCount int64
		if err := s.DB.Model(&models.Episode{}).
			Where("course_id = ? AND deleted_at IS NULL", courseId).
			Count(&episodeCount).Error; err != nil {
			logging.Warnf("Failed to count episodes for course %s: %v", courseIdStr, err)
			episodeCount = 0
		}

		for _, employee := range employees {
			// Check if assignment already exists for this specific profile combination
			var existingAssignment models.EmployeeAssignedCourse
			err = s.DB.Where("employee_id = ? AND course_id = ? AND profile_type = ? AND profile_id = ?",
				employee.ID, courseId, profileType, profileID).
				First(&existingAssignment).Error

			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				logging.Errorf("Error checking existing assignments for employee %s and course %s: %v", employee.ID.String(), courseIdStr, err)
				return openapi.Response(http.StatusInternalServerError, nil), err
			}

			// Only create assignment if it doesn't already exist for this profile
			if errors.Is(err, gorm.ErrRecordNotFound) {
				logging.Debugf("Creating assignment for employee %s and course %s", employee.ID.String(), courseIdStr)

				// Parse optional due date if provided
				var dueDate *time.Time
				if !employeeGroupsAssignCoursePostRequest.DueDate.IsZero() {
					dueDate = &employeeGroupsAssignCoursePostRequest.DueDate
				}

				assignment := models.EmployeeAssignedCourse{
					ID:                uuid.New(),
					TenantID:          tenantUUID,
					EmployeeID:        employee.ID,
					CourseID:          courseId,
					ProfileType:       profileType,
					ProfileID:         profileID,
					Status:            "pending",
					AssignedAt:        time.Now(),
					DueDate:           dueDate,
					TotalEpisodes:     int(episodeCount),
					EpisodesCompleted: 0,
					CreatedAt:         time.Now(),
					UpdatedAt:         time.Now(),
				}

				err = employeeCourseRepo.Create(&assignment)
				if err != nil {
					logging.Errorf("Error creating assignment for employee %s and course %s: %v", employee.ID.String(), courseIdStr, err)
					// Continue with other assignments even if one fails
					continue
				}
				assignedCount++
			}
		}
	}

	response := map[string]interface{}{
		"message":       "Courses assigned successfully",
		"assignedCount": assignedCount,
	}

	return openapi.Response(200, response), nil
}

// EmployeeGroupsSummaryGet - Get employee group summary statistics
func (s *DefaultAPIService) EmployeeGroupsSummaryGet(ctx context.Context) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	logging.Debugf("EmployeeGroupsSummaryGet: tenantId=%s (length=%d)", tenantID, len(tenantID))
	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		logging.Errorf("EmployeeGroupsSummaryGet: Failed to parse tenantID '%s' (length=%d) as UUID: %v", tenantID, len(tenantID), err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: fmt.Sprintf("Invalid tenant ID: %v", err),
			Code:    400,
		}), nil
	}
	logging.Debugf("EmployeeGroupsSummaryGet: Parsed tenantUUID=%s", tenantUUID.String())

	// Get employee group summary
	groupRepo := db.NewEmployeeGroupRepository(s.DB)
	logging.Debugf("EmployeeGroupsSummaryGet: Calling GetEmployeeGroupSummary with tenantUUID=%s", tenantUUID.String())
	groupSummary, err := groupRepo.GetEmployeeGroupSummary(tenantUUID)
	if err != nil {
		logging.Errorf("EmployeeGroupsSummaryGet: GetEmployeeGroupSummary failed: %v", err)
	} else {
		logging.Debugf("EmployeeGroupsSummaryGet: GetEmployeeGroupSummary succeeded - total=%d, active=%d, inactive=%d", groupSummary.Total, groupSummary.Active, groupSummary.Inactive)
	}
	if err != nil {
		logging.Errorf("Failed to get employee group summary: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get employee group summary",
			Code:    500,
		}), err
	}

	// Build response
	response := map[string]interface{}{
		"total":    groupSummary.Total,
		"active":   groupSummary.Active,
		"inactive": groupSummary.Inactive,
		"riskLevels": map[string]interface{}{
			"low":    groupSummary.RiskLevels.Low,
			"medium": groupSummary.RiskLevels.Medium,
			"high":   groupSummary.RiskLevels.High,
		},
	}

	return openapi.Response(http.StatusOK, response), nil
}
