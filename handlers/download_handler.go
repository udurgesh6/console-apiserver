package handlers

import (
	"context"
	"net/http"
	"os"

	openapi "phishsheriff/common/openapi/generated-server/go"
)

// DownloadTemplateTemplateNameGet - Download template
func (s *DefaultAPIService) DownloadTemplateTemplateNameGet(ctx context.Context, templateName string) (openapi.ImplResponse, error) {
	switch templateName {
	case "user-import-template":
		filePath := "/app/files/user-import-template.xlsx"
		f, err := os.Open(filePath)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, openapi.ModelError{Message: "Failed to open template", Code: 500}), err
		}
		return openapi.Response(http.StatusOK, f), nil
	default:
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{Message: "Invalid template name", Code: 400}), nil
	}
}
