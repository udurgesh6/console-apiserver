package handlers

import (
	"context"
	"errors"
	"net/http"
	"time"

	"phishsheriff/common/middleware"
	openapi "phishsheriff/common/openapi/generated-server/go"
	"phishsheriff/console-apiserver/services"
)

// QueryReportsPost - Query reports (Legacy endpoint)
func (s *DefaultAPIService) QueryReportsPost(ctx context.Context, queryReportsPostRequest openapi.QueryReportsPostRequest) (openapi.ImplResponse, error) {
	// Legacy endpoint - redirect to new reporting functionality
	// For backward compatibility, we'll return a basic report structure

	// Get tenant ID from context (you may need to implement this based on your auth middleware)
	tenantId := "default-tenant" // This should come from JWT token or context

	// Create a basic report query for the last 30 days
	endDate := time.Now()
	startDate := endDate.AddDate(0, 0, -30)

	query := services.ReportQuery{
		TenantId:  tenantId,
		StartDate: startDate,
		EndDate:   endDate,
	}

	report, err := services.GenerateReport(s.DB, query)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Convert to new OpenAPI response format
	openapiReport := openapi.ReportsGeneratePost200Response{
		TenantId:       report.TenantId,
		StartDate:      int64(startDate.Unix()),
		EndDate:        int64(endDate.Unix()),
		TotalEvents:    int32(report.TotalEvents),
		TotalSent:      int32(report.TotalSent),
		TotalOpened:    int32(report.TotalOpened),
		TotalClicked:   int32(report.TotalClicked),
		TotalSubmitted: int32(report.TotalSubmitted),
		OpenRate:       float32(report.OpenRate),
		ClickRate:      float32(report.ClickRate),
		SubmitRate:     float32(report.SubmitRate),
	}

	return openapi.Response(http.StatusOK, []openapi.ReportsGeneratePost200Response{openapiReport}), nil
}

// ReportsGeneratePost - Generate comprehensive report
func (s *DefaultAPIService) ReportsGeneratePost(ctx context.Context, reportsGeneratePostRequest openapi.ReportsGeneratePostRequest) (openapi.ImplResponse, error) {
	// Get tenant ID from context (you may need to implement this based on your auth middleware)
	tenantId := reportsGeneratePostRequest.TenantId
	if tenantId == "" {
		tenantId = "default-tenant" // This should come from JWT token or context
	}

	// Parse dates from the request
	var startDate, endDate time.Time

	if reportsGeneratePostRequest.StartDate != 0 {
		startDate = time.Unix(reportsGeneratePostRequest.StartDate, 0)
	} else {
		startDate = time.Now().AddDate(0, 0, -30) // Default to last 30 days
	}

	if reportsGeneratePostRequest.EndDate != 0 {
		endDate = time.Unix(reportsGeneratePostRequest.EndDate, 0)
	} else {
		endDate = time.Now() // Default to now
	}

	query := services.ReportQuery{
		TenantId:   tenantId,
		StartDate:  startDate,
		EndDate:    endDate,
		EmployeeId: reportsGeneratePostRequest.EmployeeId,
		EventId:    reportsGeneratePostRequest.EventId,
		TemplateId: reportsGeneratePostRequest.TemplateId,
	}

	report, err := services.GenerateReport(s.DB, query)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Convert to OpenAPI response format
	openapiReport := openapi.ReportsGeneratePost200Response{
		TenantId:       report.TenantId,
		StartDate:      int64(startDate.Unix()),
		EndDate:        int64(endDate.Unix()),
		TotalEvents:    int32(report.TotalEvents),
		TotalSent:      int32(report.TotalSent),
		TotalOpened:    int32(report.TotalOpened),
		TotalClicked:   int32(report.TotalClicked),
		TotalSubmitted: int32(report.TotalSubmitted),
		OpenRate:       float32(report.OpenRate),
		ClickRate:      float32(report.ClickRate),
		SubmitRate:     float32(report.SubmitRate),
	}

	return openapi.Response(http.StatusOK, openapiReport), nil
}

// ReportsQuickStatsGet - Get quick statistics
func (s *DefaultAPIService) ReportsQuickStatsGet(ctx context.Context, tenantId string) (openapi.ImplResponse, error) {
	if tenantId == "" {
		return openapi.Response(http.StatusBadRequest, nil), errors.New("tenantId is required")
	}

	// Get quick stats for the last 30 days
	endDate := time.Now()
	startDate := endDate.AddDate(0, 0, -30)

	query := services.ReportQuery{
		TenantId:  tenantId,
		StartDate: startDate,
		EndDate:   endDate,
	}

	report, err := services.GenerateReport(s.DB, query)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Convert to OpenAPI response format
	openapiReport := openapi.ReportsGeneratePost200Response{
		TenantId:       report.TenantId,
		StartDate:      int64(startDate.Unix()),
		EndDate:        int64(endDate.Unix()),
		TotalEvents:    int32(report.TotalEvents),
		TotalSent:      int32(report.TotalSent),
		TotalOpened:    int32(report.TotalOpened),
		TotalClicked:   int32(report.TotalClicked),
		TotalSubmitted: int32(report.TotalSubmitted),
		OpenRate:       float32(report.OpenRate),
		ClickRate:      float32(report.ClickRate),
		SubmitRate:     float32(report.SubmitRate),
	}

	return openapi.Response(http.StatusOK, openapiReport), nil
}

// ReportEmployeesRiskMetricsGet - Get employee risk metrics time series data
func (s *DefaultAPIService) ReportEmployeesRiskMetricsGet(ctx context.Context, startDate int64, endDate int64, resolution string) (openapi.ImplResponse, error) {
	// Get tenant ID from context (you may need to implement this based on your auth middleware)
	_, tenantId, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to get tenant ID from context",
			Code:    500,
		}), err
	}

	// Parse dates from parameters
	var startTime, endTime time.Time

	// Ignore startDate and endDate, use only resolution to determine time range and interval
	switch resolution {
	case "hour":
		// Last 24 hours, interval: 1 hour
		endTime = time.Now()
		startTime = endTime.Add(-24 * time.Hour)
	case "day":
		// Last 7 days, interval: 1 day
		endTime = time.Now()
		startTime = endTime.AddDate(0, 0, -7)
	case "week":
		// Last 1 month, interval: 1 week
		endTime = time.Now()
		startTime = endTime.AddDate(0, -1, 0)
	case "month":
		// Last 1 year, interval: 1 month
		endTime = time.Now()
		startTime = endTime.AddDate(-1, 0, 0)
	default:
		// Default to last 7 days, interval: 1 day
		endTime = time.Now()
		startTime = endTime.AddDate(0, 0, -7)
		resolution = "day"
	}

	// Generate time series data
	timeSeriesData, err := services.GenerateRiskMetricsTimeSeries(s.DB, tenantId, startTime, endTime, resolution)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to generate time series data",
			Code:    500,
		}), err
	}

	return openapi.Response(http.StatusOK, timeSeriesData), nil
}

// EventLogAnalyticsGet - Get comprehensive analytics from email event logs
func (s *DefaultAPIService) EventLogAnalyticsGet(ctx context.Context, tenantId string, startDate int64, endDate int64) (openapi.ImplResponse, error) {
	if tenantId == "" {
		return openapi.Response(http.StatusBadRequest, nil), errors.New("tenantId is required")
	}

	// Parse dates from parameters
	var startTime, endTime time.Time

	if startDate != 0 {
		startTime = time.Unix(startDate, 0)
	} else {
		startTime = time.Now().AddDate(0, 0, -30) // Default to last 30 days
	}

	if endDate != 0 {
		endTime = time.Unix(endDate, 0)
	} else {
		endTime = time.Now() // Default to now
	}

	query := services.ReportQuery{
		TenantId:  tenantId,
		StartDate: startTime,
		EndDate:   endTime,
	}

	analytics, err := services.GenerateEventLogAnalytics(s.DB, query)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	return openapi.Response(http.StatusOK, analytics), nil
}

// EmployeeRiskScoresGet - Get employee risk scores based on email event logs
func (s *DefaultAPIService) EmployeeRiskScoresGet(ctx context.Context, tenantId string, startDate int64, endDate int64, limit int32) (openapi.ImplResponse, error) {
	if tenantId == "" {
		return openapi.Response(http.StatusBadRequest, nil), errors.New("tenantId is required")
	}

	// Parse dates from parameters
	var startTime, endTime time.Time

	if startDate != 0 {
		startTime = time.Unix(startDate, 0)
	} else {
		startTime = time.Now().AddDate(0, 0, -30) // Default to last 30 days
	}

	if endDate != 0 {
		endTime = time.Unix(endDate, 0)
	} else {
		endTime = time.Now() // Default to now
	}

	query := services.ReportQuery{
		TenantId:  tenantId,
		StartDate: startTime,
		EndDate:   endTime,
	}

	analytics, err := services.GenerateEventLogAnalytics(s.DB, query)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Apply limit if specified
	riskScores := analytics.EmployeeRiskScores
	if limit > 0 && int(limit) < len(riskScores) {
		riskScores = riskScores[:limit]
	}

	return openapi.Response(http.StatusOK, riskScores), nil
}

// EventLogTimeSeriesGet - Get time series data from email event logs
func (s *DefaultAPIService) EventLogTimeSeriesGet(ctx context.Context, tenantId string, startDate int64, endDate int64, resolution string) (openapi.ImplResponse, error) {
	if tenantId == "" {
		return openapi.Response(http.StatusBadRequest, nil), errors.New("tenantId is required")
	}

	// Parse dates from parameters
	var startTime, endTime time.Time

	if startDate != 0 {
		startTime = time.Unix(startDate, 0)
	} else {
		startTime = time.Now().AddDate(0, 0, -30) // Default to last 30 days
	}

	if endDate != 0 {
		endTime = time.Unix(endDate, 0)
	} else {
		endTime = time.Now() // Default to now
	}

	// Validate resolution
	if resolution == "" {
		resolution = "day" // Default resolution
	}

	query := services.ReportQuery{
		TenantId:  tenantId,
		StartDate: startTime,
		EndDate:   endTime,
	}

	analytics, err := services.GenerateEventLogAnalytics(s.DB, query)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	return openapi.Response(http.StatusOK, analytics.TimeSeriesData), nil
}

// EventLogTrendsGet - Get event trends from email event logs
func (s *DefaultAPIService) EventLogTrendsGet(ctx context.Context, tenantId string, startDate int64, endDate int64) (openapi.ImplResponse, error) {
	if tenantId == "" {
		return openapi.Response(http.StatusBadRequest, nil), errors.New("tenantId is required")
	}

	// Parse dates from parameters
	var startTime, endTime time.Time

	if startDate != 0 {
		startTime = time.Unix(startDate, 0)
	} else {
		startTime = time.Now().AddDate(0, 0, -30) // Default to last 30 days
	}

	if endDate != 0 {
		endTime = time.Unix(endDate, 0)
	} else {
		endTime = time.Now() // Default to now
	}

	query := services.ReportQuery{
		TenantId:  tenantId,
		StartDate: startTime,
		EndDate:   endTime,
	}

	analytics, err := services.GenerateEventLogAnalytics(s.DB, query)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	return openapi.Response(http.StatusOK, analytics.EventTrends), nil
}
