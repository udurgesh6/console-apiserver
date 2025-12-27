package services

import (
	"fmt"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CourseCompletionService handles updating course completion status based on episode progress
type CourseCompletionService struct {
	db *gorm.DB
}

// NewCourseCompletionService creates a new course completion service
func NewCourseCompletionService(db *gorm.DB) *CourseCompletionService {
	return &CourseCompletionService{
		db: db,
	}
}

// UpdateAllCourseCompletions updates course completion status for all employee-course assignments
// based on their episode progress
func (s *CourseCompletionService) UpdateAllCourseCompletions() error {
	logging.Debug("CourseCompletionService: Starting to update all course completions")

	// Get all employee-course assignments (query directly from DB to get all)
	var assignments []models.EmployeeAssignedCourse
	err := s.db.Find(&assignments).Error
	if err != nil {
		return fmt.Errorf("failed to get employee course assignments: %w", err)
	}

	if len(assignments) == 0 {
		logging.Debug("CourseCompletionService: No assignments found")
		return nil
	}

	logging.Debugf("CourseCompletionService: Found %d assignments to process", len(assignments))

	// Group assignments by employee_id and course_id to avoid duplicate processing
	// Use a map with employee_id:course_id as key
	type assignmentKey struct {
		EmployeeID uuid.UUID
		CourseID   uuid.UUID
	}
	processed := make(map[assignmentKey]bool)
	updatedCount := 0
	errorCount := 0

	for _, assignment := range assignments {
		key := assignmentKey{
			EmployeeID: assignment.EmployeeID,
			CourseID:   assignment.CourseID,
		}

		// Skip if we've already processed this employee-course combination
		if processed[key] {
			continue
		}
		processed[key] = true

		// Update completion status for this employee-course combination
		if err := s.updateCourseCompletion(assignment.EmployeeID, assignment.CourseID, assignment.TenantID); err != nil {
			logging.Errorf("CourseCompletionService: Failed to update completion for employee %s, course %s: %v",
				assignment.EmployeeID, assignment.CourseID, err)
			errorCount++
			continue
		}
		updatedCount++
	}

	logging.Infof("CourseCompletionService: Completed updating course completions. Updated: %d, Errors: %d",
		updatedCount, errorCount)

	return nil
}

// updateCourseCompletion updates the course completion status for a specific employee-course combination
func (s *CourseCompletionService) updateCourseCompletion(employeeID, courseID, tenantID uuid.UUID) error {
	// Get total number of episodes for this course
	episodeRepo := db.NewEpisodeRepository(s.db)
	totalEpisodes, err := episodeRepo.Count(courseID)
	if err != nil {
		return fmt.Errorf("failed to count episodes: %w", err)
	}

	// Count completed episodes (Status = EpisodeStatusCompleted = 2)
	var completedEpisodesCount int64
	err = s.db.Model(&models.EmployeeEpisodeProgress{}).
		Where("employee_id = ? AND course_id = ? AND status = ?",
			employeeID, courseID, models.EpisodeStatusCompleted).
		Count(&completedEpisodesCount).Error

	if err != nil {
		return fmt.Errorf("failed to count completed episodes: %w", err)
	}

	// Get all assignments for this employee-course combination (there may be multiple with different profiles)
	var assignments []models.EmployeeAssignedCourse
	err = s.db.Where("employee_id = ? AND course_id = ?", employeeID, courseID).
		Find(&assignments).Error
	if err != nil {
		return fmt.Errorf("failed to get assignments: %w", err)
	}

	if len(assignments) == 0 {
		// No assignment found - this shouldn't happen in normal flow, but skip silently
		logging.Warnf("CourseCompletionService: No assignment found for employee %s, course %s",
			employeeID, courseID)
		return nil
	}

	// Update all assignments with matching employee_id and course_id
	now := time.Now()
	updates := map[string]interface{}{
		"episodes_completed": int(completedEpisodesCount),
		"updated_at":         now,
	}

	// Determine status based on completion
	episodesCompletedInt := int(completedEpisodesCount)
	totalEpisodesInt := int(totalEpisodes)

	if episodesCompletedInt >= totalEpisodesInt && totalEpisodesInt > 0 {
		updates["status"] = "completed"
		// Set completed_at if course is now completed and it wasn't already completed
		updates["completed_at"] = gorm.Expr("CASE WHEN status != 'completed' THEN ? ELSE completed_at END", now)
	} else if episodesCompletedInt > 0 {
		// Some episodes completed but not all - set to in_progress if currently pending
		updates["status"] = gorm.Expr("CASE WHEN status = 'pending' THEN 'in_progress' ELSE status END")
	}

	// Update all assignments for this employee-course
	err = s.db.Model(&models.EmployeeAssignedCourse{}).
		Where("employee_id = ? AND course_id = ?", employeeID, courseID).
		Updates(updates).Error

	if err != nil {
		return fmt.Errorf("failed to update assignments: %w", err)
	}

	logging.Debugf("CourseCompletionService: Updated completion for employee %s, course %s: %d/%d episodes completed",
		employeeID, courseID, episodesCompletedInt, totalEpisodesInt)

	return nil
}

// UpdateCourseCompletionForEmployee updates course completion status for all courses assigned to an employee
func (s *CourseCompletionService) UpdateCourseCompletionForEmployee(employeeID uuid.UUID) error {
	employeeCourseRepo := db.NewEmployeeCourseRepository(s.db)
	assignments, err := employeeCourseRepo.GetByEmployee(employeeID)
	if err != nil {
		return fmt.Errorf("failed to get assignments: %w", err)
	}

	// Group by course_id to avoid duplicate processing
	courseMap := make(map[uuid.UUID]uuid.UUID) // course_id -> tenant_id
	for _, assignment := range assignments {
		courseMap[assignment.CourseID] = assignment.TenantID
	}

	for courseID, tenantID := range courseMap {
		if err := s.updateCourseCompletion(employeeID, courseID, tenantID); err != nil {
			logging.Errorf("CourseCompletionService: Failed to update completion for employee %s, course %s: %v",
				employeeID, courseID, err)
			// Continue processing other courses
		}
	}

	return nil
}

// UpdateCourseCompletionForCourse updates course completion status for all employees assigned to a course
func (s *CourseCompletionService) UpdateCourseCompletionForCourse(courseID uuid.UUID) error {
	employeeCourseRepo := db.NewEmployeeCourseRepository(s.db)
	assignments, err := employeeCourseRepo.GetByCourse(courseID)
	if err != nil {
		return fmt.Errorf("failed to get assignments: %w", err)
	}

	// Group by employee_id to avoid duplicate processing
	employeeMap := make(map[uuid.UUID]uuid.UUID) // employee_id -> tenant_id
	for _, assignment := range assignments {
		employeeMap[assignment.EmployeeID] = assignment.TenantID
	}

	for employeeID, tenantID := range employeeMap {
		if err := s.updateCourseCompletion(employeeID, courseID, tenantID); err != nil {
			logging.Errorf("CourseCompletionService: Failed to update completion for employee %s, course %s: %v",
				employeeID, courseID, err)
			// Continue processing other employees
		}
	}

	return nil
}
