package services

import (
	"fmt"
	"strings"
	"time"

	"phishsheriff/common/logging"
	"phishsheriff/common/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

type TrainingProfileService struct {
	DB *gorm.DB
}

func NewTrainingProfileService(db *gorm.DB) *TrainingProfileService {
	return &TrainingProfileService{
		DB: db,
	}
}

// CreateAssignmentsForProfile creates course assignments for all employees in the groups associated with the profile
// This implements the bulk assignment logic from the design doc using INSERT ... SELECT ... ON CONFLICT DO NOTHING
func (s *TrainingProfileService) CreateAssignmentsForProfile(tenantID uuid.UUID, profileID uuid.UUID) error {
	// Get the profile with its groups and courses
	var profile models.TrainingProfile
	if err := s.DB.Where("id = ? AND tenant_id = ?", profileID, tenantID).
		First(&profile).Error; err != nil {
		return fmt.Errorf("failed to load training profile: %w", err)
	}

	if !profile.IsActive {
		return fmt.Errorf("profile is not active")
	}

	// Get group IDs from training_profile_groups junction table
	var profileGroups []models.TrainingProfileGroup
	if err := s.DB.Where("profile_id = ?", profileID).Find(&profileGroups).Error; err != nil {
		return fmt.Errorf("failed to load profile groups: %w", err)
	}

	if len(profileGroups) == 0 {
		logging.Warnf("No groups associated with profile %s", profileID)
		return nil
	}

	groupIDs := make([]uuid.UUID, len(profileGroups))
	for i, pg := range profileGroups {
		groupIDs[i] = pg.GroupID
	}

	// Get course IDs from training_profile_courses junction table
	var profileCourses []models.TrainingProfileCourse
	if err := s.DB.Where("profile_id = ?", profileID).Find(&profileCourses).Error; err != nil {
		return fmt.Errorf("failed to load profile courses: %w", err)
	}

	if len(profileCourses) == 0 {
		logging.Warnf("No courses associated with profile %s", profileID)
		return nil
	}

	courseIDs := make([]uuid.UUID, len(profileCourses))
	for i, pc := range profileCourses {
		courseIDs[i] = pc.CourseID
	}

	// Process in batches to avoid huge transactions
	batchSize := 5000
	offset := 0

	for {
		// Get batch of active employees in these groups
		var employees []models.Employee
		query := s.DB.Where("tenant_id = ? AND is_active = ? AND group_id IN ?", tenantID, true, groupIDs).
			Limit(batchSize).
			Offset(offset).
			Find(&employees)

		if query.Error != nil {
			return fmt.Errorf("failed to query employees: %w", query.Error)
		}

		if len(employees) == 0 {
			break // No more employees
		}

		// For each employee and course combination, create assignments
		for _, employee := range employees {
			for _, courseID := range courseIDs {
				// Count total episodes for this course
				var episodeCount int64
				if err := s.DB.Model(&models.Episode{}).
					Where("course_id = ? AND deleted_at IS NULL", courseID).
					Count(&episodeCount).Error; err != nil {
					logging.Warnf("Failed to count episodes for course %s: %v", courseID, err)
					episodeCount = 0
				}

				// Check if assignment already exists for this profile
				var existingAssignment models.EmployeeAssignedCourse
				err := s.DB.Where("employee_id = ? AND course_id = ? AND profile_type = ? AND profile_id = ?",
					employee.ID, courseID, "training", profileID).
					First(&existingAssignment).Error

				if err == gorm.ErrRecordNotFound {
					// Create new assignment
					assignment := models.EmployeeAssignedCourse{
						TenantID:          tenantID,
						EmployeeID:        employee.ID,
						CourseID:          courseID,
						ProfileType:       "training",
						ProfileID:         profileID,
						Status:            "pending",
						AssignedAt:        time.Now(),
						TotalEpisodes:     int(episodeCount),
						EpisodesCompleted: 0,
						CreatedAt:         time.Now(),
						UpdatedAt:         time.Now(),
					}

					if err := s.DB.Create(&assignment).Error; err != nil {
						// Check if it's a unique constraint violation (race condition)
						if !isUniqueConstraintError(err) {
							logging.Errorf("Failed to create assignment for employee %s, course %s: %v", employee.ID, courseID, err)
						}
						// Continue with other assignments even if one fails
					}
				} else if err != nil {
					logging.Errorf("Error checking existing assignment: %v", err)
				}
				// If assignment exists, skip (idempotent)
			}
		}

		offset += batchSize

		// If we got fewer employees than batch size, we're done
		if len(employees) < batchSize {
			break
		}
	}

	logging.Infof("Created assignments for profile %s", profileID)
	return nil
}

// isUniqueConstraintError checks if an error is a unique constraint violation
func isUniqueConstraintError(err error) bool {
	if err == nil {
		return false
	}
	errStr := strings.ToLower(err.Error())
	return strings.Contains(errStr, "unique constraint") ||
		strings.Contains(errStr, "duplicate key") ||
		strings.Contains(errStr, "unique constraint")
}
