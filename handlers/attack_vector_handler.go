package handlers

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	"phishsheriff/common/models"
	openapi "phishsheriff/common/openapi/generated-server/go"

	"github.com/google/uuid"
)

// AttackVectorsGet - List attack vectors
func (s *DefaultAPIService) AttackVectorsGet(ctx context.Context, limit int32, offset int32, query string, sortKey string, sortDirection string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	// Set defaults if not provided
	nameQuery := query

	// Validate and set sort key
	validSortKeys := map[string]bool{
		"name":      true,
		"createdAt": true,
		"updatedAt": true,
		"isActive":  true,
	}
	sortKeyValue := "name" // default
	if sortKey != "" {
		if validSortKeys[sortKey] {
			sortKeyValue = sortKey
		} else {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: fmt.Sprintf("Invalid sortKey: %s. Valid values are: name, createdAt, updatedAt, isActive", sortKey),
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

	repo := db.NewAttackVectorRepository(s.DB)
	vectors, total, err := repo.ListByTenantPaginatedWithQueryAndSort(tenantUUID, int(limit), int(offset), nameQuery, sortKeyValue, sortDirValue)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to list attack vectors",
			Code:    http.StatusInternalServerError,
		}), err
	}

	responseVectors := make([]openapi.AttackVectorsGet200ResponseAttackVectorsInner, 0, len(vectors))
	for i := range vectors {
		responseVectors = append(responseVectors, mapAttackVectorToAPI(&vectors[i]))
	}

	// Build typed paginated response
	resp := openapi.AttackVectorsGet200Response{
		AttackVectors: responseVectors,
		Total:         int32(total),
		Limit:         limit,
		Offset:        offset,
	}

	return openapi.Response(http.StatusOK, resp), nil
}

// AttackVectorsPost - Create attack vector
func (s *DefaultAPIService) AttackVectorsPost(ctx context.Context, payload openapi.AttackVectorsPostRequest) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	vector, err := s.buildAttackVectorModelFromPayload(&payload, tenantUUID, true)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    http.StatusBadRequest,
		}), nil
	}

	if err := vector.Validate(); err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    http.StatusBadRequest,
		}), nil
	}

	repo := db.NewAttackVectorRepository(s.DB)
	if err := repo.Create(vector); err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to create attack vector",
			Code:    http.StatusInternalServerError,
		}), err
	}

	return openapi.Response(http.StatusCreated, mapAttackVectorToAPI(vector)), nil
}

// AttackVectorsIdGet - Get attack vector
func (s *DefaultAPIService) AttackVectorsIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}
	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), err
	}
	vectorID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid attack vector ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	repo := db.NewAttackVectorRepository(s.DB)
	vector, err := repo.GetByID(tenantUUID, vectorID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to load attack vector",
			Code:    http.StatusInternalServerError,
		}), err
	}
	if vector == nil {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Attack vector not found",
			Code:    http.StatusNotFound,
		}), nil
	}

	return openapi.Response(http.StatusOK, mapAttackVectorToAPI(vector)), nil
}

// AttackVectorsIdPut - Update attack vector
func (s *DefaultAPIService) AttackVectorsIdPut(ctx context.Context, id string, payload openapi.AttackVectorsPostRequest) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}

	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), err
	}
	vectorID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid attack vector ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	repo := db.NewAttackVectorRepository(s.DB)
	existing, err := repo.GetByID(tenantUUID, vectorID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to load attack vector",
			Code:    http.StatusInternalServerError,
		}), err
	}
	if existing == nil {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Attack vector not found",
			Code:    http.StatusNotFound,
		}), nil
	}

	// Prevent editing PhishSheriff tenant's attack vectors
	tenantRepo := db.NewTenantRepository(s.DB)
	phishSheriffTenant, err := tenantRepo.GetSuperAdminTenant()
	if err == nil && phishSheriffTenant != nil && existing.TenantID == phishSheriffTenant.ID && tenantUUID != phishSheriffTenant.ID {
		return openapi.Response(http.StatusForbidden, openapi.ModelError{
			Message: "Cannot edit attack vectors created by PhishSheriff",
			Code:    http.StatusForbidden,
		}), nil
	}

	vector, err := s.buildAttackVectorModelFromPayload(&payload, tenantUUID, false)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    http.StatusBadRequest,
		}), nil
	}
	vector.ID = existing.ID
	vector.CreatedAt = existing.CreatedAt
	if vector.UpdatedAt.IsZero() {
		vector.UpdatedAt = time.Now().UTC()
	}

	if err := vector.Validate(); err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    http.StatusBadRequest,
		}), nil
	}

	if err := repo.Update(vector); err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to update attack vector",
			Code:    http.StatusInternalServerError,
		}), err
	}

	return openapi.Response(http.StatusOK, mapAttackVectorToAPI(vector)), nil
}

// AttackVectorsIdDelete - Delete attack vector
func (s *DefaultAPIService) AttackVectorsIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    http.StatusUnauthorized,
		}), err
	}
	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    http.StatusBadRequest,
		}), err
	}
	vectorID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid attack vector ID",
			Code:    http.StatusBadRequest,
		}), err
	}

	repo := db.NewAttackVectorRepository(s.DB)
	vector, err := repo.GetByID(tenantUUID, vectorID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to load attack vector",
			Code:    http.StatusInternalServerError,
		}), err
	}
	if vector == nil {
		return openapi.Response(http.StatusNotFound, openapi.ModelError{
			Message: "Attack vector not found",
			Code:    http.StatusNotFound,
		}), nil
	}

	// Prevent deleting PhishSheriff tenant's attack vectors
	tenantRepo := db.NewTenantRepository(s.DB)
	phishSheriffTenant, err := tenantRepo.GetSuperAdminTenant()
	if err == nil && phishSheriffTenant != nil && vector.TenantID == phishSheriffTenant.ID && tenantUUID != phishSheriffTenant.ID {
		return openapi.Response(http.StatusForbidden, openapi.ModelError{
			Message: "Cannot delete attack vectors created by PhishSheriff",
			Code:    http.StatusForbidden,
		}), nil
	}

	// Remove memberships referencing this vector to keep scheduler clean.
	membershipRepo := db.NewSimulationProfileAttackVectorMembershipRepository(s.DB)
	if err := membershipRepo.DeleteByAttackVector(tenantUUID, vectorID); err != nil {
		logging.Warnf("Failed cleaning memberships for attack vector %s: %v", vectorID, err)
	}

	if err := repo.Delete(tenantUUID, vectorID); err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to delete attack vector",
			Code:    http.StatusInternalServerError,
		}), err
	}

	return openapi.Response(http.StatusNoContent, nil), nil
}

func (s *DefaultAPIService) buildAttackVectorModelFromPayload(payload *openapi.AttackVectorsPostRequest, tenant uuid.UUID, isCreate bool) (*models.AttackVector, error) {
	vector := &models.AttackVector{
		TenantID: tenant,
		Name:     payload.Name,
		IsActive: payload.IsActive,
	}

	if payload.Description != "" {
		desc := payload.Description
		vector.Description = &desc
	}
	if payload.AttackType != "" {
		attackType := payload.AttackType
		vector.AttackType = &attackType
	}
	if payload.AttackVectorType != "" {
		attackVectorType := payload.AttackVectorType
		vector.AttackVectorType = models.AttackVectorType(attackVectorType)
	}
	if payload.CategoryId != "" {
		categoryID, err := uuid.Parse(payload.CategoryId)
		if err != nil {
			return nil, err
		}
		vector.CategoryID = &categoryID
	}
	if payload.SubcategoryId != "" {
		subcategoryID, err := uuid.Parse(payload.SubcategoryId)
		if err != nil {
			return nil, err
		}
		vector.SubcategoryID = &subcategoryID
	}

	// Handle email template: create if object provided, otherwise use ID
	if payload.EmailTemplate.Name != "" {
		// Create email template from object
		// Note: The DAO's Create method generates the ID in apiToModel (before db.Create),
		// then applyEmailTemplateModelToAPI copies model.ID to data.Id after db.Create,
		// ensuring data.Id matches the actual saved ID.
		tenantIDStr := tenant.String()
		templateData := db.EmailTemplateData{
			Name:              payload.EmailTemplate.Name,
			Description:       payload.EmailTemplate.Description,
			HtmlBody:          payload.EmailTemplate.HtmlBody,
			SenderDisplayName: payload.EmailTemplate.SenderDisplayName,
			SenderEmail:       payload.EmailTemplate.SenderEmail,
			Subject:           payload.EmailTemplate.Subject,
			Severity:          payload.EmailTemplate.Severity,
			Topical:           payload.EmailTemplate.Topical,
		}
		if err := db.GetEmailTemplateDao().Create(s.DB, &tenantIDStr, &templateData); err != nil {
			return nil, fmt.Errorf("failed to create email template: %w", err)
		}
		// After Create, applyEmailTemplateModelToAPI ensures templateData.Id matches the saved model.ID
		if templateData.Id == "" {
			return nil, fmt.Errorf("email template ID was not set after creation")
		}
		templateID, err := uuid.Parse(templateData.Id)
		if err != nil {
			return nil, fmt.Errorf("invalid email template ID after creation: %w", err)
		}
		vector.EmailTemplateID = &templateID
	} else if payload.EmailTemplateId != "" {
		// Verify if EmailTemplateId exists for the tenant before assignment
		templateID, err := uuid.Parse(payload.EmailTemplateId)
		if err != nil {
			return nil, fmt.Errorf("invalid email template ID: %w", err)
		}
		tenantIDStr := tenant.String()
		_, err = db.GetEmailTemplateDao().GetDataOne(s.DB, &tenantIDStr, map[string]interface{}{"id": templateID})
		if err != nil {
			return nil, fmt.Errorf("email template with ID %s does not exist or access denied: %w", payload.EmailTemplateId, err)
		}
		vector.EmailTemplateID = &templateID
	}

	// Handle landing page: create if object provided, otherwise use ID
	if payload.LandingPage.Name != "" {
		// Create landing page from object
		// Note: The DAO's Create method generates the ID in apiToModel (before db.Create),
		// then applyModelToAPI copies model.ID to data.Id after db.Create,
		// ensuring data.Id matches the actual saved ID.
		tenantIDStr := tenant.String()
		landingPageData := openapi.LandingPagesGet200ResponseLandingPagesInner{
			Name:        payload.LandingPage.Name,
			Description: payload.LandingPage.Description,
			HtmlPage:    payload.LandingPage.HtmlPage,
			Url:         payload.LandingPage.Url,
		}
		if err := db.GetLandingPageDao().Create(s.DB, &tenantIDStr, &landingPageData); err != nil {
			return nil, fmt.Errorf("failed to create landing page: %w", err)
		}
		// After Create, applyModelToAPI ensures landingPageData.Id matches the saved model.ID
		if landingPageData.Id == "" {
			return nil, fmt.Errorf("landing page ID was not set after creation")
		}
		landingPageID, err := uuid.Parse(landingPageData.Id)
		if err != nil {
			return nil, fmt.Errorf("invalid landing page ID after creation: %w", err)
		}
		vector.LandingPageID = &landingPageID
	} else if payload.LandingPageId != "" {
		landingPageID, err := uuid.Parse(payload.LandingPageId)
		if err != nil {
			return nil, fmt.Errorf("invalid landing page ID: %w", err)
		}
		vector.LandingPageID = &landingPageID
		tenantIDStr := tenant.String()
		_, err = db.GetLandingPageDao().GetDataOne(s.DB, &tenantIDStr, map[string]interface{}{"id": landingPageID})
		if err != nil {
			return nil, fmt.Errorf("landing page with ID %s does not exist or access denied: %w", payload.LandingPageId, err)
		}
	}

	// Handle submission form: create if object provided, otherwise use ID
	if payload.SubmissionForm.Name != "" {
		// Create submission form from object
		// Note: The DAO's Create method generates the ID in apiToModel (before db.Create),
		// then applySubmissionFormModelToAPI copies model.ID to data.Id after db.Create,
		// ensuring data.Id matches the actual saved ID.
		tenantIDStr := tenant.String()
		submissionFormData := openapi.SubmissionFormsGet200ResponseSubmissionFormsInner{
			Name:        payload.SubmissionForm.Name,
			Description: payload.SubmissionForm.Description,
			HtmlPage:    payload.SubmissionForm.HtmlPage,
		}
		if err := db.GetSubmissionFormDao().Create(s.DB, &tenantIDStr, &submissionFormData); err != nil {
			return nil, fmt.Errorf("failed to create submission form: %w", err)
		}
		// After Create, applySubmissionFormModelToAPI ensures submissionFormData.Id matches the saved model.ID
		if submissionFormData.Id == "" {
			return nil, fmt.Errorf("submission form ID was not set after creation")
		}
		submissionFormID, err := uuid.Parse(submissionFormData.Id)
		if err != nil {
			return nil, fmt.Errorf("invalid submission form ID after creation: %w", err)
		}
		vector.SubmissionFormID = &submissionFormID
	} else if payload.SubmissionFormId != "" {
		submissionFormID, err := uuid.Parse(payload.SubmissionFormId)
		if err != nil {
			return nil, err
		}
		tenantIDStr := tenant.String()
		_, err = db.GetSubmissionFormDao().GetDataOne(s.DB, &tenantIDStr, map[string]interface{}{"id": submissionFormID})
		if err != nil {
			return nil, fmt.Errorf("submission form with ID %s does not exist or access denied: %w", payload.SubmissionFormId, err)
		}
		vector.SubmissionFormID = &submissionFormID
	}

	// Handle course IDs
	if len(payload.CourseIds) > 0 {
		// Use the first course ID from the array
		courseID, err := uuid.Parse(payload.CourseIds[0])
		if err != nil {
			return nil, err
		}
		vector.CourseID = &courseID
	}

	if payload.StartDate != 0 {
		start := time.Unix(payload.StartDate, 0).UTC()
		vector.StartDate = &start
	}
	if payload.EndDate != 0 {
		end := time.Unix(payload.EndDate, 0).UTC()
		vector.EndDate = &end
	}

	if !isCreate {
		if payload.Id != "" {
			id, err := uuid.Parse(payload.Id)
			if err != nil {
				return nil, err
			}
			vector.ID = id
		}
		if payload.CreatedAt != 0 {
			vector.CreatedAt = time.Unix(payload.CreatedAt, 0).UTC()
		}
	}
	if payload.UpdatedAt != 0 {
		vector.UpdatedAt = time.Unix(payload.UpdatedAt, 0).UTC()
	}

	return vector, nil
}

func mapAttackVectorToAPI(vector *models.AttackVector) openapi.AttackVectorsGet200ResponseAttackVectorsInner {
	resp := openapi.AttackVectorsGet200ResponseAttackVectorsInner{
		Id:        vector.ID.String(),
		TenantId:  vector.TenantID.String(),
		Name:      vector.Name,
		IsActive:  vector.IsActive,
		CreatedAt: vector.CreatedAt.Unix(),
		UpdatedAt: vector.UpdatedAt.Unix(),
	}

	if vector.AttackVectorType != "" {
		resp.AttackVectorType = string(vector.AttackVectorType)
	}
	if vector.Description != nil {
		resp.Description = *vector.Description
	}
	if vector.AttackType != nil {
		resp.AttackType = *vector.AttackType
	}
	if vector.CategoryID != nil {
		resp.CategoryId = vector.CategoryID.String()
	}
	if vector.SubcategoryID != nil {
		resp.SubcategoryId = vector.SubcategoryID.String()
	}
	if vector.EmailTemplateID != nil {
		resp.EmailTemplate = mapEmailTemplateToAPI(vector.EmailTemplate, *vector.EmailTemplateID)
	}
	if vector.LandingPageID != nil {
		resp.LandingPage = mapLandingPageToAPI(vector.LandingPage, *vector.LandingPageID)
	}
	if vector.SubmissionFormID != nil {
		resp.SubmissionForm = mapSubmissionFormToAPI(vector.SubmissionForm, *vector.SubmissionFormID)
	}
	if vector.CourseID != nil {
		// Convert single course ID to array format
		resp.CourseIds = []string{vector.CourseID.String()}
	}
	if vector.StartDate != nil {
		resp.StartDate = vector.StartDate.Unix()
	}
	if vector.EndDate != nil {
		resp.EndDate = vector.EndDate.Unix()
	}

	return resp
}

func mapEmailTemplateToAPI(template *models.EmailTemplate, templateID uuid.UUID) openapi.AttackVectorsGet200ResponseAttackVectorsInnerEmailTemplate {
	resp := openapi.AttackVectorsGet200ResponseAttackVectorsInnerEmailTemplate{
		Id: templateID.String(),
	}

	if template != nil {
		resp.Name = template.Name
		if template.Description != nil {
			resp.Description = *template.Description
		}
		resp.TenantId = template.TenantID.String()
		resp.HtmlBody = template.BodyHTML
		resp.CreatedAt = template.CreatedAt.Unix()
		resp.UpdatedAt = template.UpdatedAt.Unix()
		resp.SenderDisplayName = template.SenderDisplayName
		resp.SenderEmail = template.SenderEmail
		resp.Subject = template.Subject
		if template.Severity != nil {
			resp.Severity = *template.Severity
		}
		if template.Topical != nil {
			resp.Topical = *template.Topical
		}
	}

	return resp
}

func mapLandingPageToAPI(landingPage *models.LandingPage, landingPageID uuid.UUID) openapi.AttackVectorsGet200ResponseAttackVectorsInnerLandingPage {
	resp := openapi.AttackVectorsGet200ResponseAttackVectorsInnerLandingPage{
		Id: landingPageID.String(),
	}

	if landingPage != nil {
		resp.Name = landingPage.Name
		if landingPage.Description != nil {
			resp.Description = *landingPage.Description
		}
		resp.TenantId = landingPage.TenantID.String()
		resp.HtmlPage = landingPage.HTMLContent
		resp.CreatedAt = landingPage.CreatedAt.Unix()
		resp.UpdatedAt = landingPage.UpdatedAt.Unix()
		resp.Url = landingPage.HostName + landingPage.Path
	}

	return resp
}

func mapSubmissionFormToAPI(submissionForm *models.SubmissionForm, submissionFormID uuid.UUID) openapi.AttackVectorsGet200ResponseAttackVectorsInnerSubmissionForm {
	resp := openapi.AttackVectorsGet200ResponseAttackVectorsInnerSubmissionForm{
		Id: submissionFormID.String(),
	}

	if submissionForm != nil {
		resp.TenantId = submissionForm.TenantID.String()
		resp.Name = submissionForm.Name
		if submissionForm.Description != nil {
			resp.Description = *submissionForm.Description
		}
		resp.HtmlPage = submissionForm.HTMLContent
		resp.CreatedAt = submissionForm.CreatedAt.Unix()
		resp.UpdatedAt = submissionForm.UpdatedAt.Unix()
	}

	return resp
}
