package handlers

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/logging"
	openapi "phishsheriff/common/openapi/generated-server/go"
)

// TimelineResponse is a wrapper to ensure timeline is always serialized as an array
type TimelineResponse struct {
	Timeline  []openapi.EventLogsTimelineGet200ResponseTimelineInner `json:"timeline"`
	GroupBy   string                                                 `json:"groupBy"`
	TimeRange openapi.EventLogsTimelineGet200ResponseTimeRange       `json:"timeRange"`
	Summary   openapi.EventLogsTimelineGet200ResponseSummary         `json:"summary"`
}

// MarshalJSON ensures timeline is always serialized as an array, never null
func (tr TimelineResponse) MarshalJSON() ([]byte, error) {
	// Ensure timeline is never nil
	if tr.Timeline == nil {
		tr.Timeline = []openapi.EventLogsTimelineGet200ResponseTimelineInner{}
	}

	// Create a map to ensure proper serialization
	response := map[string]interface{}{
		"timeline":  tr.Timeline,
		"groupBy":   tr.GroupBy,
		"timeRange": tr.TimeRange,
		"summary":   tr.Summary,
	}

	return json.Marshal(response)
}

// EventLogsGet - Get event logs with filtering and pagination
func (s *DefaultAPIService) EventLogsGet(ctx context.Context, tenantId string, startTime time.Time, endTime time.Time, eventType string, employeeId string, emailTemplateId string, simulationProfileId string, employeeGroupId string, limit int32, offset int32, sortBy string, sortOrder string) (openapi.ImplResponse, error) {
	return openapi.Response(http.StatusNotImplemented, openapi.ModelError{
		Message: "Email event log functionality is disabled because the email_event_logs table is not available.",
		Code:    http.StatusNotImplemented,
	}), nil
}

// EventLogsStatsGet - Get event log statistics
func (s *DefaultAPIService) EventLogsStatsGet(ctx context.Context, tenantId string, startTime time.Time, endTime time.Time) (openapi.ImplResponse, error) {
	return openapi.Response(http.StatusNotImplemented, openapi.ModelError{
		Message: "Email event log statistics are disabled because the email_event_logs table is not available.",
		Code:    http.StatusNotImplemented,
	}), nil
}

// EventLogsTimelineGet - Get event log timeline
func (s *DefaultAPIService) EventLogsTimelineGet(ctx context.Context, tenantId string, startTime time.Time, endTime time.Time, groupBy string) (openapi.ImplResponse, error) {
	return openapi.Response(http.StatusNotImplemented, openapi.ModelError{
		Message: "Email event log timeline data is disabled because the email_event_logs table is not available.",
		Code:    http.StatusNotImplemented,
	}), nil
}

// EventLogsIdGet - Get specific event log by ID
func (s *DefaultAPIService) EventLogsIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	return openapi.Response(http.StatusNotImplemented, openapi.ModelError{
		Message: "Email event log records cannot be retrieved because the email_event_logs table is not available.",
		Code:    http.StatusNotImplemented,
	}), nil
}

// groupEventsByTime groups events by the specified time period
func (s *DefaultAPIService) groupEventsByTime(events []*db.EmailEventLogData, groupBy string) []openapi.EventLogsTimelineGet200ResponseTimelineInner {
	groups := make(map[string]map[string]int32)

	for _, event := range events {
		var timeKey string

		switch groupBy {
		case "hour":
			timeKey = event.Timestamp.Format("2006-01-02 15:00")
		case "day":
			timeKey = event.Timestamp.Format("2006-01-02")
		case "week":
			year, week := event.Timestamp.ISOWeek()
			timeKey = fmt.Sprintf("%d-W%02d", year, week)
		case "month":
			timeKey = event.Timestamp.Format("2006-01")
		default:
			timeKey = event.Timestamp.Format("2006-01-02")
		}

		if groups[timeKey] == nil {
			groups[timeKey] = make(map[string]int32)
		}
		groups[timeKey][event.EventType]++
	}

	// Convert to array format for frontend consumption
	var timeline []openapi.EventLogsTimelineGet200ResponseTimelineInner
	for timeKey, eventCounts := range groups {
		totalEvents := int32(0)
		for _, count := range eventCounts {
			totalEvents += count
		}

		entry := openapi.EventLogsTimelineGet200ResponseTimelineInner{
			Time: timeKey,
			EventCounts: openapi.EventLogsTimelineGet200ResponseTimelineInnerEventCounts{
				EmailScheduled: eventCounts["Email Scheduled"],
				EmailSent:      eventCounts["Email Sent"],
				Open:           eventCounts["Open"],
				Clicked:        eventCounts["Clicked"],
				DataSubmitted:  eventCounts["Data Submitted"],
			},
			TotalEvents: totalEvents,
		}
		timeline = append(timeline, entry)
	}

	return timeline
}

// getTemplateName retrieves the template name from the database by template ID
func (s *DefaultAPIService) getTemplateName(ctx context.Context, templateID, tenantID string) string {

	// Set up filters to find template by ID and tenant
	filters := map[string]interface{}{
		"id":       templateID,
		"tenantId": tenantID,
	}

	// Get template data
	template, err := db.GetEmailTemplateDao().GetDataOne(s.DB, &tenantID, filters)
	if err != nil {
		logging.Errorf("Failed to get template name for ID %s: %v", templateID, err)
		return templateID // Fallback to ID if name not found
	}

	// Return template name if available, otherwise fallback to ID
	if template != nil && template.Name != "" {
		return template.Name
	}

	return templateID
}

// getEmployeeName retrieves the employee name from the database by employee ID
func (s *DefaultAPIService) getEmployeeName(ctx context.Context, employeeID, tenantID string) string {
	// Get employee data
	employee, err := db.GetEmployeeByID(s.DB, employeeID)
	if err != nil {
		logging.Errorf("Failed to get employee name for ID %s: %v", employeeID, err)
		return employeeID // Fallback to ID if name not found
	}

	// Return employee name if available, otherwise fallback to ID
	if employee != nil && employee.Name != "" {
		return employee.Name
	}

	return employeeID
}
