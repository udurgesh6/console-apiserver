package handlers

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	openapi "phishsheriff/common/openapi/generated-server/go"
	"phishsheriff/common/utils"
	"phishsheriff/common/validation"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// EmailTemplatesGet - List email templates
func (s *DefaultAPIService) EmailTemplatesGet(ctx context.Context) (openapi.ImplResponse, error) {
	logging.Debugf("EmailTemplatesGet: Starting email templates retrieval")
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		logging.Debugf("EmailTemplatesGet: Authentication failed: %v", err)
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}
	logging.Debugf("EmailTemplatesGet: Authentication successful, tenantID: %s", tenantID)

	//get tenant
	logging.Debugf("EmailTemplatesGet: Retrieving tenant data for tenantID: %s", tenantID)
	tenant, err := db.GetTenantByIDHelper(s.DB, tenantID)
	if err != nil {
		logging.Debugf("EmailTemplatesGet: Failed to retrieve tenant: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if tenant == nil {
		return openapi.Response(http.StatusNotFound, nil), nil
	}
	logging.Debugf("EmailTemplatesGet: Tenant retrieved successfully, IsTemplateUpdateAvailable: %t", tenant.IsTemplateUpdateAvailable)

	logging.Debugf("EmailTemplatesGet: Retrieving email templates for tenantID: %s", tenantID)
	emailTemplates, err := db.GetEmailTemplateDao().GetDataMany(s.DB, &tenantID, nil)
	if err != nil {
		logging.Debugf("EmailTemplatesGet: Failed to retrieve email templates: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	logging.Debugf("EmailTemplatesGet: Retrieved %d email templates", len(emailTemplates))

	logging.Debugf("EmailTemplatesGet: Converting %d templates to response format", len(emailTemplates))
	emailTemplatesResponse := make([]openapi.EmailTemplatesGet200ResponseTemplatesInner, 0, len(emailTemplates))
	for _, emailTemplate := range emailTemplates {
		emailTemplatesResponse = append(emailTemplatesResponse, *emailTemplate)
	}

	logging.Debugf("EmailTemplatesGet: Successfully prepared response with %d templates", len(emailTemplatesResponse))
	return openapi.Response(200, openapi.EmailTemplatesGet200Response{
		Templates:                 emailTemplatesResponse,
		IsTemplateUpdateAvailable: tenant.IsTemplateUpdateAvailable,
	}), nil
}

// EmailTemplatesPost - Create email template
func (s *DefaultAPIService) EmailTemplatesPost(ctx context.Context, emailTemplate db.EmailTemplateData) (openapi.ImplResponse, error) {
	logging.Debugf("EmailTemplatesPost: Starting email template creation")
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		logging.Debugf("EmailTemplatesPost: Authentication failed: %v", err)
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}
	logging.Debugf("EmailTemplatesPost: Authentication successful, tenantID: %s", tenantID)

	// Validate required fields
	logging.Debugf("EmailTemplatesPost: Validating required fields for template: %s", emailTemplate.Name)
	if emailTemplate.Name == "" {
		logging.Debugf("EmailTemplatesPost: Validation failed - Name is required")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Name is required",
			Code:    400,
		}), nil
	}

	if emailTemplate.HtmlBody == "" {
		logging.Debugf("EmailTemplatesPost: Validation failed - HTML body is required")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "HTML body is required",
			Code:    400,
		}), nil
	}

	// Check if name already exists for this tenant
	logging.Debugf("EmailTemplatesPost: Checking for existing template with name: %s", emailTemplate.Name)
	existingTemplate, err := db.GetEmailTemplateDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"name": emailTemplate.Name})
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		logging.Debugf("EmailTemplatesPost: Error checking for existing template: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if existingTemplate != nil {
		logging.Debugf("EmailTemplatesPost: Template with name '%s' already exists", emailTemplate.Name)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Email template with this name already exists",
			Code:    400,
		}), nil
	}
	logging.Debugf("EmailTemplatesPost: No existing template found with name: %s", emailTemplate.Name)

	// Convert to our internal data structure
	logging.Debugf("EmailTemplatesPost: Creating template data structure for: %s", emailTemplate.Name)
	templateData := db.EmailTemplateData{
		Name:              emailTemplate.Name,
		Description:       emailTemplate.Description,
		HtmlBody:          emailTemplate.HtmlBody,
		SenderDisplayName: emailTemplate.SenderDisplayName,
		SenderEmail:       emailTemplate.SenderEmail,
		Subject:           emailTemplate.Subject,
		Severity:          emailTemplate.Severity,
		Topical:           emailTemplate.Topical,
	}

	logging.Debugf("EmailTemplatesPost: Creating template in database for tenant: %s", tenantID)
	err = db.GetEmailTemplateDao().Create(s.DB, &tenantID, &templateData)
	if err != nil {
		logging.Debugf("EmailTemplatesPost: Failed to create template: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	logging.Debugf("EmailTemplatesPost: Successfully created template with ID: %s", templateData.Id)
	return openapi.Response(201, templateData), nil
}

// EmailTemplatesIdGet - Get email template
func (s *DefaultAPIService) EmailTemplatesIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	logging.Debugf("EmailTemplatesIdGet: Starting template retrieval for ID: %s", id)
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		logging.Debugf("EmailTemplatesIdGet: Authentication failed: %v", err)
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}
	logging.Debugf("EmailTemplatesIdGet: Authentication successful, tenantID: %s", tenantID)

	logging.Debugf("EmailTemplatesIdGet: Retrieving template from tenant: %s", tenantID)
	template, err := db.GetEmailTemplateDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"id": id})
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		logging.Debugf("EmailTemplatesIdGet: Error retrieving template from tenant: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	if template == nil {
		//Get SuperTenantId
		superAdminTenant, err := db.GetSuperAdminTenant(s.DB)
		if err != nil {
			logging.Debugf("EmailTemplatesIdGet: Error retrieving super admin tenant: %v", err)
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
		IdString := superAdminTenant.ID.String()
		logging.Debugf("EmailTemplatesIdGet: Template not found in tenant, checking super admin templates")
		template, err = db.GetEmailTemplateDao().GetDataOne(s.DB, &IdString, map[string]interface{}{"id": id})
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			logging.Debugf("EmailTemplatesIdGet: Error retrieving template from super admin: %v", err)
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
		if template != nil {
			logging.Debugf("EmailTemplatesIdGet: Found template in super admin templates")
		} else {
			logging.Debugf("EmailTemplatesIdGet: Template not found in super admin templates either")
		}
	} else {
		logging.Debugf("EmailTemplatesIdGet: Found template in tenant templates")
	}

	return openapi.Response(200, template), nil
}

// EmailTemplatesIdPut - Update email template
func (s *DefaultAPIService) EmailTemplatesIdPut(ctx context.Context, id string, emailTemplate db.EmailTemplateData) (openapi.ImplResponse, error) {
	logging.Debugf("EmailTemplatesIdPut: Starting template update for ID: %s", id)
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		logging.Debugf("EmailTemplatesIdPut: Authentication failed: %v", err)
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}
	logging.Debugf("EmailTemplatesIdPut: Authentication successful, tenantID: %s", tenantID)

	// Check if the email template exists
	logging.Debugf("EmailTemplatesIdPut: Checking if template exists with ID: %s", id)
	existingTemplate, err := db.GetEmailTemplateDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"id": id})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			logging.Debugf("EmailTemplatesIdPut: Template not found: %s", id)
			return openapi.Response(http.StatusNotFound, nil), nil
		}
		logging.Debugf("EmailTemplatesIdPut: Error checking template existence: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if existingTemplate == nil {
		logging.Debugf("EmailTemplatesIdPut: Template is nil for ID: %s", id)
		return openapi.Response(http.StatusNotFound, nil), nil
	}
	logging.Debugf("EmailTemplatesIdPut: Found existing template: %s", existingTemplate.Name)

	// Validate required fields
	logging.Debugf("EmailTemplatesIdPut: Validating required fields for template: %s", emailTemplate.Name)
	if emailTemplate.Name == "" {
		logging.Debugf("EmailTemplatesIdPut: Validation failed - Name is required")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Name is required",
			Code:    400,
		}), nil
	}

	if emailTemplate.HtmlBody == "" {
		logging.Debugf("EmailTemplatesIdPut: Validation failed - HTML body is required")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "HTML body is required",
			Code:    400,
		}), nil
	}

	// Validate sender display name
	if emailTemplate.SenderDisplayName == "" {
		logging.Debugf("EmailTemplatesIdPut: Validation failed - Sender display name is required")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Sender display name is required",
			Code:    400,
		}), nil
	}

	// Validate sender email
	if emailTemplate.SenderEmail == "" {
		logging.Debugf("EmailTemplatesIdPut: Validation failed - Sender email is required")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Sender email is required",
			Code:    400,
		}), nil
	}

	logging.Debugf("EmailTemplatesIdPut: Validating email format: %s", emailTemplate.SenderEmail)
	err = validation.ValidateEmail(emailTemplate.SenderEmail)
	if err != nil {
		logging.Debugf("EmailTemplatesIdPut: Email validation failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    400,
		}), nil
	}

	// Check if name already exists for this tenant (excluding current template)
	if emailTemplate.Name != existingTemplate.Name {
		logging.Debugf("EmailTemplatesIdPut: Checking for duplicate name: %s", emailTemplate.Name)
		duplicateTemplate, err := db.GetEmailTemplateDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"name": emailTemplate.Name})
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			logging.Debugf("EmailTemplatesIdPut: Error checking for duplicate name: %v", err)
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
		if duplicateTemplate != nil {
			logging.Debugf("EmailTemplatesIdPut: Duplicate template name found: %s", emailTemplate.Name)
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Email template with this name already exists",
				Code:    400,
			}), nil
		}
		logging.Debugf("EmailTemplatesIdPut: No duplicate name found: %s", emailTemplate.Name)
	}

	logging.Debugf("EmailTemplatesIdPut: Updating template fields for ID: %s", id)
	existingTemplate.Name = emailTemplate.Name
	existingTemplate.Description = emailTemplate.Description
	existingTemplate.HtmlBody = emailTemplate.HtmlBody
	existingTemplate.SenderDisplayName = emailTemplate.SenderDisplayName
	existingTemplate.SenderEmail = emailTemplate.SenderEmail
	existingTemplate.Subject = emailTemplate.Subject
	existingTemplate.Severity = emailTemplate.Severity
	existingTemplate.Topical = emailTemplate.Topical

	logging.Debugf("EmailTemplatesIdPut: Saving updated template to database")
	err = db.GetEmailTemplateDao().UpdateData(s.DB, &tenantID, id, existingTemplate)
	if err != nil {
		logging.Debugf("EmailTemplatesIdPut: Failed to update template: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	logging.Debugf("EmailTemplatesIdPut: Successfully updated template: %s", existingTemplate.Name)
	return openapi.Response(200, existingTemplate), nil
}

// EmailTemplatesIdDelete - Delete email template
func (s *DefaultAPIService) EmailTemplatesIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
	logging.Debugf("EmailTemplatesIdDelete: Starting template deletion for ID: %s", id)
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		logging.Debugf("EmailTemplatesIdDelete: Authentication failed: %v", err)
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}
	logging.Debugf("EmailTemplatesIdDelete: Authentication successful, tenantID: %s", tenantID)

	// Check if the email template exists
	logging.Debugf("EmailTemplatesIdDelete: Checking if template exists with ID: %s", id)
	existingTemplate, err := db.GetEmailTemplateDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"id": id})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			logging.Debugf("EmailTemplatesIdDelete: Template not found: %s", id)
			return openapi.Response(http.StatusNotFound, nil), nil
		}
		logging.Debugf("EmailTemplatesIdDelete: Error checking template existence: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if existingTemplate == nil {
		logging.Debugf("EmailTemplatesIdDelete: Template is nil for ID: %s", id)
		return openapi.Response(http.StatusNotFound, nil), nil
	}
	logging.Debugf("EmailTemplatesIdDelete: Found template to delete: %s", existingTemplate.Name)

	logging.Debugf("EmailTemplatesIdDelete: Deleting template from database")
	err = db.GetEmailTemplateDao().Delete(s.DB, &tenantID, id)
	if err != nil {
		logging.Debugf("EmailTemplatesIdDelete: Failed to delete template: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Note: Email templates are now managed through attack vectors.
	// Attack vector memberships are cleaned up when attack vectors are deleted.
	logging.Debugf("EmailTemplatesIdDelete: Successfully deleted template")
	return openapi.Response(204, nil), nil
}

func (s *DefaultAPIService) EmailTemplatesOperationImportPost(ctx context.Context, archive *os.File) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	logging.Infof("[email-import] start tenant=%s", tenantID)

	archive, err = os.Open(archive.Name())
	if err != nil {
		logging.Infof("[email-import] open failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to open uploaded file",
			Code:    400,
		}), err
	}

	stat, err := archive.Stat()
	if err != nil {
		logging.Infof("[email-import] stat failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to stat uploaded file",
			Code:    400,
		}), err
	}
	size := stat.Size()
	if size == 0 {
		logging.Infof("[email-import] uploaded file empty")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Uploaded file is empty",
			Code:    400,
		}), nil
	}

	zipBytes := make([]byte, size)
	_, err = archive.Read(zipBytes)
	if err != nil {
		logging.Infof("[email-import] read uploaded file failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to read uploaded file",
			Code:    400,
		}), err
	}

	// Open the zip archive from the bytes
	readerAt := bytes.NewReader(zipBytes)
	zipReader, err := zip.NewReader(readerAt, size)
	if err != nil {
		logging.Infof("[email-import] open zip failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to open zip archive",
			Code:    400,
		}), err
	}
	logging.Infof("[email-import] zip entries=%d", len(zipReader.File))

	// Find the excel file in the zip archive
	excelFile := ""
	var excelFileReader io.ReadCloser

	htmlFileMap := map[string]string{}
	for _, file := range zipReader.File {
		if strings.Contains(file.Name, "xlsx") {
			if excelFile != "" {
				logging.Infof("[email-import] multiple excel files: %s and %s", excelFile, file.Name)
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "Multiple Excel files found in the zip archive",
					Code:    400,
				}), nil
			}
			excelFile = file.Name
			excelFileReader, err = file.Open()
			if err != nil {
				logging.Infof("[email-import] open excel failed: %s: %v", file.Name, err)
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "Failed to open Excel file in zip",
					Code:    400,
				}), err
			}
			defer excelFileReader.Close()
			logging.Infof("[email-import] found excel=%s", excelFile)
		} else if strings.Contains(file.Name, "html") {
			htmlFileReader, err := file.Open()
			if err != nil {
				logging.Infof("[email-import] open html failed: %s: %v", file.Name, err)
				continue
			}
			htmlBytes, err := io.ReadAll(htmlFileReader)
			htmlFileReader.Close()
			if err != nil {
				logging.Infof("[email-import] read html failed: %s: %v", file.Name, err)
				continue
			}
			logging.Infof("[email-import] found html=%s", file.Name)
			parts := strings.Split(file.Name, "/")
			fileName := parts[len(parts)-1]
			htmlFileMap[fileName] = base64.StdEncoding.EncodeToString(htmlBytes)
		}
	}

	if excelFile == "" {
		logging.Infof("[email-import] no excel found in zip")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Excel file not found in the zip archive",
			Code:    400,
		}), nil
	}

	if excelFileReader == nil {
		logging.Infof("[email-import] excelFileReader is nil")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to read Excel file from zip",
			Code:    400,
		}), nil
	}

	logging.Infof("[email-import] collected html files=%d", len(htmlFileMap))

	// Read the Excel file into memory
	excelBytes, err := io.ReadAll(excelFileReader)
	if err != nil {
		logging.Infof("[email-import] read excel bytes failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to read Excel file",
			Code:    400,
		}), err
	}

	// Parse the Excel file using excelize
	f, err := excelize.OpenReader(bytes.NewReader(excelBytes))
	if err != nil {
		logging.Infof("[email-import] parse excel failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to parse Excel file",
			Code:    400,
		}), err
	}
	defer f.Close()

	sheetName := f.GetSheetName(0)
	if sheetName == "" {
		logging.Infof("[email-import] excel has no sheets")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Excel file has no sheets",
			Code:    400,
		}), nil
	}
	logging.Infof("[email-import] using sheet=%s", sheetName)

	rows, err := f.GetRows(sheetName)
	if err != nil {
		logging.Infof("[email-import] get rows failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to read rows from Excel sheet",
			Code:    400,
		}), err
	}
	logging.Infof("[email-import] rows (including header)=%d", len(rows))

	var createdTemplates []db.EmailTemplateData
	// Assume first row is header, start from row 1
	for i, row := range rows {
		if i == 0 {
			continue
		}
		if len(row) < 6 {
			logging.Infof("[email-import] row %d skipped: too few columns (%d)", i+1, len(row))
			continue
		}
		name := row[0]
		htmlFilename := row[1]
		senderDisplayName := row[2]
		senderEmail := row[3]
		subject := row[4]
		_ = row[5] // category - not used in current API spec
		severity := ""
		if len(row) > 6 {
			severity = row[6]
		}
		topical := ""
		if len(row) > 7 {
			topical = row[7]
		}
		// landingPageURL from row[8] - not used in current API spec
		if len(row) > 8 {
			_ = row[8] // landingPageURL - not used in current API spec
		}

		// Find the HTML file in the zip
		htmlContent, ok := htmlFileMap[htmlFilename]
		if !ok || htmlContent == "" {
			logging.Infof("[email-import] row %d skipped: html not found: %s", i+1, htmlFilename)
			continue
		}

		// Create the email template object
		template := db.EmailTemplateData{
			Name:              name,
			HtmlBody:          htmlContent,
			SenderDisplayName: senderDisplayName,
			SenderEmail:       senderEmail,
			Subject:           subject,
			Severity:          severity,
			Topical:           topical,
			TenantId:          tenantID,
		}

		createdTemplates = append(createdTemplates, template)
		logging.Infof("[email-import] queued template name=%s file=%s", name, htmlFilename)
	}

	for _, template := range createdTemplates {
		// If the template with the same name and group does not exist, create it; otherwise, skip
		existing, err := db.GetEmailTemplateDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{
			"name": template.Name,
		})
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			logging.Infof("[email-import] failed to check template existence for '%s': %v", template.Name, err)
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
		if existing != nil {
			logging.Infof("[email-import] template already exists, skipping: name=%s", template.Name)
			continue
		}
		err = db.GetEmailTemplateDao().Create(s.DB, &tenantID, &template)
		if err != nil {
			logging.Infof("[email-import] create failed name=%s err=%v", template.Name, err)
			return openapi.Response(http.StatusInternalServerError, nil), err
		}

		logging.Infof("[email-import] created id=%s name=%s", template.Id, template.Name)
	}

	isSuperAdminTenant, err := db.IsSuperAdminTenantID(s.DB, tenantID)
	if err != nil {
		logging.Infof("[email-import] failed to check if tenant is super admin: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if isSuperAdminTenant && len(createdTemplates) > 0 {
		//Set template update available for all tenants
		//Update all tenants to have template update available
		tenantRepo := db.NewTenantRepository(s.DB)
		tenants, err := tenantRepo.GetAllExceptSuperAdmin()
		if err != nil {
			logging.Infof("[email-import] failed to get tenants: %v", err)
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
		for _, tenant := range tenants {
			err = tenantRepo.UpdateTemplateAvailability(tenant.ID, true)
			if err != nil {
				logging.Infof("[email-import] failed to update tenant: %v", err)
				return openapi.Response(http.StatusInternalServerError, nil), err
			}
		}
		logging.Infof("[email-import] set template update available for all tenants")
	}

	logging.Infof("[email-import] done imported=%d skipped=%d", len(createdTemplates), len(rows)-len(createdTemplates)-1)

	return openapi.Response(http.StatusOK, openapi.EmailTemplatesOperationImportPost200Response{
		Imported: int32(len(createdTemplates)),
		Skipped:  int32(len(rows) - len(createdTemplates) - 1),
	}), nil
}

// EmailTemplatesGeneratePost - Generate email template (Async)
func (s *DefaultAPIService) EmailTemplatesGeneratePost(ctx context.Context, emailTemplatesGeneratePostRequest openapi.EmailTemplatesGeneratePostRequest) (openapi.ImplResponse, error) {
	logging.Debugf("EmailTemplatesGeneratePost: Starting async email template generation")
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		logging.Debugf("EmailTemplatesGeneratePost: Authentication failed: %v", err)
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}
	logging.Debugf("EmailTemplatesGeneratePost: Authentication successful, tenantID: %s", tenantID)

	// Validate required fields
	logging.Debugf("EmailTemplatesGeneratePost: Validating request fields")
	if emailTemplatesGeneratePostRequest.Subject == "" {
		logging.Debugf("EmailTemplatesGeneratePost: Validation failed - Subject is required")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Subject is required",
			Code:    400,
		}), nil
	}

	if emailTemplatesGeneratePostRequest.Details == "" {
		logging.Debugf("EmailTemplatesGeneratePost: Validation failed - Details are required")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Details are required",
			Code:    400,
		}), nil
	}

	logging.Debugf("EmailTemplatesGeneratePost: Validation successful - Subject: %s, Details: %s", emailTemplatesGeneratePostRequest.Subject, emailTemplatesGeneratePostRequest.Details)

	// Get color scheme from request, default to "blue" if not provided
	colorScheme := "blue"
	if emailTemplatesGeneratePostRequest.ColorScheme != "" {
		colorScheme = emailTemplatesGeneratePostRequest.ColorScheme
	}

	// Create input data for the operation
	inputData := map[string]interface{}{
		"subject":     emailTemplatesGeneratePostRequest.Subject,
		"details":     emailTemplatesGeneratePostRequest.Details,
		"colorScheme": colorScheme,
	}

	// Marshal input data to JSON
	inputJSON, err := json.Marshal(inputData)
	if err != nil {
		logging.Debugf("EmailTemplatesGeneratePost: Failed to marshal input data: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to process request data",
			Code:    500,
		}), err
	}

	// Create operation record
	operationData := db.OperationData{
		Name:          fmt.Sprintf("Generate Email Template: %s", emailTemplatesGeneratePostRequest.Subject),
		OperationType: db.OperationTypeEmailTemplateGeneration,
		Status:        db.OperationStatusPending,
		Input:         datatypes.JSON(inputJSON),
		TenantId:      tenantID,
	}

	logging.Debugf("EmailTemplatesGeneratePost: Creating operation record")
	err = db.GetOperationDao().Create(s.DB, &tenantID, &operationData)
	if err != nil {
		logging.Debugf("EmailTemplatesGeneratePost: Failed to create operation: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to create operation",
			Code:    500,
		}), err
	}

	logging.Debugf("EmailTemplatesGeneratePost: Operation created with ID: %s", operationData.Id)

	// Start background processing (this will be handled by the worker goroutine)
	// The operation is now in pending status and will be picked up by the worker

	response := openapi.EmailTemplatesGeneratePost202Response{
		OperationId: operationData.Id,
		Message:     "Email template generation started",
	}

	logging.Debugf("EmailTemplatesGeneratePost: Successfully created async operation")
	return openapi.Response(http.StatusAccepted, response), nil
}

// EmailTemplatesOperationSyncSystemTemplatesPost - Sync system templates
func (s *DefaultAPIService) EmailTemplatesOperationSyncSystemTemplatesPost(ctx context.Context) (openapi.ImplResponse, error) {
	logging.Debugf("EmailTemplatesOperationSyncSystemTemplatesPost: Starting system templates sync")
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		logging.Debugf("EmailTemplatesOperationSyncSystemTemplatesPost: Authentication failed: %v", err)
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}
	logging.Debugf("EmailTemplatesOperationSyncSystemTemplatesPost: Authentication successful, tenantID: %s", tenantID)

	logging.Infof("[sync-system-templates] start tenant=%s", tenantID)

	//get system landing pages
	systemLandingPages, err := db.GetLandingPageDao().GetDataMany(s.DB, &utils.SuperAdminTenantId, nil)
	if err != nil {
		logging.Infof("[sync-system-templates] failed to get system landing pages: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get system landing pages",
			Code:    500,
		}), err
	}
	logging.Infof("[sync-system-templates] found %d system landing pages", len(systemLandingPages))

	landingPageSyncedCount := 0
	landingPageSkippedCount := 0
	systemToUserLandingPageMap := map[string]string{}
	//sync landing pages
	for _, systemLandingPage := range systemLandingPages {
		existing, err := db.GetLandingPageDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{
			"systemLandingPageId": systemLandingPage.Id,
		})
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			logging.Infof("[sync-system-templates] failed to check landing page existence for '%s': %v", systemLandingPage.Name, err)
			continue
		}
		if existing != nil {
			logging.Infof("[sync-system-templates] landing page already exists, skipping: name=%s", systemLandingPage.Name)
			landingPageSkippedCount++
			systemToUserLandingPageMap[systemLandingPage.Id] = existing.Id
			continue
		}
		systemLandingPage.Id = ""
		systemLandingPage.TenantId = tenantID
		err = db.GetLandingPageDao().Create(s.DB, &tenantID, systemLandingPage)
		if err != nil {
			logging.Infof("[sync-system-templates] create failed name=%s err=%v", systemLandingPage.Name, err)
			continue
		}
		systemToUserLandingPageMap[systemLandingPage.Id] = systemLandingPage.Id

		logging.Infof("[sync-system-templates] synced landing page id=%s name=%s", systemLandingPage.Id, systemLandingPage.Name)
		landingPageSyncedCount++
	}

	//get all simulation profiles and add email templates to them if useDefaultEmailTemplates is true
	simulationProfiles, err := db.GetSimulationProfileDao().GetDataMany(s.DB, &tenantID, map[string]interface{}{"useDefaultEmailTemplates": true})
	if err != nil {
		logging.Infof("[sync-system-templates] failed to get simulation profiles: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get simulation profiles",
			Code:    500,
		}), err
	}
	logging.Infof("[sync-system-templates] found %d simulation profiles", len(simulationProfiles))

	simulationProfileIdList := []string{}
	for _, simulationProfile := range simulationProfiles {
		simulationProfileIdList = append(simulationProfileIdList, simulationProfile.Id)
	}

	systemTemplateSkippedCount := 0
	systemTemplateSyncedCount := 0
	// Get all system email templates from super admin tenant
	systemEmailTemplates, err := db.GetEmailTemplateDao().GetDataMany(s.DB, &utils.SuperAdminTenantId, nil)
	if err != nil {
		logging.Infof("[sync-system-templates] failed to get system templates: %v", err)
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get system templates",
			Code:    500,
		}), err
	}
	logging.Infof("[sync-system-templates] found %d system templates", len(systemEmailTemplates))

	// Sync each system template to the current tenant
	for _, systemTemplate := range systemEmailTemplates {
		// Check if template already exists in the tenant
		existing, err := db.GetEmailTemplateDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{
			"systemTemplateId": systemTemplate.Id,
		})
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			logging.Infof("[sync-system-templates] failed to check template existence for '%s': %v", systemTemplate.Name, err)
			continue
		}
		if existing != nil {
			logging.Infof("[sync-system-templates] template already exists, skipping: name=%s", systemTemplate.Name)
			systemTemplateSkippedCount++
			continue
		}

		// Create a copy of the system template for the current tenant
		systemTemplate.SystemTemplateId = systemTemplate.Id
		systemTemplate.Id = ""
		systemTemplate.TenantId = tenantID

		err = db.GetEmailTemplateDao().Create(s.DB, &tenantID, systemTemplate)
		if err != nil {
			logging.Infof("[sync-system-templates] create failed name=%s err=%v", systemTemplate.Name, err)
			continue
		}

		logging.Infof("[sync-system-templates] synced template id=%s name=%s", systemTemplate.Id, systemTemplate.Name)
		systemTemplateSyncedCount++
	}

	logging.Infof("[sync-system-templates] done synced=%d skipped=%d", systemTemplateSyncedCount, systemTemplateSkippedCount)

	// Reset the template update available flag for this tenant after sync
	tenantRepo := db.NewTenantRepository(s.DB)
	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		logging.Infof("[sync-system-templates] failed to parse tenant ID: %v", err)
	} else {
		err = tenantRepo.UpdateTemplateAvailability(tenantUUID, false)
		if err != nil {
			logging.Infof("[sync-system-templates] failed to reset template update flag: %v", err)
		} else {
			logging.Infof("[sync-system-templates] reset template update available flag for tenant %s", tenantID)
		}
	}

	return openapi.Response(http.StatusOK, "System templates synced successfully"), nil
}

// loadPromptTemplate loads the appropriate prompt template based on the category
func loadPromptTemplate(category string) string {
	logging.Debugf("loadPromptTemplate: Loading prompt template for category: %s", category)
	// Define the base path for prompt templates
	basePath := "prompts/"

	// Map category to filename
	var filename string
	switch category {
	case "credential_harvesting":
		filename = "credential_harvesting.txt"
	case "malware_delivery":
		filename = "malware_delivery.txt"
	case "business_email_compromise":
		filename = "business_email_compromise.txt"
	case "spoofed_it_security":
		filename = "spoofed_it_security.txt"
	case "fake_service_notifications":
		filename = "fake_service_notifications.txt"
	case "social_media_messaging":
		filename = "social_media_messaging.txt"
	case "rewards_promotions":
		filename = "rewards_promotions.txt"
	case "spear_phishing":
		filename = "spear_phishing.txt"
	case "whaling":
		filename = "whaling.txt"
	case "clone_phishing":
		filename = "clone_phishing.txt"
	default:
		// Default to credential harvesting if category is not recognized
		filename = "credential_harvesting.txt"
		logging.Debugf("loadPromptTemplate: Unknown category '%s', using default: %s", category, filename)
	}
	logging.Debugf("loadPromptTemplate: Selected filename: %s", filename)

	// Read the prompt template file
	filePath := basePath + filename
	logging.Debugf("loadPromptTemplate: Reading file: %s", filePath)
	content, err := os.ReadFile(filePath)
	if err != nil {
		logging.Debugf("loadPromptTemplate: Error reading prompt template for category %s: %v", category, err)
		// Return a default prompt if file cannot be read
		return `You are creating a SAFE phishing-simulation EMAIL TEMPLATE for authorized internal security awareness training.
Output ONLY valid HTML (no Markdown, no commentary). Do not include <html> or <head>, only the inner body structure.
Use the placeholders {company}, {target}, and {cta_url} exactly as written. Do NOT invent brand names or real companies.
Do NOT include any disclaimer, simulation notice, or training notice in the email body or footer.

Requirements:
- Structure:
  <h1>Subject line</h1>
  <p>Greeting using {target}</p>
  <p>Brief context and reason for email (2–4 sentences)</p>
  <p>One clear call to action as a BUTTON linking to {cta_url}</p>
  <p>Closing & signature mentioning {company}</p>
- Keep total length under ~200 words.
- Professional, neutral tone (no fearmongering).
- Accessibility: the CTA link must have an aria-label.
- No images, no external CSS; minimal inline styles only.

Subject: "{subject}"
Details: "{details}"
Button style (use exactly this CSS):
{button_style}
Return ONLY the HTML fragment.`
	}

	logging.Debugf("loadPromptTemplate: Successfully loaded template, content length: %d characters", len(content))
	return string(content)
}
