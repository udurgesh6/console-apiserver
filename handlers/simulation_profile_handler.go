package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	"phishsheriff/common/models"
	openapi "phishsheriff/common/openapi/generated-server/go"
	"phishsheriff/common/utils"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// calculateOccurrences calculates the number of simulation occurrences based on schedule type and date range
func calculateOccurrences(scheduleType string, startDate, endDate int64, launchDates []int64) int {
	if startDate == 0 || endDate == 0 {
		return 0
	}

	start := time.Unix(startDate, 0)
	end := time.Unix(endDate, 0)

	switch scheduleType {
	case "Custom":
		return len(launchDates)
	case "weekly":
		weeks := int(end.Sub(start).Hours() / (24 * 7))
		if weeks < 0 {
			return 0
		}
		return weeks + 1 // Include both start and end weeks
	case "Bi-Weekly":
		weeks := int(end.Sub(start).Hours() / (24 * 7))
		if weeks < 0 {
			return 0
		}
		// For bi-weekly, count how many 2-week periods fit in the range
		// Add 1 to include the starting period
		biWeeks := (weeks / 2) + 1
		return biWeeks
	case "Monthly":
		months := 0
		current := start
		for current.Before(end) || current.Equal(end) {
			months++
			current = current.AddDate(0, 1, 0)
		}
		return months
	default:
		return 0
	}
}

// validateSimulationProfile validates the simulation profile according to business rules
func validateSimulationProfile(profile openapi.SimulationProfilesGet200ResponseInner) error {
	// Validation 1: If Autonomous mode is true (scheduleType is set and not Custom),
	// then minSimulationInterval and maxSimulationFrequency are mandatory
	// We determine autonomous mode by checking if scheduleType is set (not empty and not "Custom")
	if profile.ScheduleType != "" && profile.ScheduleType != "Custom" {
		// If scheduleType is set (indicating autonomous scheduling), validate interval and frequency
		if profile.MinSimulationInterval <= 0 {
			return fmt.Errorf("minSimulationInterval is required when scheduleType is set (autonomous mode)")
		}
		if profile.MaxSimulationFrequency <= 0 {
			return fmt.Errorf("maxSimulationFrequency is required when scheduleType is set (autonomous mode)")
		}
	}

	// Validation 2: When scheduleType is Weekly, launchPreference should be between 1-7
	if profile.ScheduleType == "Weekly" {
		if len(profile.LaunchPreference) == 0 {
			return fmt.Errorf("launchPreference is required when scheduleType is Weekly")
		}
		for _, pref := range profile.LaunchPreference {
			if pref < 1 || pref > 7 {
				return fmt.Errorf("launchPreference values must be between 1-7 when scheduleType is Weekly")
			}
		}
	}

	// Validation 3: When scheduleType is Monthly, launchPreference should be between 1-31
	if profile.ScheduleType == "Monthly" {
		if len(profile.LaunchPreference) == 0 {
			return fmt.Errorf("launchPreference is required when scheduleType is Monthly")
		}
		for _, pref := range profile.LaunchPreference {
			if pref < 1 || pref > 31 {
				return fmt.Errorf("launchPreference values must be between 1-31 when scheduleType is Monthly")
			}
		}
	}

	// Validation 4: Attack Vector List should contain not more than 52. Minimum count should be greater than the number of occurrences
	if len(profile.AttackVectorIds) > 52 {
		return fmt.Errorf("attack vector list cannot contain more than 52 attack vectors")
	}

	if profile.ScheduleType != "" && profile.StartDate > 0 && profile.EndDate > 0 {
		occurrences := calculateOccurrences(profile.ScheduleType, profile.StartDate, profile.EndDate, profile.LaunchDates)
		if len(profile.AttackVectorIds) <= occurrences {
			return fmt.Errorf("attack vector count (%d) must be greater than the number of occurrences (%d) between start and end date", len(profile.AttackVectorIds), occurrences)
		}
	}

	return nil
}

// SimulationProfilesGet - List Simulation profiles
func (s *DefaultAPIService) SimulationProfilesGet(ctx context.Context, limit int32, offset int32, query string, sortKey string, sortDirection string) (openapi.ImplResponse, error) {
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
		"name":      true,
		"createdAt": true,
		"updatedAt": true,
	}
	sortKeyValue := "name" // default
	if sortKey != "" {
		if validSortKeys[sortKey] {
			sortKeyValue = sortKey
		} else {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: fmt.Sprintf("Invalid sortKey: %s. Valid values are: name, createdAt, updatedAt", sortKey),
				Code:    http.StatusBadRequest,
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
				Code:    http.StatusBadRequest,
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

	SimulationProfiles, total, err := db.GetSimulationProfileDao().GetDataManyPaginatedWithQueryAndSort(s.DB, &tenantID, nil, int(limit), int(offset), nameQuery, sortKeyValue, sortDirValue)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	logging.Debugf("SimulationProfilesGet: returned %d profiles out of %d total", len(SimulationProfiles), total)

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Populate employee group and attack vector IDs from membership tables
	egMembershipRepo := db.NewSimulationProfileEmployeeGroupMembershipRepository(s.DB)
	avMembershipRepo := db.NewSimulationProfileAttackVectorMembershipRepository(s.DB)

	for _, profile := range SimulationProfiles {
		profileUUID, err := uuid.Parse(profile.Id)
		if err != nil {
			continue
		}

		// Get employee group memberships
		egMemberships, err := egMembershipRepo.GetBySimulationProfile(tenantUUID, profileUUID)
		if err == nil {
			profile.EmployeeGroupIds = make([]string, 0, len(egMemberships))
			for _, membership := range egMemberships {
				profile.EmployeeGroupIds = append(profile.EmployeeGroupIds, membership.EmployeeGroupID.String())
			}
		}

		// Get attack vector memberships
		avMemberships, err := avMembershipRepo.GetBySimulationProfile(tenantUUID, profileUUID)
		if err == nil {
			profile.AttackVectorIds = make([]string, 0, len(avMemberships))
			for _, membership := range avMemberships {
				profile.AttackVectorIds = append(profile.AttackVectorIds, membership.AttackVectorID.String())
			}
		}
	}

	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	// Optimize: Collect all profile IDs to fetch memberships
	profileIDs := make([]uuid.UUID, 0, len(SimulationProfiles))
	allGroupIDs := make(map[string]bool)

	for _, simulationProfile := range SimulationProfiles {
		profileUUID, err := uuid.Parse(simulationProfile.Id)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
				Message: "Invalid simulation profile ID stored in database",
				Code:    http.StatusInternalServerError,
			}), err
		}
		profileIDs = append(profileIDs, profileUUID)
		// Collect group IDs from populated memberships
		for _, employeeGroupId := range simulationProfile.EmployeeGroupIds {
			allGroupIDs[employeeGroupId] = true
		}
	}

	// Optimize: Fetch employee counts for all groups in one query
	groupCountsMap := make(map[string]int32)
	if len(allGroupIDs) > 0 {
		groupIDList := make([]uuid.UUID, 0, len(allGroupIDs))
		for groupIDStr := range allGroupIDs {
			groupUUID, err := uuid.Parse(groupIDStr)
			if err == nil {
				groupIDList = append(groupIDList, groupUUID)
			}
		}

		if len(groupIDList) > 0 {
			type GroupCountResult struct {
				GroupID uuid.UUID `gorm:"column:group_id"`
				Count   int64     `gorm:"column:employee_count"`
			}
			var groupCounts []GroupCountResult
			err = s.DB.Raw(`
				SELECT 
					group_id,
					COUNT(*) as employee_count
				FROM employees
				WHERE group_id IN ? AND deleted_at IS NULL
				GROUP BY group_id
			`, groupIDList).Scan(&groupCounts).Error
			if err != nil {
				return openapi.Response(http.StatusInternalServerError, nil), err
			}

			for _, gc := range groupCounts {
				groupCountsMap[gc.GroupID.String()] = int32(gc.Count)
			}
		}
	}

	// Optimize: Fetch all memberships in one query
	membershipsMap := make(map[uuid.UUID]int32)
	if len(profileIDs) > 0 {
		var allMemberships []models.SimulationProfileAttackVectorMembership
		err = s.DB.Where("tenant_id = ? AND simulation_profile_id IN ?", tenantUUID, profileIDs).
			Find(&allMemberships).Error
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}

		// Count memberships per profile
		for _, membership := range allMemberships {
			membershipsMap[membership.SimulationProfileID]++
		}
	}

	// Populate counts from pre-fetched data
	for i := range SimulationProfiles {
		simulationProfile := SimulationProfiles[i]
		if simulationProfile == nil {
			continue
		}
		simulationProfile.TargetCount = 0
		for _, employeeGroupId := range simulationProfile.EmployeeGroupIds {
			if count, exists := groupCountsMap[employeeGroupId]; exists {
				simulationProfile.TargetCount += count
			}
		}

		// AttackVectorCount is not part of the OpenAPI spec
		// The count can be derived from len(simulationProfile.AttackVectorIds) if needed
	}

	return openapi.Response(200, SimulationProfiles), nil
}

// SimulationProfilesPut - Create Simulation profile
func (s *DefaultAPIService) SimulationProfilesPost(ctx context.Context, SimulationProfile openapi.SimulationProfilesGet200ResponseInner) (openapi.ImplResponse, error) {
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
			Code:    http.StatusBadRequest,
		}), err
	}

	if strings.TrimSpace(SimulationProfile.Id) == "" {
		SimulationProfile.Id = uuid.New().String()
	}

	profileUUID, err := uuid.Parse(SimulationProfile.Id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid simulation profile ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	membershipRepo := db.NewSimulationProfileAttackVectorMembershipRepository(s.DB)

	// Check if name already exists for this tenant
	existingProfile, err := db.GetSimulationProfileDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"name": SimulationProfile.Name})
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if existingProfile != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Simulation profile with this name already exists",
			Code:    400,
		}), nil
	}

	// Auto-populate MinSimulationInterval and MaxSimulationFrequency if intensity is not "custom"
	switch SimulationProfile.Intensity {
	case "conservative":
		SimulationProfile.MinSimulationInterval = 14 // e.g., every 2 weeks
		SimulationProfile.MaxSimulationFrequency = 1 // e.g., once per month
	case "moderate":
		SimulationProfile.MinSimulationInterval = 7  // e.g., every week
		SimulationProfile.MaxSimulationFrequency = 2 // e.g., twice per month
	case "aggressive":
		SimulationProfile.MinSimulationInterval = 3  // e.g., every 3 days
		SimulationProfile.MaxSimulationFrequency = 4 // e.g., four times per month
		// If "custom", do not override user-provided values
	}

	// Validate simulation interval and frequency
	if SimulationProfile.MinSimulationInterval <= 0 {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Minimum simulation interval must be greater than 0",
			Code:    400,
		}), nil
	}

	if SimulationProfile.MaxSimulationFrequency <= 0 {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Maximum simulation frequency must be greater than 0",
			Code:    400,
		}), nil
	}

	// Validate simulation profile according to business rules
	if err := validateSimulationProfile(SimulationProfile); err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    400,
		}), nil
	}

	// Handle isActive field similar to PUT handler
	if SimulationProfile.IsActive {
		// If the simulation profile is active, set the start date to today
		SimulationProfile.StartDate = time.Now().Unix()
		//if end date is not provided then set it to 1 year from start date (Unix timestamp)
		if SimulationProfile.EndDate == 0 {
			SimulationProfile.EndDate = SimulationProfile.StartDate + 365*24*60*60 //1 year
		} else {
			//if end date is provided, it should be at least 30 days from start date
			if SimulationProfile.EndDate < SimulationProfile.StartDate+30*24*60*60 {
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "End date must be at least 30 days from start date",
					Code:    400,
				}), nil
			}
		}
	} else {
		// If not active, set start date and end date to 0
		SimulationProfile.StartDate = 0
		SimulationProfile.EndDate = 0
	}

	// Check if there are enough email templates to start the simulation period (only if active)
	if SimulationProfile.IsActive {
		//Make sure that targets are not empty
		if len(SimulationProfile.EmployeeGroupIds) == 0 {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Targets are required",
				Code:    400,
			}), nil
		}
		//check if all employee groups are in the system
		groupRepo := db.NewEmployeeGroupRepository(s.DB)
		for _, employeeGroupId := range SimulationProfile.EmployeeGroupIds {
			groupUUID, err := uuid.Parse(employeeGroupId)
			if err != nil {
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "Invalid employee group ID",
					Code:    400,
				}), err
			}

			employeeGroup, err := groupRepo.GetByID(groupUUID)
			if err != nil {
				return openapi.Response(http.StatusInternalServerError, nil), err
			}
			if employeeGroup == nil {
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "Employee group " + employeeGroupId + " does not exist",
					Code:    400,
				}), nil
			}
			//get all employees in the employee group
			employees, err := db.GetEmployeesByGroup(s.DB, employeeGroupId)
			if err != nil {
				return openapi.Response(http.StatusInternalServerError, nil), err
			}
			if len(employees) == 0 {
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "Employee group " + employeeGroupId + " has no employees",
					Code:    400,
				}), nil
			}
		}

		SimulationProfile.State = "running"
	}

	existingSimulationProfiles, err := db.GetSimulationProfileDao().GetDataMany(s.DB, &tenantID, map[string]interface{}{})
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	for _, existingSimulationProfile := range existingSimulationProfiles {
		if existingSimulationProfile.Id != SimulationProfile.Id {
			intersection := utils.Intersect(SimulationProfile.EmployeeGroupIds, existingSimulationProfile.EmployeeGroupIds)
			if len(intersection) == 1 {
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "Employee group " + strings.Join(intersection, ", ") + " is already assigned to another simulation profile (" + existingSimulationProfile.Name + ")",
					Code:    400,
				}), nil
			} else if len(intersection) > 1 {
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "Employee groups " + strings.Join(intersection, ", ") + " are already assigned to another simulation profile (" + existingSimulationProfile.Name + ")",
					Code:    400,
				}), nil
			}
		}
	}

	SimulationProfile.TenantId = tenantID
	err = db.GetSimulationProfileDao().Create(s.DB, &tenantID, &SimulationProfile)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Create employee group memberships
	egMembershipRepo := db.NewSimulationProfileEmployeeGroupMembershipRepository(s.DB)
	if len(SimulationProfile.EmployeeGroupIds) > 0 {
		for _, groupIDStr := range SimulationProfile.EmployeeGroupIds {
			groupID, err := uuid.Parse(groupIDStr)
			if err != nil {
				continue
			}
			// Check if membership already exists
			exists, err := egMembershipRepo.Exists(tenantUUID, profileUUID, groupID)
			if err != nil {
				continue
			}
			if !exists {
				membership := &models.SimulationProfileEmployeeGroupMembership{
					TenantID:            tenantUUID,
					SimulationProfileID: profileUUID,
					EmployeeGroupID:     groupID,
					IsActive:            true,
				}
				if err := egMembershipRepo.Create(membership); err != nil {
					logging.Errorf("Failed to create employee group membership: %v", err)
				}
			}
		}
	}

	// Create attack vector memberships
	if len(SimulationProfile.AttackVectorIds) > 0 {
		for _, vectorIDStr := range SimulationProfile.AttackVectorIds {
			vectorID, err := uuid.Parse(vectorIDStr)
			if err != nil {
				continue
			}
			// Check if membership already exists
			exists, err := membershipRepo.Exists(tenantUUID, profileUUID, vectorID)
			if err != nil {
				continue
			}
			if !exists {
				membership := &models.SimulationProfileAttackVectorMembership{
					TenantID:            tenantUUID,
					SimulationProfileID: profileUUID,
					AttackVectorID:      vectorID,
					IsActive:            true,
				}
				if err := membershipRepo.Create(membership); err != nil {
					logging.Errorf("Failed to create attack vector membership: %v", err)
				}
			}
		}
	}

	if SimulationProfile.UseSystemEmailTemplates {
		if err := s.syncDefaultAttackVectorsForProfile(tenantUUID, tenantID, profileUUID); err != nil {
			return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
				Message: "Failed to attach default attack vectors",
				Code:    http.StatusInternalServerError,
			}), err
		}
	}

	if SimulationProfile.IsActive {
		totalVectors, err := membershipRepo.CountActiveByProfile(tenantUUID, profileUUID)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
		requiredVectors := int((SimulationProfile.EndDate - SimulationProfile.StartDate) / 86400 / int64(SimulationProfile.MinSimulationInterval))
		if requiredVectors < 1 {
			requiredVectors = 1
		}
		if int(totalVectors) < requiredVectors && !SimulationProfile.DebugMode {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Not enough attack vectors to cover the simulation profile, required: " + strconv.Itoa(requiredVectors) + ", available: " + strconv.Itoa(int(totalVectors)),
				Code:    400,
			}), nil
		}
	}

	return openapi.Response(202, SimulationProfile), nil
}

// SimulationProfilesIdGet - Get Simulation profile by ID
func (s *DefaultAPIService) SimulationProfilesIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	profile, err := db.GetSimulationProfileDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"id": id})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, nil), nil
		}
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), err
	}
	profileUUID, err := uuid.Parse(profile.Id)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Invalid simulation profile ID in database",
			Code:    http.StatusInternalServerError,
		}), err
	}

	// Populate employee group IDs from membership table
	egMembershipRepo := db.NewSimulationProfileEmployeeGroupMembershipRepository(s.DB)
	egMemberships, err := egMembershipRepo.GetBySimulationProfile(tenantUUID, profileUUID)
	if err == nil {
		profile.EmployeeGroupIds = make([]string, 0, len(egMemberships))
		for _, membership := range egMemberships {
			profile.EmployeeGroupIds = append(profile.EmployeeGroupIds, membership.EmployeeGroupID.String())
		}
	}

	// Populate attack vector IDs from membership table
	avMembershipRepo := db.NewSimulationProfileAttackVectorMembershipRepository(s.DB)
	avMemberships, err := avMembershipRepo.GetBySimulationProfile(tenantUUID, profileUUID)
	if err == nil {
		profile.AttackVectorIds = make([]string, 0, len(avMemberships))
		for _, membership := range avMemberships {
			profile.AttackVectorIds = append(profile.AttackVectorIds, membership.AttackVectorID.String())
		}
	}

	// Optimize: Calculate target count from employee groups in one query
	profile.TargetCount = 0
	if len(profile.EmployeeGroupIds) > 0 {
		groupIDList := make([]uuid.UUID, 0, len(profile.EmployeeGroupIds))
		for _, employeeGroupId := range profile.EmployeeGroupIds {
			groupUUID, err := uuid.Parse(employeeGroupId)
			if err == nil {
				groupIDList = append(groupIDList, groupUUID)
			}
		}

		if len(groupIDList) > 0 {
			type GroupCountResult struct {
				GroupID uuid.UUID `gorm:"column:group_id"`
				Count   int64     `gorm:"column:employee_count"`
			}
			var groupCounts []GroupCountResult
			err = s.DB.Raw(`
				SELECT 
					group_id,
					COUNT(*) as employee_count
				FROM employees
				WHERE group_id IN ? AND deleted_at IS NULL
				GROUP BY group_id
			`, groupIDList).Scan(&groupCounts).Error
			if err != nil {
				return openapi.Response(http.StatusInternalServerError, nil), err
			}

			for _, gc := range groupCounts {
				profile.TargetCount += int32(gc.Count)
			}
		}
	}

	// Optimize: Fetch memberships count in one query
	var membershipCount int64
	err = s.DB.Model(&models.SimulationProfileAttackVectorMembership{}).
		Where("tenant_id = ? AND simulation_profile_id = ?", tenantUUID, profileUUID).
		Count(&membershipCount).Error
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	// AttackVectorCount is not part of the OpenAPI spec
	// The count can be derived from len(profile.AttackVectorIds) if needed

	return openapi.Response(200, *profile), nil
}

// SimulationProfilesIdPut - Update Simulation profile
func (s *DefaultAPIService) SimulationProfilesIdPut(ctx context.Context, id string, SimulationProfile openapi.SimulationProfilesGet200ResponseInner) (openapi.ImplResponse, error) {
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
			Code:    http.StatusBadRequest,
		}), err
	}

	profileUUID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid simulation profile ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	membershipRepo := db.NewSimulationProfileAttackVectorMembershipRepository(s.DB)

	// Check if the Simulation profile exists
	existingProfile, err := db.GetSimulationProfileDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"id": id})
	if existingProfile == nil {
		return openapi.Response(http.StatusNotFound, nil), nil
	}

	isDefaultEmailTemplatesChanged := SimulationProfile.UseSystemEmailTemplates != existingProfile.UseSystemEmailTemplates

	// Check if name already exists for this tenant (excluding current profile)
	if SimulationProfile.Name != existingProfile.Name {
		duplicateProfile, err := db.GetSimulationProfileDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"name": SimulationProfile.Name})
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
		if duplicateProfile != nil {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Simulation profile with this name already exists",
				Code:    400,
			}), nil
		}
	}

	// Auto-populate MinSimulationInterval and MaxSimulationFrequency if intensity is not "custom"
	switch SimulationProfile.Intensity {
	case "conservative":
		SimulationProfile.MinSimulationInterval = 14 // e.g., every 2 weeks
		SimulationProfile.MaxSimulationFrequency = 1 // e.g., once per month
	case "moderate":
		SimulationProfile.MinSimulationInterval = 7  // e.g., every week
		SimulationProfile.MaxSimulationFrequency = 2 // e.g., twice per month
	case "aggressive":
		SimulationProfile.MinSimulationInterval = 3  // e.g., every 3 days
		SimulationProfile.MaxSimulationFrequency = 4 // e.g., four times per month
	}
	logging.Infof("SimulationProfile: %+v", SimulationProfile)

	// Validate simulation interval and frequency
	if SimulationProfile.MinSimulationInterval <= 0 {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Minimum simulation interval must be greater than 0",
			Code:    400,
		}), nil
	}

	if SimulationProfile.MaxSimulationFrequency <= 0 {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Maximum simulation frequency must be greater than 0",
			Code:    400,
		}), nil
	}

	// Validate simulation profile according to business rules
	if err := validateSimulationProfile(SimulationProfile); err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    400,
		}), nil
	}

	if isDefaultEmailTemplatesChanged {
		profileUUID, err := uuid.Parse(id)
		if err != nil {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Invalid simulation profile ID",
				Code:    http.StatusBadRequest,
			}), err
		}
		if SimulationProfile.UseSystemEmailTemplates {
			if err := s.syncDefaultAttackVectorsForProfile(tenantUUID, tenantID, profileUUID); err != nil {
				return openapi.Response(http.StatusInternalServerError, nil), err
			}
		} else {
			if err := s.removeDefaultAttackVectorsFromProfile(tenantUUID, tenantID, profileUUID); err != nil {
				return openapi.Response(http.StatusInternalServerError, nil), err
			}
		}
	}

	//If the simulation profile is active and was not active before, set the start date to today
	if SimulationProfile.IsActive && !existingProfile.IsActive {
		SimulationProfile.StartDate = time.Now().Unix()
		//if end date is not provided then set it to 1 year from start date (Unix timestamp)
		if SimulationProfile.EndDate == 0 {
			SimulationProfile.EndDate = SimulationProfile.StartDate + 365*24*60*60 //1 year
		} else {
			//if end date is provided, it should be at least 30 days from start date
			if SimulationProfile.EndDate < SimulationProfile.StartDate+30*24*60*60 && !SimulationProfile.DebugMode {
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "End date must be at least 30 days from start date",
					Code:    400,
				}), nil
			}
		}

		//Check if there are enough attack vectors to start the simulation period
		totalTemplates, err := membershipRepo.CountActiveByProfile(tenantUUID, profileUUID)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}

		// total templates should be sufficient for the simulation period (end date - start date)
		maxSimulationEvents := int((SimulationProfile.EndDate-SimulationProfile.StartDate)/86400) / int(SimulationProfile.MinSimulationInterval)
		if int(totalTemplates) < maxSimulationEvents && !SimulationProfile.DebugMode {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Not enough attack vectors to cover the simulation profile, required: " + strconv.Itoa(maxSimulationEvents) + ", available: " + strconv.Itoa(int(totalTemplates)),
				Code:    400,
			}), nil
		}

		SimulationProfile.State = "running"
	} else {
		SimulationProfile.StartDate = 0
		SimulationProfile.EndDate = 0
		SimulationProfile.State = "ready"
	}

	existingSimulationProfiles, err := db.GetSimulationProfileDao().GetDataMany(s.DB, &tenantID, map[string]interface{}{})
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	for _, existingSimulationProfile := range existingSimulationProfiles {
		if existingSimulationProfile.Id != id {
			intersection := utils.Intersect(SimulationProfile.EmployeeGroupIds, existingSimulationProfile.EmployeeGroupIds)
			if len(intersection) == 1 {
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "Employee group " + strings.Join(intersection, ", ") + " is already assigned to another simulation profile (" + existingSimulationProfile.Name + ")",
					Code:    400,
				}), nil
			} else if len(intersection) > 1 {
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "Employee groups " + strings.Join(intersection, ", ") + " are already assigned to another simulation profile (" + existingSimulationProfile.Name + ")",
					Code:    400,
				}), nil
			}
		}
	}

	// Update fields of existingProfile with values from SimulationProfile
	existingProfile.Name = SimulationProfile.Name
	existingProfile.Description = SimulationProfile.Description
	existingProfile.MinSimulationInterval = SimulationProfile.MinSimulationInterval
	existingProfile.MaxSimulationFrequency = SimulationProfile.MaxSimulationFrequency
	existingProfile.Intensity = SimulationProfile.Intensity
	existingProfile.State = SimulationProfile.State
	existingProfile.UseSystemEmailTemplates = SimulationProfile.UseSystemEmailTemplates
	// AttackVectorCount is not part of the OpenAPI spec
	existingProfile.StartDate = SimulationProfile.StartDate
	existingProfile.EndDate = SimulationProfile.EndDate
	existingProfile.EmployeeGroupIds = SimulationProfile.EmployeeGroupIds
	existingProfile.IsActive = SimulationProfile.IsActive
	existingProfile.DebugMode = SimulationProfile.DebugMode
	existingProfile.CategoryId = SimulationProfile.CategoryId
	existingProfile.AttackVectorIds = SimulationProfile.AttackVectorIds
	existingProfile.SimulationTrackingDuration = SimulationProfile.SimulationTrackingDuration
	existingProfile.ScheduleType = SimulationProfile.ScheduleType
	existingProfile.LaunchPreference = SimulationProfile.LaunchPreference
	existingProfile.LaunchDates = SimulationProfile.LaunchDates

	// Use updated existingProfile to update db
	err = db.GetSimulationProfileDao().UpdateData(s.DB, &tenantID, id, existingProfile)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Update employee group memberships
	egMembershipRepo := db.NewSimulationProfileEmployeeGroupMembershipRepository(s.DB)
	// Delete all existing memberships
	if err := egMembershipRepo.DeleteByProfile(tenantUUID, profileUUID); err != nil {
		logging.Errorf("Failed to delete employee group memberships: %v", err)
	}
	// Create new memberships
	if len(SimulationProfile.EmployeeGroupIds) > 0 {
		for _, groupIDStr := range SimulationProfile.EmployeeGroupIds {
			groupID, err := uuid.Parse(groupIDStr)
			if err != nil {
				continue
			}
			membership := &models.SimulationProfileEmployeeGroupMembership{
				TenantID:            tenantUUID,
				SimulationProfileID: profileUUID,
				EmployeeGroupID:     groupID,
				IsActive:            true,
			}
			if err := egMembershipRepo.Create(membership); err != nil {
				logging.Errorf("Failed to create employee group membership: %v", err)
			}
		}
	}

	// Update attack vector memberships
	// Delete all existing memberships
	if err := membershipRepo.DeleteByProfile(tenantUUID, profileUUID); err != nil {
		logging.Errorf("Failed to delete attack vector memberships: %v", err)
	}
	// Create new memberships
	if len(SimulationProfile.AttackVectorIds) > 0 {
		for _, vectorIDStr := range SimulationProfile.AttackVectorIds {
			vectorID, err := uuid.Parse(vectorIDStr)
			if err != nil {
				continue
			}
			membership := &models.SimulationProfileAttackVectorMembership{
				TenantID:            tenantUUID,
				SimulationProfileID: profileUUID,
				AttackVectorID:      vectorID,
				IsActive:            true,
			}
			if err := membershipRepo.Create(membership); err != nil {
				logging.Errorf("Failed to create attack vector membership: %v", err)
			}
		}
	}

	// Populate the response with updated memberships
	egMemberships, err := egMembershipRepo.GetBySimulationProfile(tenantUUID, profileUUID)
	if err == nil {
		existingProfile.EmployeeGroupIds = make([]string, 0, len(egMemberships))
		for _, membership := range egMemberships {
			existingProfile.EmployeeGroupIds = append(existingProfile.EmployeeGroupIds, membership.EmployeeGroupID.String())
		}
	}

	avMemberships, err := membershipRepo.GetBySimulationProfile(tenantUUID, profileUUID)
	if err == nil {
		existingProfile.AttackVectorIds = make([]string, 0, len(avMemberships))
		for _, membership := range avMemberships {
			existingProfile.AttackVectorIds = append(existingProfile.AttackVectorIds, membership.AttackVectorID.String())
		}
	}

	return openapi.Response(200, *existingProfile), nil
}

// SimulationProfilesIdDelete - Delete Simulation profile
func (s *DefaultAPIService) SimulationProfilesIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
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
			Code:    http.StatusBadRequest,
		}), err
	}

	// Check if the Simulation profile exists
	existingProfile, err := db.GetSimulationProfileDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"id": id})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, nil), nil
		}
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if existingProfile == nil {
		return openapi.Response(http.StatusNotFound, nil), nil
	}

	err = db.GetSimulationProfileDao().Delete(s.DB, &tenantID, id)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	membershipRepo := db.NewSimulationProfileAttackVectorMembershipRepository(s.DB)
	profileUUID, err := uuid.Parse(id)
	if err == nil {
		if err := membershipRepo.DeleteByProfile(tenantUUID, profileUUID); err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
	}

	return openapi.Response(204, nil), nil
}
