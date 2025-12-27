package handlers

import (
	"context"
	"net/http"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	"phishsheriff/common/models"
	openapi "phishsheriff/common/openapi/generated-server/go"
	"phishsheriff/console-apiserver/services"

	"github.com/google/uuid"
)

// TrainingProfilesPost - Create a training profile
func (s *DefaultAPIService) TrainingProfilesPost(ctx context.Context, request openapi.TrainingProfileRequest) (openapi.ImplResponse, error) {
	logging.Debugf("TrainingProfilesPost called")

	// Extract tenant ID from context
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		logging.Errorf("Invalid tenant ID: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), nil
	}

	// Validate request
	if request.Name == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Name is required",
			Code:    400,
		}), nil
	}

	if len(request.GroupIds) == 0 {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "At least one group is required",
			Code:    400,
		}), nil
	}

	if len(request.CourseIds) == 0 {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "At least one course is required",
			Code:    400,
		}), nil
	}

	// Create training profile
	var descriptionPtr *string
	if request.Description != "" {
		descriptionPtr = &request.Description
	}
	profile := &models.TrainingProfile{
		TenantID:    tenantID,
		Name:        request.Name,
		Description: descriptionPtr,
		IsActive:    request.IsActive,
	}

	repo := db.NewTrainingProfileRepository(s.DB)
	if err := repo.Create(profile); err != nil {
		logging.Errorf("Failed to create training profile: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to create training profile",
			Code:    500,
		}), nil
	}

	// Add groups
	groupIDs := make([]uuid.UUID, len(request.GroupIds))
	for i, groupIDStr := range request.GroupIds {
		groupID, err := uuid.Parse(groupIDStr)
		if err != nil {
			logging.Errorf("Invalid group ID: %s", groupIDStr)
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Invalid group ID: " + groupIDStr,
				Code:    400,
			}), nil
		}
		groupIDs[i] = groupID
	}

	if err := repo.SetGroups(profile.ID, groupIDs); err != nil {
		logging.Errorf("Failed to set groups: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to set groups",
			Code:    500,
		}), nil
	}

	// Add courses
	courseIDs := make([]uuid.UUID, len(request.CourseIds))
	for i, courseIDStr := range request.CourseIds {
		courseID, err := uuid.Parse(courseIDStr)
		if err != nil {
			logging.Errorf("Invalid course ID: %s", courseIDStr)
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Invalid course ID: " + courseIDStr,
				Code:    400,
			}), nil
		}
		courseIDs[i] = courseID
	}

	if err := repo.SetCourses(profile.ID, courseIDs); err != nil {
		logging.Errorf("Failed to set courses: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to set courses",
			Code:    500,
		}), nil
	}

	// Fetch groups and courses for the profile
	groupIDs, err2 := repo.GetGroups(profile.ID)
	if err2 != nil {
		logging.Errorf("Failed to get groups: %v", err2)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get groups",
			Code:    500,
		}), nil
	}

	courseIDsResult, err3 := repo.GetCourses(profile.ID)
	if err3 != nil {
		logging.Errorf("Failed to get courses: %v", err3)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get courses",
			Code:    500,
		}), nil
	}

	// Convert to API response
	response := mapTrainingProfileToAPI(profile, groupIDs, courseIDsResult)
	return openapi.Response(http.StatusCreated, response), nil
}

// TrainingProfilesGet - List training profiles
func (s *DefaultAPIService) TrainingProfilesGet(ctx context.Context) (openapi.ImplResponse, error) {
	logging.Debugf("TrainingProfilesGet called")

	// Extract tenant ID from context
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		logging.Errorf("Invalid tenant ID: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), nil
	}

	repo := db.NewTrainingProfileRepository(s.DB)
	profiles, err := repo.GetByTenant(tenantID)
	if err != nil {
		logging.Errorf("Failed to get training profiles: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get training profiles",
			Code:    500,
		}), nil
	}

	// Convert to API response with groups and courses
	var response []openapi.TrainingProfile
	for _, profile := range profiles {
		groupIDs, err := repo.GetGroups(profile.ID)
		if err != nil {
			logging.Errorf("Failed to get groups for profile %s: %v", profile.ID, err)
			groupIDs = []uuid.UUID{} // Continue with empty array
		}

		courseIDs, err := repo.GetCourses(profile.ID)
		if err != nil {
			logging.Errorf("Failed to get courses for profile %s: %v", profile.ID, err)
			courseIDs = []uuid.UUID{} // Continue with empty array
		}

		response = append(response, mapTrainingProfileToAPI(&profile, groupIDs, courseIDs))
	}

	return openapi.Response(http.StatusOK, response), nil
}

// TrainingProfilesProfileIdGet - Get a training profile
func (s *DefaultAPIService) TrainingProfilesProfileIdGet(ctx context.Context, profileId string) (openapi.ImplResponse, error) {
	logging.Debugf("TrainingProfilesProfileIdGet called for profile: %s", profileId)

	// Extract tenant ID from context
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		logging.Errorf("Invalid tenant ID: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), nil
	}

	profileID, err := uuid.Parse(profileId)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid profile ID",
			Code:    400,
		}), nil
	}

	repo := db.NewTrainingProfileRepository(s.DB)
	profile, err := repo.GetByID(tenantID, profileID)
	if err != nil {
		logging.Errorf("Failed to get training profile: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get training profile",
			Code:    500,
		}), nil
	}

	if profile == nil {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Training profile not found",
			Code:    404,
		}), nil
	}

	// Fetch groups and courses for the profile
	groupIDs, err2 := repo.GetGroups(profile.ID)
	if err2 != nil {
		logging.Errorf("Failed to get groups: %v", err2)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get groups",
			Code:    500,
		}), nil
	}

	courseIDsResult, err3 := repo.GetCourses(profile.ID)
	if err3 != nil {
		logging.Errorf("Failed to get courses: %v", err3)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get courses",
			Code:    500,
		}), nil
	}

	response := mapTrainingProfileToAPI(profile, groupIDs, courseIDsResult)
	return openapi.Response(http.StatusOK, response), nil
}

// TrainingProfilesProfileIdPut - Update a training profile
func (s *DefaultAPIService) TrainingProfilesProfileIdPut(ctx context.Context, profileId string, request openapi.TrainingProfileRequest) (openapi.ImplResponse, error) {
	logging.Debugf("TrainingProfilesProfileIdPut called for profile: %s", profileId)

	// Extract tenant ID from context
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		logging.Errorf("Invalid tenant ID: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), nil
	}

	profileID, err := uuid.Parse(profileId)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid profile ID",
			Code:    400,
		}), nil
	}

	repo := db.NewTrainingProfileRepository(s.DB)
	profile, err := repo.GetByID(tenantID, profileID)
	if err != nil {
		logging.Errorf("Failed to get training profile: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get training profile",
			Code:    500,
		}), nil
	}

	if profile == nil {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Training profile not found",
			Code:    404,
		}), nil
	}

	// Update fields - since all fields are non-pointers, we update if non-zero values are provided
	if request.Name != "" {
		profile.Name = request.Name
	}
	// For description, empty string means clear it (set to nil)
	if request.Description == "" {
		profile.Description = nil
	} else {
		description := request.Description
		profile.Description = &description
	}
	// Note: IsActive is a boolean, so we can't distinguish between "not provided" and "false"
	// We'll update it if it's explicitly set to true, but this is a limitation of non-pointer types
	// For now, we'll always update it if the request contains the field
	profile.IsActive = request.IsActive

	if err := repo.Update(tenantID, profile); err != nil {
		logging.Errorf("Failed to update training profile: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to update training profile",
			Code:    500,
		}), nil
	}

	// Update groups if provided
	if len(request.GroupIds) > 0 {
		groupIDs := make([]uuid.UUID, len(request.GroupIds))
		for i, groupIDStr := range request.GroupIds {
			groupID, err := uuid.Parse(groupIDStr)
			if err != nil {
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "Invalid group ID: " + groupIDStr,
					Code:    400,
				}), nil
			}
			groupIDs[i] = groupID
		}
		if err := repo.SetGroups(profile.ID, groupIDs); err != nil {
			logging.Errorf("Failed to set groups: %v", err)
			return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
				Message: "Failed to set groups",
				Code:    500,
			}), nil
		}
	}

	// Update courses if provided
	if len(request.CourseIds) > 0 {
		courseIDs := make([]uuid.UUID, len(request.CourseIds))
		for i, courseIDStr := range request.CourseIds {
			courseID, err := uuid.Parse(courseIDStr)
			if err != nil {
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "Invalid course ID: " + courseIDStr,
					Code:    400,
				}), nil
			}
			courseIDs[i] = courseID
		}
		if err := repo.SetCourses(profile.ID, courseIDs); err != nil {
			logging.Errorf("Failed to set courses: %v", err)
			return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
				Message: "Failed to set courses",
				Code:    500,
			}), nil
		}
	}

	// Get updated profile
	updatedProfile, err := repo.GetByID(tenantID, profileID)
	if err != nil {
		logging.Errorf("Failed to get updated training profile: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get updated training profile",
			Code:    500,
		}), nil
	}

	// Fetch groups and courses for the profile
	groupIDs, err4 := repo.GetGroups(updatedProfile.ID)
	if err4 != nil {
		logging.Errorf("Failed to get groups: %v", err4)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get groups",
			Code:    500,
		}), nil
	}

	courseIDsResult, err5 := repo.GetCourses(updatedProfile.ID)
	if err5 != nil {
		logging.Errorf("Failed to get courses: %v", err5)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get courses",
			Code:    500,
		}), nil
	}

	response := mapTrainingProfileToAPI(updatedProfile, groupIDs, courseIDsResult)
	return openapi.Response(http.StatusOK, response), nil
}

// TrainingProfilesProfileIdDelete - Delete a training profile
func (s *DefaultAPIService) TrainingProfilesProfileIdDelete(ctx context.Context, profileId string) (openapi.ImplResponse, error) {
	logging.Debugf("TrainingProfilesProfileIdDelete called for profile: %s", profileId)

	// Extract tenant ID from context
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		logging.Errorf("Invalid tenant ID: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), nil
	}

	profileID, err := uuid.Parse(profileId)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid profile ID",
			Code:    400,
		}), nil
	}

	repo := db.NewTrainingProfileRepository(s.DB)
	if err := repo.Delete(tenantID, profileID); err != nil {
		logging.Errorf("Failed to delete training profile: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to delete training profile",
			Code:    500,
		}), nil
	}

	return openapi.Response(http.StatusOK, map[string]string{
		"message": "Training profile deleted successfully",
	}), nil
}

// TrainingProfilesProfileIdActivatePost - Activate a training profile
func (s *DefaultAPIService) TrainingProfilesProfileIdActivatePost(ctx context.Context, profileId string) (openapi.ImplResponse, error) {
	logging.Debugf("TrainingProfilesProfileIdActivatePost called for profile: %s", profileId)

	// Extract tenant ID from context
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		logging.Errorf("Invalid tenant ID: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), nil
	}

	profileID, err := uuid.Parse(profileId)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid profile ID",
			Code:    400,
		}), nil
	}

	// Update profile to active
	repo := db.NewTrainingProfileRepository(s.DB)
	profile, err := repo.GetByID(tenantID, profileID)
	if err != nil || profile == nil {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Training profile not found",
			Code:    404,
		}), nil
	}

	profile.IsActive = true
	if err := repo.Update(tenantID, profile); err != nil {
		logging.Errorf("Failed to activate training profile: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to activate training profile",
			Code:    500,
		}), nil
	}

	// Create assignments
	trainingProfileService := services.NewTrainingProfileService(s.DB)
	if err := trainingProfileService.CreateAssignmentsForProfile(tenantID, profileID); err != nil {
		logging.Errorf("Failed to create assignments: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to create assignments: " + err.Error(),
			Code:    500,
		}), nil
	}

	return openapi.Response(http.StatusOK, map[string]string{
		"message": "Profile activated successfully",
	}), nil
}

// TrainingProfilesProfileIdDeactivatePost - Deactivate a training profile
func (s *DefaultAPIService) TrainingProfilesProfileIdDeactivatePost(ctx context.Context, profileId string) (openapi.ImplResponse, error) {
	logging.Debugf("TrainingProfilesProfileIdDeactivatePost called for profile: %s", profileId)

	// Extract tenant ID from context
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		logging.Errorf("Invalid tenant ID: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), nil
	}

	profileID, err := uuid.Parse(profileId)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid profile ID",
			Code:    400,
		}), nil
	}

	// Update profile to inactive
	repo := db.NewTrainingProfileRepository(s.DB)
	profile, err := repo.GetByID(tenantID, profileID)
	if err != nil || profile == nil {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Training profile not found",
			Code:    404,
		}), nil
	}

	profile.IsActive = false
	if err := repo.Update(tenantID, profile); err != nil {
		logging.Errorf("Failed to deactivate training profile: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to deactivate training profile",
			Code:    500,
		}), nil
	}

	return openapi.Response(http.StatusOK, map[string]string{
		"message": "Profile deactivated successfully",
	}), nil
}

// mapTrainingProfileToAPI converts a models.TrainingProfile to openapi.TrainingProfile
func mapTrainingProfileToAPI(profile *models.TrainingProfile, groupIDs []uuid.UUID, courseIDs []uuid.UUID) openapi.TrainingProfile {
	apiProfile := openapi.TrainingProfile{
		Id:        profile.ID.String(),
		TenantId:  profile.TenantID.String(),
		Name:      profile.Name,
		IsActive:  profile.IsActive,
		CreatedAt: profile.CreatedAt,
		UpdatedAt: profile.UpdatedAt,
	}

	if profile.Description != nil {
		apiProfile.Description = *profile.Description
	}
	if profile.StartDate != nil {
		apiProfile.StartDate = *profile.StartDate
	}
	if profile.EndDate != nil {
		apiProfile.EndDate = *profile.EndDate
	}

	// Convert group IDs to string array
	groupIDStrings := make([]string, len(groupIDs))
	for i, id := range groupIDs {
		groupIDStrings[i] = id.String()
	}
	apiProfile.GroupIds = groupIDStrings

	// Convert course IDs to string array
	courseIDStrings := make([]string, len(courseIDs))
	for i, id := range courseIDs {
		courseIDStrings[i] = id.String()
	}
	apiProfile.CourseIds = courseIDStrings

	return apiProfile
}
