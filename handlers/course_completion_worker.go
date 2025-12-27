package handlers

import (
	"time"

	"phishsheriff/common/logging"
	"phishsheriff/console-apiserver/services"

	"gorm.io/gorm"
)

// CourseCompletionWorker handles background processing of course completion status updates
type CourseCompletionWorker struct {
	db                      *gorm.DB
	courseCompletionService *services.CourseCompletionService
	stopChan                chan bool
}

// NewCourseCompletionWorker creates a new course completion worker instance
func NewCourseCompletionWorker(db *gorm.DB) *CourseCompletionWorker {
	return &CourseCompletionWorker{
		db:                      db,
		courseCompletionService: services.NewCourseCompletionService(db),
		stopChan:                make(chan bool),
	}
}

// Start begins the background worker processing
func (cw *CourseCompletionWorker) Start() {
	logging.Infof("CourseCompletionWorker: Starting background course completion updater")

	go func() {
		// Run every 15 minutes
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()

		// Run once immediately on startup
		cw.updateCourseCompletions()

		for {
			select {
			case <-ticker.C:
				cw.updateCourseCompletions()
			case <-cw.stopChan:
				logging.Infof("CourseCompletionWorker: Stopping background course completion updater")
				return
			}
		}
	}()
}

// Stop stops the background worker
func (cw *CourseCompletionWorker) Stop() {
	close(cw.stopChan)
}

// updateCourseCompletions updates course completion status for all assignments
func (cw *CourseCompletionWorker) updateCourseCompletions() {
	logging.Debug("CourseCompletionWorker: Starting course completion update cycle")

	if err := cw.courseCompletionService.UpdateAllCourseCompletions(); err != nil {
		logging.Errorf("CourseCompletionWorker: Failed to update course completions: %v", err)
		return
	}

	logging.Debug("CourseCompletionWorker: Completed course completion update cycle")
}
