package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	"phishsheriff/common/models"
	"phishsheriff/common/utils"
	"phishsheriff/console-apiserver/services"

	openapi "phishsheriff/common/openapi/generated-server/go"

	"github.com/google/uuid"
)

// Course-related endpoint implementations

// CoursesGet implements GET /courses
func (s *DefaultAPIService) CoursesGet(ctx context.Context, categoryId string, limit int32, offset int32, query string, sortKey string, sortDirection string) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse category if provided
	var category *string
	if categoryId != "" {
		category = &categoryId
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

	// Get courses
	courses, total, err := s.courseService.GetCoursesWithQueryAndSort(ctx, category, int(limit), int(offset), nameQuery, sortKeyValue, sortDirValue)
	if err != nil {
		logging.Errorf("Failed to get courses: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Convert to API response format
	response := openapi.CoursesGet200Response{
		Courses: make([]openapi.CoursesGet200ResponseCoursesInner, len(courses)),
		Total:   int32(total),
		Limit:   limit,
		Offset:  offset,
	}

	for i, course := range courses {
		response.Courses[i] = s.convertCourseToAPI(course)
	}

	return openapi.Response(http.StatusOK, response), nil
}

// CoursesPost implements POST /courses
func (s *DefaultAPIService) CoursesPost(ctx context.Context, coursesPostRequest openapi.CoursesPostRequest) (openapi.ImplResponse, error) {

	// Convert to service model
	courseData := services.CourseCreateRequest{
		Name:        coursesPostRequest.Name,
		Description: coursesPostRequest.Description,
		Category:    coursesPostRequest.Category,
		Episodes:    make([]services.EpisodeCreateRequest, len(coursesPostRequest.Episodes)),
	}

	for i, episode := range coursesPostRequest.Episodes {
		// Convert video URLs
		videoUrls := make([]services.VideoUrlRequest, len(episode.Video))
		for j, videoUrl := range episode.Video {
			videoUrls[j] = services.VideoUrlRequest{
				Language: videoUrl.Language,
				URL:      videoUrl.Url,
			}
		}

		// Convert subtitle URLs
		subtitleUrls := make([]services.SubtitleUrlRequest, len(episode.Subtitle))
		for j, subtitleUrl := range episode.Subtitle {
			subtitleUrls[j] = services.SubtitleUrlRequest{
				Language: subtitleUrl.Language,
				URL:      subtitleUrl.Url,
			}
		}

		courseData.Episodes[i] = services.EpisodeCreateRequest{
			Title:       episode.Title,
			Description: episode.Description,
			Order:       int(episode.Order),
			Video:       videoUrls,
			Subtitle:    subtitleUrls,
		}
	}

	// Create course
	course, err := s.courseService.CreateCourse(ctx, courseData)
	if err != nil {
		logging.Errorf("Failed to create course: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Convert to API response
	response := s.convertCourseToAPI(*course)
	return openapi.Response(http.StatusCreated, response), nil
}

// CoursesIdGet implements GET /courses/{id}
func (s *DefaultAPIService) CoursesIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse course ID
	courseID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid course ID",
			Code:    400,
		}), err
	}

	// Get course
	course, err := s.courseService.GetCourse(ctx, courseID)
	if err != nil {
		if err.Error() == "course not found" {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "Course not found",
				Code:    404,
			}), nil
		}
		logging.Errorf("Failed to get course: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Convert to API response
	response := s.convertCourseToAPI(*course)
	return openapi.Response(http.StatusOK, response), nil
}

// CoursesIdPut implements PUT /courses/{id}
func (s *DefaultAPIService) CoursesIdPut(ctx context.Context, id string, coursesPostRequest openapi.CoursesPostRequest) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse course ID
	courseID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid course ID",
			Code:    400,
		}), err
	}

	// Get course to check if it was created by PhishSheriff
	course, err := s.courseService.GetCourse(ctx, courseID)
	if err != nil {
		if err.Error() == "course not found" {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "Course not found",
				Code:    404,
			}), nil
		}
		logging.Errorf("Failed to get course: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Check if course was created by PhishSheriff user
	if course.CreatedBy != uuid.Nil {
		userRepo := db.NewUserRepository(s.DB)
		creator, err := userRepo.GetByID(course.CreatedBy)
		if err == nil && creator != nil && creator.TenantID != nil {
			phishSheriffTenantID, _ := uuid.Parse(utils.SuperAdminTenantId)
			if *creator.TenantID == phishSheriffTenantID && tenantID != utils.SuperAdminTenantId {
				return openapi.Response(http.StatusForbidden, openapi.ModelError{
					Message: "Cannot edit courses created by PhishSheriff",
					Code:    403,
				}), nil
			}
		}
	}

	// Convert to service model
	courseData := services.CourseCreateRequest{
		Name:        coursesPostRequest.Name,
		Description: coursesPostRequest.Description,
		Category:    coursesPostRequest.Category,
		Episodes:    make([]services.EpisodeCreateRequest, len(coursesPostRequest.Episodes)),
	}

	for i, episode := range coursesPostRequest.Episodes {
		// Convert video URLs
		videoUrls := make([]services.VideoUrlRequest, len(episode.Video))
		for j, videoUrl := range episode.Video {
			videoUrls[j] = services.VideoUrlRequest{
				Language: videoUrl.Language,
				URL:      videoUrl.Url,
			}
		}

		// Convert subtitle URLs
		subtitleUrls := make([]services.SubtitleUrlRequest, len(episode.Subtitle))
		for j, subtitleUrl := range episode.Subtitle {
			subtitleUrls[j] = services.SubtitleUrlRequest{
				Language: subtitleUrl.Language,
				URL:      subtitleUrl.Url,
			}
		}

		courseData.Episodes[i] = services.EpisodeCreateRequest{
			Title:       episode.Title,
			Description: episode.Description,
			Order:       int(episode.Order),
			Video:       videoUrls,
			Subtitle:    subtitleUrls,
		}
	}

	// Update course
	course, err = s.courseService.UpdateCourse(ctx, courseID, courseData)
	if err != nil {
		if err.Error() == "course not found" {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "Course not found",
				Code:    404,
			}), nil
		}
		logging.Errorf("Failed to update course: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Convert to API response
	response := s.convertCourseToAPI(*course)
	return openapi.Response(http.StatusOK, response), nil
}

// CoursesIdDelete implements DELETE /courses/{id}
func (s *DefaultAPIService) CoursesIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse course ID
	courseID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid course ID",
			Code:    400,
		}), err
	}

	// Get course to check if it was created by PhishSheriff
	course, err := s.courseService.GetCourse(ctx, courseID)
	if err != nil {
		if err.Error() == "course not found" {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "Course not found",
				Code:    404,
			}), nil
		}
		logging.Errorf("Failed to get course: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Check if course was created by PhishSheriff user
	if course.CreatedBy != uuid.Nil {
		userRepo := db.NewUserRepository(s.DB)
		creator, err := userRepo.GetByID(course.CreatedBy)
		if err == nil && creator != nil && creator.TenantID != nil {
			tenantRepo := db.NewTenantRepository(s.DB)
			phishSheriffTenant, err := tenantRepo.GetSuperAdminTenant()
			if err == nil && phishSheriffTenant != nil && *creator.TenantID == phishSheriffTenant.ID && tenantID != phishSheriffTenant.ID.String() {
				return openapi.Response(http.StatusForbidden, openapi.ModelError{
					Message: "Cannot delete courses created by PhishSheriff",
					Code:    403,
				}), nil
			}
		}
	}

	// Delete course
	err = s.courseService.DeleteCourse(ctx, courseID)
	if err != nil {
		if err.Error() == "course not found" {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "Course not found",
				Code:    404,
			}), nil
		}
		logging.Errorf("Failed to delete course: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	return openapi.Response(http.StatusNoContent, nil), nil
}

// CategoriesGet implements GET /categories
func (s *DefaultAPIService) CategoriesGet(ctx context.Context, categoryType string) (openapi.ImplResponse, error) {
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	tenantID, err := uuid.Parse(tenantIDStr)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), nil
	}

	// Parse and validate category_type parameter
	var catType *models.CategoryType
	if categoryType != "" {
		ct := models.CategoryType(categoryType)
		// Validate category type
		validTypes := map[models.CategoryType]bool{
			models.CategoryTypeEmailTemplate: true,
			models.CategoryTypeLandingPage:   true,
			models.CategoryTypeCourse:        true,
		}
		if !validTypes[ct] {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: fmt.Sprintf("Invalid category_type: %s. Valid values are: email_template, landing_page, course", categoryType),
				Code:    400,
			}), nil
		}
		catType = &ct
	}

	// Get categories
	categories, err := s.courseService.GetCategories(ctx, tenantID, catType)
	if err != nil {
		logging.Errorf("Failed to get categories: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Convert to API response format
	response := make([]openapi.CategoriesGet200ResponseInner, len(categories))
	for i, category := range categories {
		response[i] = s.convertCategoryToAPI(category)
	}

	return openapi.Response(http.StatusOK, response), nil
}

// CategoriesPost implements POST /categories
// TODO: After OpenAPI code regeneration, CategoryType will be a field in CategoriesGet200ResponseInner
func (s *DefaultAPIService) CategoriesPost(ctx context.Context, categoriesGet200ResponseInner openapi.CategoriesGet200ResponseInner) (openapi.ImplResponse, error) {
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Extract category_type from JSON (will be a field after OpenAPI regeneration)
	var categoryTypeStr string
	if req := ctx.Value("httpRequest"); req != nil {
		if httpReq, ok := req.(*http.Request); ok {
			var body map[string]interface{}
			if err := json.NewDecoder(httpReq.Body).Decode(&body); err == nil {
				if ct, ok := body["category_type"].(string); ok && ct != "" {
					categoryTypeStr = ct
				}
			}
		}
	}

	if categoryTypeStr == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "category_type is required",
			Code:    400,
		}), nil
	}

	// Validate category_type value
	validTypes := map[string]bool{
		"email_template": true,
		"landing_page":   true,
		"course":         true,
	}
	if !validTypes[categoryTypeStr] {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: fmt.Sprintf("Invalid category_type: %s. Valid values are: email_template, landing_page, course", categoryTypeStr),
			Code:    400,
		}), nil
	}

	// Convert to service model
	categoryData := services.CategoryCreateRequest{
		TenantID:     tenantIDStr,
		CategoryType: models.CategoryType(categoryTypeStr),
		Name:         categoriesGet200ResponseInner.Name,
		Description:  categoriesGet200ResponseInner.Description,
	}

	// Create category
	category, err := s.courseService.CreateCategory(ctx, categoryData)
	if err != nil {
		logging.Errorf("Failed to create category: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Convert to API response
	response := s.convertCategoryToAPI(*category)
	return openapi.Response(http.StatusCreated, response), nil
}

// CategoriesIdGet implements GET /categories/{id}
func (s *DefaultAPIService) CategoriesIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse category ID
	categoryID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid category ID",
			Code:    400,
		}), err
	}

	// Get category
	category, err := s.courseService.GetCategory(ctx, categoryID)
	if err != nil {
		if err.Error() == "category not found" {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "Category not found",
				Code:    404,
			}), nil
		}
		logging.Errorf("Failed to get category: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Convert to API response
	response := s.convertCategoryToAPI(*category)
	return openapi.Response(http.StatusOK, response), nil
}

// CategoriesIdPut implements PUT /categories/{id}
// TODO: After OpenAPI code regeneration, CategoryType will be a field in CategoriesGet200ResponseInner
func (s *DefaultAPIService) CategoriesIdPut(ctx context.Context, id string, categoriesGet200ResponseInner openapi.CategoriesGet200ResponseInner) (openapi.ImplResponse, error) {
	_, tenantIDStr, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse category ID
	categoryID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid category ID",
			Code:    400,
		}), err
	}

	// Extract category_type from JSON if provided (will be a field after OpenAPI regeneration)
	var categoryType models.CategoryType
	if req := ctx.Value("httpRequest"); req != nil {
		if httpReq, ok := req.(*http.Request); ok {
			var body map[string]interface{}
			if err := json.NewDecoder(httpReq.Body).Decode(&body); err == nil {
				if ct, ok := body["category_type"].(string); ok && ct != "" {
					validTypes := map[string]bool{
						"email_template": true,
						"landing_page":   true,
						"course":         true,
					}
					if !validTypes[ct] {
						return openapi.Response(http.StatusBadRequest, openapi.ModelError{
							Message: fmt.Sprintf("Invalid category_type: %s. Valid values are: email_template, landing_page, course", ct),
							Code:    400,
						}), nil
					}
					categoryType = models.CategoryType(ct)
				}
			}
		}
	}

	// Convert to service model
	categoryData := services.CategoryCreateRequest{
		TenantID:     tenantIDStr,
		CategoryType: categoryType,
		Name:         categoriesGet200ResponseInner.Name,
		Description:  categoriesGet200ResponseInner.Description,
	}

	// Update category
	category, err := s.courseService.UpdateCategory(ctx, categoryID, categoryData)
	if err != nil {
		if err.Error() == "category not found" {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "Category not found",
				Code:    404,
			}), nil
		}
		logging.Errorf("Failed to update category: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Convert to API response
	response := s.convertCategoryToAPI(*category)
	return openapi.Response(http.StatusOK, response), nil
}

// CategoriesIdDelete implements DELETE /categories/{id}
func (s *DefaultAPIService) CategoriesIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse category ID
	categoryID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid category ID",
			Code:    400,
		}), err
	}

	// Delete category
	err = s.courseService.DeleteCategory(ctx, categoryID)
	if err != nil {
		if err.Error() == "category not found" {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "Category not found",
				Code:    404,
			}), nil
		} else if err.Error() == "cannot delete category: it is used by existing courses" {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Cannot delete category: it is used by existing courses",
				Code:    400,
			}), nil
		}
		logging.Errorf("Failed to delete category: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	return openapi.Response(http.StatusNoContent, nil), nil
}

// QueryCoursesPost implements POST /query/courses
func (s *DefaultAPIService) QueryCoursesPost(ctx context.Context, queryCoursesPostRequest openapi.QueryCoursesPostRequest) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse categories if provided
	var categories []*string
	if len(queryCoursesPostRequest.CategoryIds) > 0 {
		categories = make([]*string, 0, len(queryCoursesPostRequest.CategoryIds))
		for _, categoryStr := range queryCoursesPostRequest.CategoryIds {
			categories = append(categories, &categoryStr)
		}
	}

	// Get courses filtered by categories
	courses, total, err := s.courseService.QueryCoursesByCategories(ctx, categories)
	if err != nil {
		logging.Errorf("Failed to query courses: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Convert to API response format
	response := openapi.QueryCoursesPost200Response{
		Content: make([]openapi.CoursesGet200ResponseCoursesInner, len(courses)),
		Total:   int32(total),
		Limit:   int32(len(courses)),
		Offset:  0,
	}

	for i, course := range courses {
		response.Content[i] = s.convertCourseToAPI(course)
	}

	return openapi.Response(http.StatusOK, response), nil
}

// CoursesQueryPost implements POST /courses/query
// Note: This handler requires OpenAPI code regeneration to generate CoursesQueryPostRequest and CoursesQueryPost200Response types
func (s *DefaultAPIService) CoursesQueryPost(ctx context.Context, coursesQueryPostRequest openapi.CoursesQueryPostRequest) (openapi.ImplResponse, error) {
	_, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse course IDs
	if len(coursesQueryPostRequest.CourseIds) == 0 {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "course_ids array is required and cannot be empty",
			Code:    400,
		}), nil
	}

	courseIDs := make([]uuid.UUID, 0, len(coursesQueryPostRequest.CourseIds))
	for _, idStr := range coursesQueryPostRequest.CourseIds {
		courseID, err := uuid.Parse(idStr)
		if err != nil {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: fmt.Sprintf("Invalid course ID: %s", idStr),
				Code:    400,
			}), nil
		}
		courseIDs = append(courseIDs, courseID)
	}

	// Get courses by IDs
	courses, err := s.courseService.GetCoursesByIDs(ctx, courseIDs)
	if err != nil {
		logging.Errorf("Failed to query courses by IDs: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Convert to API response format
	response := openapi.CoursesQueryPost200Response{
		Courses: make([]openapi.CoursesGet200ResponseCoursesInner, len(courses)),
		Total:   int32(len(courses)),
	}

	for i, course := range courses {
		response.Courses[i] = s.convertCourseToAPI(course)
	}

	return openapi.Response(http.StatusOK, response), nil
}

// Helper functions

func (s *DefaultAPIService) convertCourseToAPI(course models.Course) openapi.CoursesGet200ResponseCoursesInner {
	episodes := make([]openapi.CoursesGet200ResponseCoursesInnerEpisodesInner, len(course.Episodes))
	for i, episode := range course.Episodes {
		// Convert video URLs from VideoUrlList
		videoUrls := make([]openapi.CoursesGet200ResponseCoursesInnerEpisodesInnerVideoInner, len(episode.Video))
		for j, v := range episode.Video {
			videoUrls[j] = openapi.CoursesGet200ResponseCoursesInnerEpisodesInnerVideoInner{
				Language: v.Language,
				Url:      v.URL,
			}
		}

		// Convert subtitle URLs from SubtitleUrlList
		subtitleUrls := make([]openapi.CoursesGet200ResponseCoursesInnerEpisodesInnerSubtitleInner, len(episode.Subtitle))
		for j, srt := range episode.Subtitle {
			subtitleUrls[j] = openapi.CoursesGet200ResponseCoursesInnerEpisodesInnerSubtitleInner{
				Language: srt.Language,
				Url:      srt.URL,
			}
		}

		episodes[i] = openapi.CoursesGet200ResponseCoursesInnerEpisodesInner{
			Id:          episode.ID.String(),
			CourseId:    episode.CourseID.String(),
			Title:       episode.Title,
			Description: episode.Description,
			Order:       int32(episode.Order),
			Video:       videoUrls,
			Subtitle:    subtitleUrls,
			Thumbnail:   episode.Thumbnail,
			CreatedAt:   episode.CreatedAt,
			UpdatedAt:   episode.UpdatedAt,
		}
	}

	categoryName := ""
	if course.Category.ID != uuid.Nil {
		categoryName = course.Category.Name
	}

	return openapi.CoursesGet200ResponseCoursesInner{
		Id:          course.ID.String(),
		Name:        course.Name,
		Description: course.Description,
		Category:    categoryName,
		CreatedAt:   course.CreatedAt,
		UpdatedAt:   course.UpdatedAt,
		Thumbnail:   course.Thumbnail,
		Episodes:    episodes,
	}
}

func (s *DefaultAPIService) convertCategoryToAPI(category models.Category) openapi.CategoriesGet200ResponseInner {
	desc := ""
	if category.Description != nil {
		desc = *category.Description
	}
	// TODO: After OpenAPI code regeneration, CategoryType will be a field in CategoriesGet200ResponseInner
	// For now, we'll include it in the response via JSON marshaling
	resp := openapi.CategoriesGet200ResponseInner{
		Id:          category.ID.String(),
		Name:        category.Name,
		Description: desc,
		CreatedAt:   category.CreatedAt,
		UpdatedAt:   category.UpdatedAt,
	}
	// CategoryType will be added to the response after OpenAPI regeneration
	return resp
}
