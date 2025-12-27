package services

import (
	"fmt"

	"gorm.io/gorm"
)

type AwarenessProgressService struct {
	db *gorm.DB
}

func NewAwarenessProgressService(db *gorm.DB) *AwarenessProgressService {
	return &AwarenessProgressService{
		db: db,
	}
}

// ProgressSummary represents the summary statistics for course progress
type ProgressSummary struct {
	TotalAssigned   int `json:"totalAssigned"`
	TotalInProgress int `json:"totalInProgress"`
	TotalNotStarted int `json:"totalNotStarted"`
	TotalCompleted  int `json:"totalCompleted"`
}

// GetProgressSummary returns summary statistics for course progress
// Uses the status column from employee_assigned_courses which is maintained by course_completion_processor
func (s *AwarenessProgressService) GetProgressSummary(tenantID string) (*ProgressSummary, error) {
	var summary ProgressSummary

	// Get total assigned employees (employees who have at least one course assigned) for the tenant
	var totalAssigned int64
	err := s.db.Raw(`
		SELECT COUNT(DISTINCT employee_id)
		FROM employee_assigned_courses 
		WHERE tenant_id = ? AND deleted_at IS NULL
	`, tenantID).Scan(&totalAssigned).Error
	if err != nil {
		return nil, fmt.Errorf("failed to count assigned employees: %w", err)
	}
	summary.TotalAssigned = int(totalAssigned)

	// Get all status counts in a single query
	type StatusCount struct {
		EmployeeLearningStatus string
		EmployeeCount          int
	}

	var statusCounts []StatusCount
	err = s.db.Raw(`
		WITH employee_course_summary AS (
			SELECT
				tenant_id,
				employee_id,
				COUNT(*) AS total_courses,
				COUNT(*) FILTER (WHERE status = 'completed') AS completed_courses,
				COUNT(*) FILTER (WHERE episodes_completed > 0) AS started_courses
			FROM employee_assigned_courses
			WHERE tenant_id = ? AND deleted_at IS NULL
			GROUP BY tenant_id, employee_id
		)
		SELECT
			CASE
				WHEN completed_courses = total_courses
					 AND total_courses > 0
					THEN 'completed'
				WHEN started_courses > 0
					THEN 'in_progress'
				ELSE 'not_started'
			END AS employee_learning_status,
			COUNT(*) AS employee_count
		FROM employee_course_summary
		GROUP BY employee_learning_status
		ORDER BY employee_learning_status
	`, tenantID).Scan(&statusCounts).Error
	if err != nil {
		return nil, fmt.Errorf("failed to get status counts: %w", err)
	}

	// Initialize counts to 0
	summary.TotalCompleted = 0
	summary.TotalInProgress = 0
	summary.TotalNotStarted = 0

	// Parse results
	for _, sc := range statusCounts {
		switch sc.EmployeeLearningStatus {
		case "completed":
			summary.TotalCompleted = sc.EmployeeCount
		case "in_progress":
			summary.TotalInProgress = sc.EmployeeCount
		case "not_started":
			summary.TotalNotStarted = sc.EmployeeCount
		}
	}

	return &summary, nil
}
