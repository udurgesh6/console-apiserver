package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/middleware"
	openapi "phishsheriff/common/openapi/generated-server/go"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// SubmissionFormsGet - List submission forms
func (s *DefaultAPIService) SubmissionFormsGet(ctx context.Context, limit int32, offset int32) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Set defaults if not provided
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}

	// Get submission forms with pagination
	submissionForms, err := db.GetSubmissionFormDao().GetDataMany(s.DB, &tenantID, nil)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Apply pagination manually (since GetDataMany doesn't support pagination yet)
	total := int32(len(submissionForms))
	start := int(offset)
	end := start + int(limit)
	if start > len(submissionForms) {
		start = len(submissionForms)
	}
	if end > len(submissionForms) {
		end = len(submissionForms)
	}

	var paginatedForms []*openapi.SubmissionFormsGet200ResponseSubmissionFormsInner
	if start < len(submissionForms) {
		paginatedForms = submissionForms[start:end]
	}

	// Build typed paginated response - flatten pointer slice to value slice
	items := make([]openapi.SubmissionFormsGet200ResponseSubmissionFormsInner, 0, len(paginatedForms))
	for _, sf := range paginatedForms {
		if sf != nil {
			items = append(items, *sf)
		}
	}

	resp := openapi.SubmissionFormsGet200Response{
		SubmissionForms: items,
		Total:           total,
		Limit:           limit,
		Offset:          offset,
	}

	return openapi.Response(http.StatusOK, resp), nil
}

// SubmissionFormsPost - Create submission form
func (s *DefaultAPIService) SubmissionFormsPost(ctx context.Context, submissionForm openapi.SubmissionFormsGet200ResponseSubmissionFormsInner) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Validate required fields
	if submissionForm.Name == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Name is required",
			Code:    400,
		}), nil
	}

	if submissionForm.HtmlPage == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "HTML page content is required",
			Code:    400,
		}), nil
	}

	// Check if name already exists for this tenant
	existingSubmissionForm, err := db.GetSubmissionFormDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"name": submissionForm.Name})
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}
	if existingSubmissionForm != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Submission form with this name already exists",
			Code:    400,
		}), nil
	}

	// Generate ID and timestamps
	now := time.Now().Unix()
	submissionFormData := openapi.SubmissionFormsGet200ResponseSubmissionFormsInner{
		Id:          uuid.New().String(),
		Name:        submissionForm.Name,
		Description: submissionForm.Description,
		HtmlPage:    submissionForm.HtmlPage,
		TenantId:    tenantID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	err = db.GetSubmissionFormDao().Create(s.DB, &tenantID, &submissionFormData)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	return openapi.Response(201, submissionFormData), nil
}

// SubmissionFormsIdGet - Get submission form
func (s *DefaultAPIService) SubmissionFormsIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	submissionForm, err := db.GetSubmissionFormDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"id": id})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "Submission form not found",
				Code:    404,
			}), nil
		}
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	return openapi.Response(200, submissionForm), nil
}

// SubmissionFormsIdPut - Update submission form
func (s *DefaultAPIService) SubmissionFormsIdPut(ctx context.Context, id string, submissionForm openapi.SubmissionFormsGet200ResponseSubmissionFormsInner) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Check if the submission form exists
	existingSubmissionForm, err := db.GetSubmissionFormDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"id": id})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "Submission form not found",
				Code:    404,
			}), nil
		}
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}
	if existingSubmissionForm == nil {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Submission form not found",
			Code:    404,
		}), nil
	}

	// Validate required fields
	if submissionForm.Name == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Name is required",
			Code:    400,
		}), nil
	}

	if submissionForm.HtmlPage == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "HTML page content is required",
			Code:    400,
		}), nil
	}

	// Check if name already exists for this tenant (excluding current submission form)
	if submissionForm.Name != existingSubmissionForm.Name {
		duplicateSubmissionForm, err := db.GetSubmissionFormDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"name": submissionForm.Name})
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
				Message: "Internal server error",
				Code:    500,
			}), err
		}
		if duplicateSubmissionForm != nil {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Submission form with this name already exists",
				Code:    400,
			}), nil
		}
	}

	// Update the submission form data
	submissionFormData := openapi.SubmissionFormsGet200ResponseSubmissionFormsInner{
		Id:          id,
		Name:        submissionForm.Name,
		Description: submissionForm.Description,
		HtmlPage:    submissionForm.HtmlPage,
		TenantId:    tenantID,
		CreatedAt:   existingSubmissionForm.CreatedAt,
		UpdatedAt:   time.Now().Unix(),
	}

	err = db.GetSubmissionFormDao().UpdateData(s.DB, &tenantID, id, &submissionFormData)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	return openapi.Response(200, submissionFormData), nil
}

// SubmissionFormsIdDelete - Delete submission form
func (s *DefaultAPIService) SubmissionFormsIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Check if the submission form exists
	existingSubmissionForm, err := db.GetSubmissionFormDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"id": id})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "Submission form not found",
				Code:    404,
			}), nil
		}
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}
	if existingSubmissionForm == nil {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Submission form not found",
			Code:    404,
		}), nil
	}

	// Delete the submission form
	err = db.GetSubmissionFormDao().Delete(s.DB, &tenantID, id)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	return openapi.Response(204, nil), nil
}

