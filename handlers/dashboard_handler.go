package handlers

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	"phishsheriff/common/middleware"
	"phishsheriff/common/models"
	openapi "phishsheriff/common/openapi/generated-server/go"

	"github.com/google/uuid"
)

// DashboardSummaryGet - Get dashboard summary statistics
func (s *DefaultAPIService) DashboardSummaryGet(ctx context.Context, startDate int64, endDate int64, limit int32) (openapi.ImplResponse, error) {
	// Authenticate the request
	_, tenantId, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Set default date range if not provided (last 30 days)
	var startTime, endTime time.Time
	if startDate == 0 {
		startTime = time.Now().AddDate(0, 0, -30)
	} else {
		startTime = time.Unix(startDate, 0)
	}

	if endDate == 0 {
		endTime = time.Now()
	} else {
		endTime = time.Unix(endDate, 0)
	}

	logging.Debugf("DashboardSummaryGet: tenantId=%s start=%v end=%v limit=%d", tenantId, startTime, endTime, limit)

	// Set default limit if not provided
	if limit == 0 {
		limit = 10
	}

	// Optimize: Get total employees count using COUNT query instead of fetching all
	tenantUUID, err := uuid.Parse(tenantId)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), err
	}
	
	var totalEmployees int64
	err = s.DB.Model(&models.Employee{}).
		Where("tenant_id = ? AND deleted_at IS NULL", tenantUUID).
		Count(&totalEmployees).Error
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: fmt.Sprintf("Failed to fetch employee count: %v", err),
			Code:    500,
		}), err
	}

	// Get simulation profiles data
	simulationProfiles, err := db.GetSimulationProfileDao().GetDataMany(s.DB, &tenantId, nil)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: fmt.Sprintf("Failed to fetch simulation profiles: %v", err),
			Code:    500,
		}), err
	}
	totalSimulationsProfiles := int32(len(simulationProfiles))

	// Get active simulation profiles
	activeSimulationProfiles, err := db.GetSimulationProfileDao().GetDataMany(s.DB, &tenantId, map[string]interface{}{
		"isActive": true,
	})
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: fmt.Sprintf("Failed to fetch active simulation profiles: %v", err),
			Code:    500,
		}), err
	}
	totalActiveSimulationsProfiles := int32(len(activeSimulationProfiles))

	// Email event log based metrics are disabled because the email_event_logs
	// table is not available in this deployment.
	var totalSimulations, totalOpened, totalClicked, totalSubmitted, totalIgnored, totalScheduled int32
	/*
		// Get event logs using the event logger
		eventLogger := eventlogging.NewEventLogger(s.DB)
		events, err := eventLogger.GetEventsByTimeRange(ctx, tenantId, startTime, endTime, nil)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
				Message: fmt.Sprintf("Failed to fetch event logs: %v", err),
				Code:    500,
			}), err
		}

		logging.Debugf("DashboardSummaryGet: retrieved %d event logs", len(events))

		// Calculate statistics from event logs
		var emailSentEvents, openEvents, clickEvents, submitEvents, scheduledEvents []*db.EmailEventLogData

		// Group events by type
		for _, event := range events {
			switch event.EventType {
			case db.EventTypeEmailScheduled:
				scheduledEvents = append(scheduledEvents, event)
			case db.EventTypeEmailSent:
				emailSentEvents = append(emailSentEvents, event)
			case db.EventTypeOpen:
				openEvents = append(openEvents, event)
			case db.EventTypeClicked:
				clickEvents = append(clickEvents, event)
			case db.EventTypeDataSubmitted:
				submitEvents = append(submitEvents, event)
			}
		}

		// Count unique simulations (emails sent) and scheduled
		totalSimulations = int32(len(emailSentEvents))
		totalScheduled = int32(len(scheduledEvents))
		logging.Debugf("DashboardSummaryGet: scheduled=%d sent=%d", totalScheduled, totalSimulations)

		// Count unique employees who opened emails
		uniqueOpened := make(map[string]bool)
		for _, event := range openEvents {
			uniqueOpened[event.EmployeeId] = true
		}
		totalOpened = int32(len(uniqueOpened))
		logging.Debugf("DashboardSummaryGet: uniqueOpened=%d", totalOpened)

		// Count unique employees who clicked
		uniqueClicked := make(map[string]bool)
		for _, event := range clickEvents {
			uniqueClicked[event.EmployeeId] = true
		}
		totalClicked = int32(len(uniqueClicked))
		logging.Debugf("DashboardSummaryGet: uniqueClicked=%d", totalClicked)

		// Count unique employees who submitted data
		uniqueSubmitted := make(map[string]bool)
		for _, event := range submitEvents {
			uniqueSubmitted[event.EmployeeId] = true
		}
		totalSubmitted = int32(len(uniqueSubmitted))
		logging.Debugf("DashboardSummaryGet: uniqueSubmitted=%d", totalSubmitted)

		// Count employees who received emails but didn't interact
		emailRecipients := make(map[string]bool)
		for _, event := range emailSentEvents {
			emailRecipients[event.EmployeeId] = true
		}

		// Count ignored (received email but no interaction)
		for employeeId := range emailRecipients {
			if !uniqueOpened[employeeId] && !uniqueClicked[employeeId] && !uniqueSubmitted[employeeId] {
				totalIgnored++
			}
		}
		logging.Debugf("DashboardSummaryGet: ignored=%d", totalIgnored)
	*/

	// Optimize: Determine employee risk levels using aggregated COUNT queries
	var highRisk, mediumRisk, lowRisk, secure int64
	
	// Count high risk (75-100)
	err = s.DB.Model(&models.Employee{}).
		Where("tenant_id = ? AND risk_score >= 75 AND risk_score <= 100 AND deleted_at IS NULL", tenantUUID).
		Count(&highRisk).Error
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: fmt.Sprintf("Failed to fetch high risk employees: %v", err),
			Code:    500,
		}), err
	}
	
	// Count medium risk (50-74)
	err = s.DB.Model(&models.Employee{}).
		Where("tenant_id = ? AND risk_score >= 50 AND risk_score < 75 AND deleted_at IS NULL", tenantUUID).
		Count(&mediumRisk).Error
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: fmt.Sprintf("Failed to fetch medium risk employees: %v", err),
			Code:    500,
		}), err
	}
	
	// Count low risk (25-49)
	err = s.DB.Model(&models.Employee{}).
		Where("tenant_id = ? AND risk_score >= 25 AND risk_score < 50 AND deleted_at IS NULL", tenantUUID).
		Count(&lowRisk).Error
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: fmt.Sprintf("Failed to fetch low risk employees: %v", err),
			Code:    500,
		}), err
	}
	
	// Count secure (0-24)
	err = s.DB.Model(&models.Employee{}).
		Where("tenant_id = ? AND risk_score >= 0 AND risk_score < 25 AND deleted_at IS NULL", tenantUUID).
		Count(&secure).Error
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: fmt.Sprintf("Failed to fetch secure employees: %v", err),
			Code:    500,
		}), err
	}

	// Calculate simulation success rate (percentage of employees who engaged)
	var simulationSuccessRate float32
	if totalSimulations > 0 {
		successfulEvents := totalOpened + totalClicked + totalSubmitted
		simulationSuccessRate = float32(successfulEvents) / float32(totalSimulations) * 100
		simulationSuccessRate = float32(math.Round(float64(simulationSuccessRate)*100) / 100)
	}

	// Calculate rates
	var openRate, clickRate, submitRate, ignoredRate float32
	if totalSimulations > 0 {
		openRate = float32(totalOpened) / float32(totalSimulations) * 100
		clickRate = float32(totalClicked) / float32(totalSimulations) * 100
		submitRate = float32(totalSubmitted) / float32(totalSimulations) * 100
		ignoredRate = float32(totalIgnored) / float32(totalSimulations) * 100
	}

	// Round rates to 2 decimal places
	openRate = float32(math.Round(float64(openRate)*100) / 100)
	clickRate = float32(math.Round(float64(clickRate)*100) / 100)
	submitRate = float32(math.Round(float64(submitRate)*100) / 100)
	ignoredRate = float32(math.Round(float64(ignoredRate)*100) / 100)
	logging.Debugf("DashboardSummaryGet: rates open=%.2f click=%.2f submit=%.2f ignored=%.2f success=%.2f", openRate, clickRate, submitRate, ignoredRate, simulationSuccessRate)

	// Build response
	response := openapi.DashboardSummaryGet200Response{
		StartDate:                      startTime.Unix(),
		EndDate:                        endTime.Unix(),
		TotalEmployees:                 int32(totalEmployees),
		TotalSimulations:               totalSimulations,
		TotalScheduled:                 totalScheduled,
		TotalSimulationsProfiles:       totalSimulationsProfiles,
		TotalActiveSimulationsProfiles: totalActiveSimulationsProfiles,
		SimulationSuccessRate:          simulationSuccessRate,
		TotalOpened:                    totalOpened,
		TotalClicked:                   totalClicked,
		TotalSubmitted:                 totalSubmitted,
		TotalIgnored:                   totalIgnored,
		OpenRate:                       openRate,
		ClickRate:                      clickRate,
		SubmitRate:                     submitRate,
		IgnoredRate:                    ignoredRate,
		RiskMetrics: openapi.DashboardSummaryGet200ResponseRiskMetrics{
			HighRiskEmployees:   int32(highRisk),
			MediumRiskEmployees: int32(mediumRisk),
			LowRiskEmployees:    int32(lowRisk),
			SecureEmployees:     int32(secure),
		},
	}

	return openapi.Response(http.StatusOK, response), nil
}
