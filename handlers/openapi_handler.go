package handlers

import (
	_ "embed"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"phishsheriff/common/logging"
)

//go:embed openapi.yaml
var embeddedOpenAPIContent []byte

// OpenAPIGetHandler returns an http.HandlerFunc for serving OpenAPI YAML
func OpenAPIGetHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var content []byte
		var err error

		// First try embedded content (works in all environments)
		if len(embeddedOpenAPIContent) > 0 {
			content = embeddedOpenAPIContent
		} else {
			// Fallback: Try multiple possible locations for openapi.yaml
			possiblePaths := []string{
				"common/openapi/openapi.yaml",                                  // From project root
				filepath.Join("..", "common", "openapi", "openapi.yaml"),       // From apiserver directory
				filepath.Join("..", "..", "common", "openapi", "openapi.yaml"), // From handlers directory
			}

			// Also try relative to executable location
			if execPath, execErr := os.Executable(); execErr == nil {
				execDir := filepath.Dir(execPath)
				possiblePaths = append(possiblePaths,
					filepath.Join(execDir, "common", "openapi", "openapi.yaml"),
					filepath.Join(execDir, "..", "common", "openapi", "openapi.yaml"),
				)
			}

			// Try each possible path
			for _, path := range possiblePaths {
				content, err = os.ReadFile(path)
				if err == nil {
					break
				}
			}

			if err != nil {
				logging.Errorf("Failed to read OpenAPI specification from any known location: %v", err)
				http.Error(w, "Failed to read OpenAPI specification", http.StatusInternalServerError)
				return
			}
		}

		// Set content type
		w.Header().Set("Content-Type", "application/x-yaml")
		w.WriteHeader(http.StatusOK)
		w.Write(content)
	}
}

// SwaggerUIHandler returns an http.HandlerFunc for serving Swagger UI
func SwaggerUIHandler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		// Get the base URL for the OpenAPI spec
		scheme := "http"
		if r.TLS != nil {
			scheme = "https"
		}
		baseURL := fmt.Sprintf("%s://%s", scheme, r.Host)
		openAPISpecURL := fmt.Sprintf("%s/v1/openapi.yaml", baseURL)

		// Swagger UI HTML with CDN
		html := fmt.Sprintf(`<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <title>PhishSheriff API Documentation</title>
    <link rel="stylesheet" type="text/css" href="https://unpkg.com/swagger-ui-dist@5.9.0/swagger-ui.css" />
    <style>
        html {
            box-sizing: border-box;
            overflow: -moz-scrollbars-vertical;
            overflow-y: scroll;
        }
        *, *:before, *:after {
            box-sizing: inherit;
        }
        body {
            margin:0;
            background: #fafafa;
        }
    </style>
</head>
<body>
    <div id="swagger-ui"></div>
    <script src="https://unpkg.com/swagger-ui-dist@5.9.0/swagger-ui-bundle.js"></script>
    <script src="https://unpkg.com/swagger-ui-dist@5.9.0/swagger-ui-standalone-preset.js"></script>
    <script>
        window.onload = function() {
            const ui = SwaggerUIBundle({
                url: "%s",
                dom_id: '#swagger-ui',
                deepLinking: true,
                presets: [
                    SwaggerUIBundle.presets.apis,
                    SwaggerUIStandalonePreset
                ],
                plugins: [
                    SwaggerUIBundle.plugins.DownloadUrl
                ],
                layout: "StandaloneLayout"
            });
        };
    </script>
</body>
</html>`, openAPISpecURL)

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(html))
	}
}
