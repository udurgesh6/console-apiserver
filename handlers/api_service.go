/*
 * PhishSheriff Phishing Simulator API
 *
 * API for managing phishing simulation campaigns and related resources.
 *
 * API version: 1.0.0
 */

package handlers

import (
	"phishsheriff/console-apiserver/services"

	"gorm.io/gorm"
)

// DefaultAPIService is a service that implements the logic for the DefaultAPIServicer
// This service should implement the business logic for every endpoint for the DefaultAPI API.
// Include any external packages or services that will be required by this service.
type DefaultAPIService struct {
	DB                       *gorm.DB
	courseService            *services.CourseService
	awarenessProgressService *services.AwarenessProgressService
}

// NewDefaultAPIService creates a default api service
func NewDefaultAPIService() *DefaultAPIService {
	return &DefaultAPIService{}
}

// SetDB sets the database connection
func (s *DefaultAPIService) SetDB(db *gorm.DB) {
	s.DB = db
	// Initialize course service
	s.courseService = services.NewCourseService(db)
	// Initialize awareness progress service
	s.awarenessProgressService = services.NewAwarenessProgressService(db)
}

// Stop gracefully stops the service
func (s *DefaultAPIService) Stop() {
	// No background workers to stop
}
