package handlers

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	openapi "phishsheriff/common/openapi/generated-server/go"
	"phishsheriff/common/utils"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

// LandingPagesGet - List landing pages
func (s *DefaultAPIService) LandingPagesGet(ctx context.Context, limit int32, offset int32, query string, sortKey string, sortDirection string) (openapi.ImplResponse, error) {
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
		"isActive":  true,
		"hostName":  true,
	}
	sortKeyValue := "name" // default
	if sortKey != "" {
		if validSortKeys[sortKey] {
			sortKeyValue = sortKey
		} else {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: fmt.Sprintf("Invalid sortKey: %s. Valid values are: name, createdAt, updatedAt, isActive, hostName", sortKey),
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

	landingPages, total, err := db.GetLandingPageDao().GetDataManyPaginatedWithQueryAndSort(s.DB, &tenantID, nil, int(limit), int(offset), nameQuery, sortKeyValue, sortDirValue)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// get landing pages for superadmin tenant and append to the list
	// Note: For pagination, we need to handle superadmin pages differently
	// For now, we'll only include tenant's own pages in pagination
	// If superadmin pages are needed, they should be requested separately or handled in a different way
	if tenantID != utils.SuperAdminTenantId {
		// Get superadmin pages without pagination (they're typically few)
		superAdminLandingPages, _, err := db.GetLandingPageDao().GetDataManyPaginated(s.DB, &utils.SuperAdminTenantId, nil, 100, 0)
		if err == nil && superAdminLandingPages != nil {
			landingPages = append(landingPages, superAdminLandingPages...)
			// Note: total count doesn't include superadmin pages in this implementation
			// This could be improved if needed
		}
	}

	// Build typed paginated response - flatten pointer slice to value slice
	items := make([]openapi.LandingPagesGet200ResponseLandingPagesInner, 0, len(landingPages))
	for _, lp := range landingPages {
		if lp != nil {
			items = append(items, *lp)
		}
	}

	resp := openapi.LandingPagesGet200Response{
		LandingPages: items,
		Total:        int32(total),
		Limit:        limit,
		Offset:       offset,
	}

	return openapi.Response(http.StatusOK, resp), nil
}

// LandingPagesPost - Create landing page
func (s *DefaultAPIService) LandingPagesPost(ctx context.Context, landingPage openapi.LandingPagesGet200ResponseLandingPagesInner) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Validate required fields
	if landingPage.Name == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Name is required",
			Code:    400,
		}), nil
	}

	if landingPage.HtmlPage == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "HTML page content is required",
			Code:    400,
		}), nil
	}

	// Check if name already exists for this tenant
	existingLandingPage, err := db.GetLandingPageDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"name": landingPage.Name})
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if existingLandingPage != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Landing page with this name already exists",
			Code:    400,
		}), nil
	}

	// Generate ID and timestamps
	now := time.Now().Unix()
	landingPageData := openapi.LandingPagesGet200ResponseLandingPagesInner{
		Id:          uuid.New().String(),
		Name:        landingPage.Name,
		Description: landingPage.Description,
		HtmlPage:    landingPage.HtmlPage,
		Url:         landingPage.Url,
		TenantId:    tenantID,
		CreatedAt:   now,
		UpdatedAt:   now,
	}

	err = db.GetLandingPageDao().Create(s.DB, &tenantID, &landingPageData)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	return openapi.Response(201, landingPageData), nil
}

// LandingPagesIdGet - Get landing page
func (s *DefaultAPIService) LandingPagesIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	landingPage, err := db.GetLandingPageDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"id": id})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, nil), nil
		}
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	return openapi.Response(200, landingPage), nil
}

// LandingPagesIdPut - Update landing page
func (s *DefaultAPIService) LandingPagesIdPut(ctx context.Context, id string, landingPage openapi.LandingPagesGet200ResponseLandingPagesInner) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Check if the landing page exists (allows access to PhishSheriff tenant's pages)
	existingLandingPage, err := db.GetLandingPageDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"id": id})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, nil), nil
		}
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if existingLandingPage == nil {
		return openapi.Response(http.StatusNotFound, nil), nil
	}

	// Prevent editing PhishSheriff tenant's landing pages
	tenantRepo := db.NewTenantRepository(s.DB)
	phishSheriffTenant, err := tenantRepo.GetSuperAdminTenant()
	if err == nil && phishSheriffTenant != nil && existingLandingPage.TenantId == phishSheriffTenant.ID.String() && tenantID != phishSheriffTenant.ID.String() {
		return openapi.Response(http.StatusForbidden, openapi.ModelError{
			Message: "Cannot edit landing pages created by PhishSheriff",
			Code:    403,
		}), nil
	}

	// Validate required fields
	if landingPage.Name == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Name is required",
			Code:    400,
		}), nil
	}

	if landingPage.HtmlPage == "" {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "HTML page content is required",
			Code:    400,
		}), nil
	}

	// Check if name already exists for this tenant (excluding current landing page)
	if landingPage.Name != existingLandingPage.Name {
		duplicateLandingPage, err := db.GetLandingPageDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"name": landingPage.Name})
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
		if duplicateLandingPage != nil {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Landing page with this name already exists",
				Code:    400,
			}), nil
		}
	}

	// Update the landing page data
	landingPageData := openapi.LandingPagesGet200ResponseLandingPagesInner{
		Id:          id,
		Name:        landingPage.Name,
		Description: landingPage.Description,
		HtmlPage:    landingPage.HtmlPage,
		Url:         landingPage.Url,
		TenantId:    tenantID,
		CreatedAt:   existingLandingPage.CreatedAt,
		UpdatedAt:   time.Now().Unix(),
	}

	err = db.GetLandingPageDao().UpdateData(s.DB, &tenantID, id, &landingPageData)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	return openapi.Response(200, landingPageData), nil
}

// LandingPagesIdDelete - Delete landing page
func (s *DefaultAPIService) LandingPagesIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Check if the landing page exists (allows access to PhishSheriff tenant's pages)
	existingLandingPage, err := db.GetLandingPageDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{"id": id})
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, nil), nil
		}
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	if existingLandingPage == nil {
		return openapi.Response(http.StatusNotFound, nil), nil
	}

	// Prevent deleting PhishSheriff tenant's landing pages
	tenantRepo := db.NewTenantRepository(s.DB)
	phishSheriffTenant, err := tenantRepo.GetSuperAdminTenant()
	if err == nil && phishSheriffTenant != nil && existingLandingPage.TenantId == phishSheriffTenant.ID.String() && tenantID != phishSheriffTenant.ID.String() {
		return openapi.Response(http.StatusForbidden, openapi.ModelError{
			Message: "Cannot delete landing pages created by PhishSheriff",
			Code:    403,
		}), nil
	}

	// Delete the landing page
	err = db.GetLandingPageDao().Delete(s.DB, &tenantID, id)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	return openapi.Response(204, nil), nil
}

// LandingPagesOperationImportPost - Import landing pages from ZIP file
func (s *DefaultAPIService) LandingPagesOperationImportPost(ctx context.Context, archive *os.File) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	logging.Infof("[landing-page-import] start tenant=%s", tenantID)

	archive, err = os.Open(archive.Name())
	if err != nil {
		logging.Infof("[landing-page-import] open failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to open uploaded file",
			Code:    400,
		}), err
	}

	stat, err := archive.Stat()
	if err != nil {
		logging.Infof("[landing-page-import] stat failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to stat uploaded file",
			Code:    400,
		}), err
	}
	size := stat.Size()
	if size == 0 {
		logging.Infof("[landing-page-import] uploaded file empty")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Uploaded file is empty",
			Code:    400,
		}), nil
	}

	zipBytes := make([]byte, size)
	_, err = archive.Read(zipBytes)
	if err != nil {
		logging.Infof("[landing-page-import] read uploaded file failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to read uploaded file",
			Code:    400,
		}), err
	}

	// Open the zip archive from the bytes
	readerAt := bytes.NewReader(zipBytes)
	zipReader, err := zip.NewReader(readerAt, size)
	if err != nil {
		logging.Infof("[landing-page-import] open zip failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to open zip archive",
			Code:    400,
		}), err
	}
	logging.Infof("[landing-page-import] zip entries=%d", len(zipReader.File))

	// Find the excel file in the zip archive
	excelFile := ""
	var excelFileReader io.ReadCloser

	htmlFileMap := map[string]string{}
	for _, file := range zipReader.File {
		if strings.Contains(file.Name, "xlsx") {
			if excelFile != "" {
				logging.Infof("[landing-page-import] multiple excel files: %s and %s", excelFile, file.Name)
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "Multiple Excel files found in the zip archive",
					Code:    400,
				}), nil
			}
			excelFile = file.Name
			excelFileReader, err = file.Open()
			if err != nil {
				logging.Infof("[landing-page-import] open excel failed: %s: %v", file.Name, err)
				return openapi.Response(http.StatusBadRequest, openapi.ModelError{
					Message: "Failed to open Excel file in zip",
					Code:    400,
				}), err
			}
			defer excelFileReader.Close()
			logging.Infof("[landing-page-import] found excel=%s", excelFile)
		} else if strings.Contains(file.Name, "html") {
			htmlFileReader, err := file.Open()
			if err != nil {
				logging.Infof("[landing-page-import] open html failed: %s: %v", file.Name, err)
				continue
			}
			htmlBytes, err := io.ReadAll(htmlFileReader)
			htmlFileReader.Close()
			if err != nil {
				logging.Infof("[landing-page-import] read html failed: %s: %v", file.Name, err)
				continue
			}
			logging.Infof("[landing-page-import] found html=%s", file.Name)
			parts := strings.Split(file.Name, "/")
			fileName := parts[len(parts)-1]
			htmlFileMap[fileName] = string(htmlBytes)
		}
	}

	if excelFile == "" {
		logging.Infof("[landing-page-import] no excel found in zip")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Excel file not found in the zip archive",
			Code:    400,
		}), nil
	}

	if excelFileReader == nil {
		logging.Infof("[landing-page-import] excelFileReader is nil")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to read Excel file from zip",
			Code:    400,
		}), nil
	}

	logging.Infof("[landing-page-import] collected html files=%d", len(htmlFileMap))

	// Read the Excel file into memory
	excelBytes, err := io.ReadAll(excelFileReader)
	if err != nil {
		logging.Infof("[landing-page-import] read excel bytes failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to read Excel file",
			Code:    400,
		}), err
	}

	// Parse the Excel file using excelize
	f, err := excelize.OpenReader(bytes.NewReader(excelBytes))
	if err != nil {
		logging.Infof("[landing-page-import] parse excel failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to parse Excel file",
			Code:    400,
		}), err
	}
	defer f.Close()

	sheetName := f.GetSheetName(0)
	if sheetName == "" {
		logging.Infof("[landing-page-import] excel has no sheets")
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Excel file has no sheets",
			Code:    400,
		}), nil
	}
	logging.Infof("[landing-page-import] using sheet=%s", sheetName)

	rows, err := f.GetRows(sheetName)
	if err != nil {
		logging.Infof("[landing-page-import] get rows failed: %v", err)
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Failed to read rows from Excel sheet",
			Code:    400,
		}), err
	}
	logging.Infof("[landing-page-import] rows (including header)=%d", len(rows))

	var createdLandingPages []openapi.LandingPagesGet200ResponseLandingPagesInner
	// Assume first row is header, start from row 1
	for i, row := range rows {
		if i == 0 {
			continue
		}
		if len(row) < 3 {
			logging.Infof("[landing-page-import] row %d skipped: too few columns (%d)", i+1, len(row))
			continue
		}
		name := row[0]
		htmlFilename := row[1]
		url := row[2]
		description := ""
		if len(row) > 3 {
			description = row[3]
		}

		// Find the HTML file in the zip
		htmlContent, ok := htmlFileMap[htmlFilename]
		if !ok || htmlContent == "" {
			logging.Infof("[landing-page-import] row %d skipped: html not found: %s", i+1, htmlFilename)
			continue
		}

		// Create the landing page object
		now := time.Now().Unix()
		landingPage := openapi.LandingPagesGet200ResponseLandingPagesInner{
			Name:        name,
			Description: description,
			HtmlPage:    htmlContent,
			Url:         url,
			TenantId:    tenantID,
			CreatedAt:   now,
			UpdatedAt:   now,
		}

		createdLandingPages = append(createdLandingPages, landingPage)
		logging.Infof("[landing-page-import] queued landing page name=%s file=%s", name, htmlFilename)
	}

	for _, landingPage := range createdLandingPages {
		// If the landing page with the same name does not exist, create it; otherwise, skip
		existing, err := db.GetLandingPageDao().GetDataOne(s.DB, &tenantID, map[string]interface{}{
			"name": landingPage.Name,
		})
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			logging.Infof("[landing-page-import] failed to check landing page existence for '%s': %v", landingPage.Name, err)
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
		if existing != nil {
			logging.Infof("[landing-page-import] landing page already exists, skipping: name=%s", landingPage.Name)
			continue
		}
		err = db.GetLandingPageDao().Create(s.DB, &tenantID, &landingPage)
		if err != nil {
			logging.Infof("[landing-page-import] create failed name=%s err=%v", landingPage.Name, err)
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
		logging.Infof("[landing-page-import] created id=%s name=%s", landingPage.Id, landingPage.Name)
	}

	if tenantID == utils.SuperAdminTenantId && len(createdLandingPages) > 0 {
		//Update all tenants to have landing page update available
		tenantRepo := db.NewTenantRepository(s.DB)
		tenants, err := tenantRepo.GetAllExceptSuperAdmin()
		if err != nil {
			logging.Infof("[landing-page-import] failed to get tenants: %v", err)
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
		for _, tenant := range tenants {
			err = tenantRepo.UpdateTemplateAvailability(tenant.ID, true)
			if err != nil {
				logging.Infof("[landing-page-import] failed to update tenant: %v", err)
				return openapi.Response(http.StatusInternalServerError, nil), err
			}
		}
		logging.Infof("[landing-page-import] set landing page update available for all tenants")
	}

	logging.Infof("[landing-page-import] done imported=%d skipped=%d", len(createdLandingPages), len(rows)-len(createdLandingPages)-1)

	return openapi.Response(http.StatusOK, map[string]interface{}{
		"imported": len(createdLandingPages),
		"skipped":  len(rows) - len(createdLandingPages) - 1,
	}), nil
}
