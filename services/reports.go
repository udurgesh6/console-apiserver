package services

import (
	"fmt"
	"math"
	"time"

	"phishsheriff/common/db"

	"gorm.io/gorm"
)

// ReportQuery represents a report request
type ReportQuery struct {
	TenantId   string    `json:"tenantId"`
	StartDate  time.Time `json:"startDate"`
	EndDate    time.Time `json:"endDate"`
	EmployeeId string    `json:"employeeId,omitempty"`
	EventId    string    `json:"eventId,omitempty"`
	TemplateId string    `json:"templateId,omitempty"`
}

// ReportResponse represents the report data
type ReportResponse struct {
	TenantId       string               `json:"tenantId"`
	Period         string               `json:"period"`
	TotalEvents    int                  `json:"totalEvents"`
	TotalSent      int                  `json:"totalSent"`
	TotalOpened    int                  `json:"totalOpened"`
	TotalClicked   int                  `json:"totalClicked"`
	TotalSubmitted int                  `json:"totalSubmitted"`
	OpenRate       float64              `json:"openRate"`
	ClickRate      float64              `json:"clickRate"`
	SubmitRate     float64              `json:"submitRate"`
	EmployeeStats  []EmployeeEngagement `json:"employeeStats,omitempty"`
	EventStats     []EventEngagement    `json:"eventStats,omitempty"`
	TemplateStats  []TemplateEngagement `json:"templateStats,omitempty"`
}

// EmployeeEngagement represents engagement stats for an employee
type EmployeeEngagement struct {
	EmployeeId    string  `json:"employeeId"`
	EmployeeEmail string  `json:"employeeEmail"`
	EmployeeName  string  `json:"employeeName"`
	TotalEvents   int     `json:"totalEvents"`
	Opened        int     `json:"opened"`
	Clicked       int     `json:"clicked"`
	Submitted     int     `json:"submitted"`
	OpenRate      float64 `json:"openRate"`
	ClickRate     float64 `json:"clickRate"`
	SubmitRate    float64 `json:"submitRate"`
}

// EventEngagement represents engagement stats for an event
type EventEngagement struct {
	EventId       string  `json:"eventId"`
	TemplateName  string  `json:"templateName"`
	EmployeeEmail string  `json:"employeeEmail"`
	SentDate      int64   `json:"sentDate"`
	Opened        int     `json:"opened"`
	Clicked       int     `json:"clicked"`
	Submitted     int     `json:"submitted"`
	OpenRate      float64 `json:"openRate"`
	ClickRate     float64 `json:"clickRate"`
	SubmitRate    float64 `json:"submitRate"`
}

// TemplateEngagement represents engagement stats for a template
type TemplateEngagement struct {
	TemplateId   string  `json:"templateId"`
	TemplateName string  `json:"templateName"`
	TotalEvents  int     `json:"totalEvents"`
	Opened       int     `json:"opened"`
	Clicked      int     `json:"clicked"`
	Submitted    int     `json:"submitted"`
	OpenRate     float64 `json:"openRate"`
	ClickRate    float64 `json:"clickRate"`
	SubmitRate   float64 `json:"submitRate"`
}

// GenerateReport generates a comprehensive report based on the query
func GenerateReport(dbConn *gorm.DB, query ReportQuery) (*ReportResponse, error) {
	// Email event log reporting is disabled because the email_event_logs table
	// is not available. Fall back to the simulation-event-based reporting path.
	return generateReportFromDatabase(dbConn, query)
}

// generateReportFromDatabase is the original database-based report generation
func generateReportFromDatabase(dbConn *gorm.DB, query ReportQuery) (*ReportResponse, error) {
	// Convert dates to Unix timestamps for database queries
	startTimestamp := query.StartDate.Unix()
	endTimestamp := query.EndDate.Unix()

	// Build filters for simulation events
	filters := map[string]interface{}{
		"tenantId": query.TenantId,
	}

	// Get all simulation events for the tenant in the date range
	events, err := db.GetSimulationEventDao().GetDataMany(dbConn, &query.TenantId, filters)
	if err != nil {
		return nil, err
	}

	// Filter events by date range and status
	var filteredEvents []*db.SimulationEventData
	for _, event := range events {
		// Only include sent events within the date range
		if event.Status == "sent" && event.SentDate >= startTimestamp && event.SentDate <= endTimestamp {
			filteredEvents = append(filteredEvents, event)
		}
	}

	// Calculate overall statistics
	report := &ReportResponse{
		TenantId:       query.TenantId,
		Period:         query.StartDate.Format("2006-01-02") + " to " + query.EndDate.Format("2006-01-02"),
		TotalEvents:    len(filteredEvents),
		TotalSent:      len(filteredEvents),
		TotalOpened:    0,
		TotalClicked:   0,
		TotalSubmitted: 0,
	}

	// Calculate engagement metrics
	for _, event := range filteredEvents {
		if event.ActivityTracking.Open > 0 {
			report.TotalOpened++
		}
		if event.ActivityTracking.Click > 0 {
			report.TotalClicked++
		}
		if event.ActivityTracking.Submitted > 0 {
			report.TotalSubmitted++
		}
	}

	// Calculate rates
	if report.TotalSent > 0 {
		report.OpenRate = float64(report.TotalOpened) / float64(report.TotalSent) * 100
		report.ClickRate = float64(report.TotalClicked) / float64(report.TotalSent) * 100
		report.SubmitRate = float64(report.TotalSubmitted) / float64(report.TotalSent) * 100
	}

	// Round rates to 2 decimal places
	report.OpenRate = math.Round(report.OpenRate*100) / 100
	report.ClickRate = math.Round(report.ClickRate*100) / 100
	report.SubmitRate = math.Round(report.SubmitRate*100) / 100

	// Generate employee statistics if requested
	if query.EmployeeId == "" {
		employeeStats, err := generateEmployeeStats(dbConn, filteredEvents, query.TenantId)
		if err != nil {
			return nil, err
		}
		report.EmployeeStats = employeeStats
	}

	// Generate event statistics
	eventStats, err := generateEventStats(dbConn, filteredEvents, query.TenantId)
	if err != nil {
		return nil, err
	}
	report.EventStats = eventStats

	// Generate template statistics
	templateStats, err := generateTemplateStats(dbConn, filteredEvents, query.TenantId)
	if err != nil {
		return nil, err
	}
	report.TemplateStats = templateStats

	return report, nil
}

// generateEmployeeStats generates engagement statistics per employee
func generateEmployeeStats(dbConn *gorm.DB, events []*db.SimulationEventData, tenantId string) ([]EmployeeEngagement, error) {
	employeeMap := make(map[string]*EmployeeEngagement)

	for _, event := range events {
		employeeId := event.TargetEmployeeId

		if _, exists := employeeMap[employeeId]; !exists {
			// Get employee details
			emp, err := db.GetEmployeeByID(dbConn, employeeId)
			if err != nil {
				continue
			}
			employee := db.EmployeeToData(emp)

			employeeMap[employeeId] = &EmployeeEngagement{
				EmployeeId:    employeeId,
				EmployeeEmail: employee.Email,
				EmployeeName:  employee.Name,
				TotalEvents:   0,
				Opened:        0,
				Clicked:       0,
				Submitted:     0,
			}
		}

		emp := employeeMap[employeeId]
		emp.TotalEvents++

		if event.ActivityTracking.Open > 0 {
			emp.Opened++
		}
		if event.ActivityTracking.Click > 0 {
			emp.Clicked++
		}
		if event.ActivityTracking.Submitted > 0 {
			emp.Submitted++
		}
	}

	// Calculate rates for each employee
	var result []EmployeeEngagement
	for _, emp := range employeeMap {
		if emp.TotalEvents > 0 {
			emp.OpenRate = float64(emp.Opened) / float64(emp.TotalEvents) * 100
			emp.ClickRate = float64(emp.Clicked) / float64(emp.TotalEvents) * 100
			emp.SubmitRate = float64(emp.Submitted) / float64(emp.TotalEvents) * 100

			// Round rates
			emp.OpenRate = math.Round(emp.OpenRate*100) / 100
			emp.ClickRate = math.Round(emp.ClickRate*100) / 100
			emp.SubmitRate = math.Round(emp.SubmitRate*100) / 100
		}
		result = append(result, *emp)
	}

	return result, nil
}

// generateEventStats generates engagement statistics per event
func generateEventStats(dbConn *gorm.DB, events []*db.SimulationEventData, tenantId string) ([]EventEngagement, error) {
	var result []EventEngagement

	for _, event := range events {
		// Get template details
		template, err := db.GetEmailTemplateDao().GetDataOne(dbConn, &tenantId, map[string]interface{}{"id": event.EmailTemplateId})
		if err != nil {
			continue
		}

		// Get employee details
		emp, err := db.GetEmployeeByID(dbConn, event.TargetEmployeeId)
		if err != nil {
			continue
		}
		employee := db.EmployeeToData(emp)

		opened := 0
		clicked := 0
		submitted := 0

		if event.ActivityTracking.Open > 0 {
			opened = 1
		}
		if event.ActivityTracking.Click > 0 {
			clicked = 1
		}
		if event.ActivityTracking.Submitted > 0 {
			submitted = 1
		}

		openRate := 0.0
		clickRate := 0.0
		submitRate := 0.0

		if opened > 0 {
			openRate = 100.0
		}
		if clicked > 0 {
			clickRate = 100.0
		}
		if submitted > 0 {
			submitRate = 100.0
		}

		eventStat := EventEngagement{
			EventId:       event.Id,
			TemplateName:  template.Name,
			EmployeeEmail: employee.Email,
			SentDate:      event.SentDate,
			Opened:        opened,
			Clicked:       clicked,
			Submitted:     submitted,
			OpenRate:      openRate,
			ClickRate:     clickRate,
			SubmitRate:    submitRate,
		}

		result = append(result, eventStat)
	}

	return result, nil
}

// generateTemplateStats generates engagement statistics per template
func generateTemplateStats(dbConn *gorm.DB, events []*db.SimulationEventData, tenantId string) ([]TemplateEngagement, error) {
	templateMap := make(map[string]*TemplateEngagement)

	for _, event := range events {
		templateId := event.EmailTemplateId

		if _, exists := templateMap[templateId]; !exists {
			// Get template details
			template, err := db.GetEmailTemplateDao().GetDataOne(dbConn, &tenantId, map[string]interface{}{"id": templateId})
			if err != nil {
				continue
			}

			templateMap[templateId] = &TemplateEngagement{
				TemplateId:   templateId,
				TemplateName: template.Name,
				TotalEvents:  0,
				Opened:       0,
				Clicked:      0,
				Submitted:    0,
			}
		}

		tmpl := templateMap[templateId]
		tmpl.TotalEvents++

		if event.ActivityTracking.Open > 0 {
			tmpl.Opened++
		}
		if event.ActivityTracking.Click > 0 {
			tmpl.Clicked++
		}
		if event.ActivityTracking.Submitted > 0 {
			tmpl.Submitted++
		}
	}

	// Calculate rates for each template
	var result []TemplateEngagement
	for _, tmpl := range templateMap {
		if tmpl.TotalEvents > 0 {
			tmpl.OpenRate = float64(tmpl.Opened) / float64(tmpl.TotalEvents) * 100
			tmpl.ClickRate = float64(tmpl.Clicked) / float64(tmpl.TotalEvents) * 100
			tmpl.SubmitRate = float64(tmpl.Submitted) / float64(tmpl.TotalEvents) * 100

			// Round rates
			tmpl.OpenRate = math.Round(tmpl.OpenRate*100) / 100
			tmpl.ClickRate = math.Round(tmpl.ClickRate*100) / 100
			tmpl.SubmitRate = math.Round(tmpl.SubmitRate*100) / 100
		}
		result = append(result, *tmpl)
	}

	return result, nil
}

// TimeSeriesInterval represents a single time interval in the time series data
type TimeSeriesInterval struct {
	IntervalStart  int64   `json:"intervalStart"`
	IntervalEnd    int64   `json:"intervalEnd"`
	TotalSent      int     `json:"totalSent"`
	TotalOpened    int     `json:"totalOpened"`
	TotalClicked   int     `json:"totalClicked"`
	TotalSubmitted int     `json:"totalSubmitted"`
	OpenRate       float64 `json:"openRate"`
	ClickRate      float64 `json:"clickRate"`
	SubmitRate     float64 `json:"submitRate"`
}

// RiskMetricsTimeSeries represents the time series data for risk metrics
type RiskMetricsTimeSeries struct {
	TenantId   string               `json:"tenantId"`
	StartDate  int64                `json:"startDate"`
	EndDate    int64                `json:"endDate"`
	Resolution string               `json:"resolution"`
	TimeSeries []TimeSeriesInterval `json:"timeSeries"`
	Summary    struct {
		TotalSent         int     `json:"totalSent"`
		TotalOpened       int     `json:"totalOpened"`
		TotalClicked      int     `json:"totalClicked"`
		TotalSubmitted    int     `json:"totalSubmitted"`
		OverallOpenRate   float64 `json:"overallOpenRate"`
		OverallClickRate  float64 `json:"overallClickRate"`
		OverallSubmitRate float64 `json:"overallSubmitRate"`
	} `json:"summary"`
}

// GenerateRiskMetricsTimeSeries generates time series data for employee risk metrics
func GenerateRiskMetricsTimeSeries(dbConn *gorm.DB, tenantId string, startDate, endDate time.Time, resolution string) (*RiskMetricsTimeSeries, error) {
	return generateRiskMetricsTimeSeriesFromDatabase(dbConn, tenantId, startDate, endDate, resolution)
}

// generateRiskMetricsTimeSeriesFromDatabase is the original database-based time series generation
func generateRiskMetricsTimeSeriesFromDatabase(dbConn *gorm.DB, tenantId string, startDate, endDate time.Time, resolution string) (*RiskMetricsTimeSeries, error) {
	// Get all simulation events for the tenant in the date range

	fmt.Println("startDate", startDate)
	fmt.Println("endDate", endDate)
	fmt.Println("resolution", resolution)

	events, err := db.GetSimulationEventDao().GetDataMany(dbConn, &tenantId, nil)
	if err != nil {
		return nil, err
	}

	// Filter events by date range and status
	var filteredEvents []*db.SimulationEventData
	for _, event := range events {
		// Only include sent events within the date range
		if event.SentDate >= startDate.Unix() && event.SentDate <= endDate.Unix() {
			filteredEvents = append(filteredEvents, event)
		}
	}

	fmt.Println("events", events)
	// Generate time intervals based on resolution
	intervals := generateTimeIntervals(startDate, endDate, resolution)
	fmt.Println("intervals", intervals)

	// Calculate metrics for each interval
	var timeSeries []TimeSeriesInterval
	for _, interval := range intervals {
		fmt.Println("interval", interval)
		intervalMetrics := calculateIntervalMetrics(filteredEvents, interval.Start, interval.End)
		fmt.Println("intervalMetrics", intervalMetrics)
		timeSeries = append(timeSeries, intervalMetrics)
	}

	// Calculate summary statistics
	summary := calculateSummaryMetrics(filteredEvents)

	result := &RiskMetricsTimeSeries{
		TenantId:   tenantId,
		StartDate:  startDate.Unix(),
		EndDate:    endDate.Unix(),
		Resolution: resolution,
		TimeSeries: timeSeries,
		Summary:    summary,
	}

	return result, nil
}

// TimeInterval represents a time range
type TimeInterval struct {
	Start time.Time
	End   time.Time
}

// generateTimeIntervals creates time intervals based on the specified resolution
func generateTimeIntervals(startDate, endDate time.Time, resolution string) []TimeInterval {
	var intervals []TimeInterval
	current := startDate

	for current.Before(endDate) {
		var intervalEnd time.Time

		switch resolution {
		case "hour":
			intervalEnd = current.Add(time.Hour)
		case "day":
			intervalEnd = current.AddDate(0, 0, 1)
		case "week":
			intervalEnd = current.AddDate(0, 0, 7)
		case "month":
			intervalEnd = current.AddDate(0, 1, 0)
		default:
			intervalEnd = current.AddDate(0, 0, 1)
		}

		// Ensure interval doesn't exceed end date
		if intervalEnd.After(endDate) {
			intervalEnd = endDate
		}

		intervals = append(intervals, TimeInterval{
			Start: current,
			End:   intervalEnd,
		})

		current = intervalEnd
	}

	return intervals
}

// calculateIntervalMetrics calculates metrics for a specific time interval
func calculateIntervalMetrics(events []*db.SimulationEventData, intervalStart, intervalEnd time.Time) TimeSeriesInterval {
	fmt.Println("intervalStart", intervalStart)
	fmt.Println("intervalEnd", intervalEnd)
	var totalSent, totalOpened, totalClicked, totalSubmitted int

	for _, event := range events {
		fmt.Println("event", event)
		eventTime := time.Unix(event.SentDate, 0)
		fmt.Println("eventTime", eventTime)
		if eventTime.After(intervalStart) && eventTime.Before(intervalEnd) {
			fmt.Println("eventTime is in interval")
			totalSent++
			fmt.Println("ActivityTracking", event.ActivityTracking)
			if event.ActivityTracking.Open > 0 {
				totalOpened++
			}
			if event.ActivityTracking.Click > 0 {
				totalClicked++
			}
			if event.ActivityTracking.Submitted > 0 {
				totalSubmitted++
			}
		}
	}

	// Calculate rates
	openRate := 0.0
	clickRate := 0.0
	submitRate := 0.0

	if totalSent > 0 {
		openRate = float64(totalOpened) / float64(totalSent) * 100
		clickRate = float64(totalClicked) / float64(totalSent) * 100
		submitRate = float64(totalSubmitted) / float64(totalSent) * 100
	}

	// Round rates to 2 decimal places
	openRate = math.Round(openRate*100) / 100
	clickRate = math.Round(clickRate*100) / 100
	submitRate = math.Round(submitRate*100) / 100

	return TimeSeriesInterval{
		IntervalStart:  intervalStart.Unix(),
		IntervalEnd:    intervalEnd.Unix(),
		TotalSent:      totalSent,
		TotalOpened:    totalOpened,
		TotalClicked:   totalClicked,
		TotalSubmitted: totalSubmitted,
		OpenRate:       openRate,
		ClickRate:      clickRate,
		SubmitRate:     submitRate,
	}
}

// calculateSummaryMetrics calculates overall summary statistics
func calculateSummaryMetrics(events []*db.SimulationEventData) struct {
	TotalSent         int     `json:"totalSent"`
	TotalOpened       int     `json:"totalOpened"`
	TotalClicked      int     `json:"totalClicked"`
	TotalSubmitted    int     `json:"totalSubmitted"`
	OverallOpenRate   float64 `json:"overallOpenRate"`
	OverallClickRate  float64 `json:"overallClickRate"`
	OverallSubmitRate float64 `json:"overallSubmitRate"`
} {
	var totalSent, totalOpened, totalClicked, totalSubmitted int

	for _, event := range events {
		totalSent++

		if event.ActivityTracking.Open > 0 {
			totalOpened++
		}
		if event.ActivityTracking.Click > 0 {
			totalClicked++
		}
		if event.ActivityTracking.Submitted > 0 {
			totalSubmitted++
		}
	}

	// Calculate overall rates
	overallOpenRate := 0.0
	overallClickRate := 0.0
	overallSubmitRate := 0.0

	if totalSent > 0 {
		overallOpenRate = float64(totalOpened) / float64(totalSent) * 100
		overallClickRate = float64(totalClicked) / float64(totalSent) * 100
		overallSubmitRate = float64(totalSubmitted) / float64(totalSent) * 100
	}

	// Round rates to 2 decimal places
	overallOpenRate = math.Round(overallOpenRate*100) / 100
	overallClickRate = math.Round(overallClickRate*100) / 100
	overallSubmitRate = math.Round(overallSubmitRate*100) / 100

	return struct {
		TotalSent         int     `json:"totalSent"`
		TotalOpened       int     `json:"totalOpened"`
		TotalClicked      int     `json:"totalClicked"`
		TotalSubmitted    int     `json:"totalSubmitted"`
		OverallOpenRate   float64 `json:"overallOpenRate"`
		OverallClickRate  float64 `json:"overallClickRate"`
		OverallSubmitRate float64 `json:"overallSubmitRate"`
	}{
		TotalSent:         totalSent,
		TotalOpened:       totalOpened,
		TotalClicked:      totalClicked,
		TotalSubmitted:    totalSubmitted,
		OverallOpenRate:   overallOpenRate,
		OverallClickRate:  overallClickRate,
		OverallSubmitRate: overallSubmitRate,
	}
}

/*// generateReportFromEventLogs generates reports using email event logs for more accurate data
func generateReportFromEventLogs(dbConn *gorm.DB, query ReportQuery) (*ReportResponse, error) {
	// Get email event logs for the specified time range and tenant
	eventLogDao := db.GetEmailEventLogDao()

	// Build filters for event logs
	filters := map[string]interface{}{
		"tenantId": query.TenantId,
	}

	// Get all event logs for the tenant
	eventLogs, err := eventLogDao.GetDataMany(dbConn, &query.TenantId, filters)
	if err != nil {
		return nil, fmt.Errorf("failed to get event logs: %w", err)
	}

	// Filter event logs by date range
	var filteredEventLogs []*db.EmailEventLogData
	for _, eventLog := range eventLogs {
		if eventLog.Timestamp.After(query.StartDate) && eventLog.Timestamp.Before(query.EndDate) {
			filteredEventLogs = append(filteredEventLogs, eventLog)
		}
	}

	// Group events by simulation event ID to track the complete journey
	eventGroups := make(map[string][]*db.EmailEventLogData)
	for _, eventLog := range filteredEventLogs {
		if eventLog.SimulationEventId != "" {
			eventGroups[eventLog.SimulationEventId] = append(eventGroups[eventLog.SimulationEventId], eventLog)
		}
	}

	// Calculate overall statistics
	report := &ReportResponse{
		TenantId:       query.TenantId,
		Period:         query.StartDate.Format("2006-01-02") + " to " + query.EndDate.Format("2006-01-02"),
		TotalEvents:    len(eventGroups),
		TotalSent:      0,
		TotalOpened:    0,
		TotalClicked:   0,
		TotalSubmitted: 0,
	}

	// Count different event types
	eventTypeCounts := make(map[string]int)
	for _, eventLog := range filteredEventLogs {
		eventTypeCounts[eventLog.EventType]++
	}

	report.TotalSent = eventTypeCounts[db.EventTypeEmailSent]
	report.TotalOpened = eventTypeCounts[db.EventTypeOpen]
	report.TotalClicked = eventTypeCounts[db.EventTypeClicked]
	report.TotalSubmitted = eventTypeCounts[db.EventTypeDataSubmitted]

	// Calculate rates based on sent emails
	if report.TotalSent > 0 {
		report.OpenRate = float64(report.TotalOpened) / float64(report.TotalSent) * 100
		report.ClickRate = float64(report.TotalClicked) / float64(report.TotalSent) * 100
		report.SubmitRate = float64(report.TotalSubmitted) / float64(report.TotalSent) * 100
	}

	// Round rates to 2 decimal places
	report.OpenRate = math.Round(report.OpenRate*100) / 100
	report.ClickRate = math.Round(report.ClickRate*100) / 100
	report.SubmitRate = math.Round(report.SubmitRate*100) / 100

	// Generate employee statistics from event logs
	if query.EmployeeId == "" {
		employeeStats, err := generateEmployeeStatsFromEventLogs(dbConn, filteredEventLogs, query.TenantId)
		if err != nil {
			return nil, err
		}
		report.EmployeeStats = employeeStats
	}

	// Generate event statistics from event logs
	eventStats, err := generateEventStatsFromEventLogs(dbConn, eventGroups, query.TenantId)
	if err != nil {
		return nil, err
	}
	report.EventStats = eventStats

	// Generate template statistics from event logs
	templateStats, err := generateTemplateStatsFromEventLogs(dbConn, filteredEventLogs, query.TenantId)
	if err != nil {
		return nil, err
	}
	report.TemplateStats = templateStats

	return report, nil
}

// generateEmployeeStatsFromEventLogs generates engagement statistics per employee from event logs
func generateEmployeeStatsFromEventLogs(dbConn *gorm.DB, eventLogs []*db.EmailEventLogData, tenantId string) ([]EmployeeEngagement, error) {
	employeeMap := make(map[string]*EmployeeEngagement)

	for _, eventLog := range eventLogs {
		employeeId := eventLog.EmployeeId

		if _, exists := employeeMap[employeeId]; !exists {
			// Get employee details
			emp, err := db.GetEmployeeByID(dbConn, employeeId)
			if err != nil {
				continue
			}
			employee := db.EmployeeToData(emp)

			employeeMap[employeeId] = &EmployeeEngagement{
				EmployeeId:    employeeId,
				EmployeeEmail: employee.Email,
				EmployeeName:  employee.Name,
				TotalEvents:   0,
				Opened:        0,
				Clicked:       0,
				Submitted:     0,
			}
		}

		emp := employeeMap[employeeId]

		// Count different event types for this employee
		switch eventLog.EventType {
		case db.EventTypeEmailSent:
			emp.TotalEvents++
		case db.EventTypeOpen:
			emp.Opened++
		case db.EventTypeClicked:
			emp.Clicked++
		case db.EventTypeDataSubmitted:
			emp.Submitted++
		}
	}

	// Calculate rates for each employee
	var result []EmployeeEngagement
	for _, emp := range employeeMap {
		if emp.TotalEvents > 0 {
			emp.OpenRate = float64(emp.Opened) / float64(emp.TotalEvents) * 100
			emp.ClickRate = float64(emp.Clicked) / float64(emp.TotalEvents) * 100
			emp.SubmitRate = float64(emp.Submitted) / float64(emp.TotalEvents) * 100

			// Round rates
			emp.OpenRate = math.Round(emp.OpenRate*100) / 100
			emp.ClickRate = math.Round(emp.ClickRate*100) / 100
			emp.SubmitRate = math.Round(emp.SubmitRate*100) / 100
		}
		result = append(result, *emp)
	}

	return result, nil
}

// generateEventStatsFromEventLogs generates engagement statistics per event from event logs
func generateEventStatsFromEventLogs(dbConn *gorm.DB, eventGroups map[string][]*db.EmailEventLogData, tenantId string) ([]EventEngagement, error) {
	var result []EventEngagement

	for simulationEventId, eventLogs := range eventGroups {
		if len(eventLogs) == 0 {
			continue
		}

		// Get the first event log to extract basic info
		firstEvent := eventLogs[0]

		// Get template details
		template, err := db.GetEmailTemplateDao().GetDataOne(dbConn, &tenantId, map[string]interface{}{"id": firstEvent.EmailTemplateId})
		if err != nil {
			continue
		}

		// Get employee details
		emp, err := db.GetEmployeeByID(dbConn, firstEvent.EmployeeId)
		if err != nil {
			continue
		}
		employee := db.EmployeeToData(emp)

		// Count different event types for this simulation event
		opened := 0
		clicked := 0
		submitted := 0
		sentDate := int64(0)

		for _, eventLog := range eventLogs {
			switch eventLog.EventType {
			case db.EventTypeEmailSent:
				sentDate = eventLog.Timestamp.Unix()
			case db.EventTypeOpen:
				opened = 1
			case db.EventTypeClicked:
				clicked = 1
			case db.EventTypeDataSubmitted:
				submitted = 1
			}
		}

		openRate := 0.0
		clickRate := 0.0
		submitRate := 0.0

		if opened > 0 {
			openRate = 100.0
		}
		if clicked > 0 {
			clickRate = 100.0
		}
		if submitted > 0 {
			submitRate = 100.0
		}

		eventStat := EventEngagement{
			EventId:       simulationEventId,
			TemplateName:  template.Name,
			EmployeeEmail: employee.Email,
			SentDate:      sentDate,
			Opened:        opened,
			Clicked:       clicked,
			Submitted:     submitted,
			OpenRate:      openRate,
			ClickRate:     clickRate,
			SubmitRate:    submitRate,
		}

		result = append(result, eventStat)
	}

	return result, nil
}

// generateTemplateStatsFromEventLogs generates engagement statistics per template from event logs
func generateTemplateStatsFromEventLogs(dbConn *gorm.DB, eventLogs []*db.EmailEventLogData, tenantId string) ([]TemplateEngagement, error) {
	templateMap := make(map[string]*TemplateEngagement)

	for _, eventLog := range eventLogs {
		templateId := eventLog.EmailTemplateId

		if _, exists := templateMap[templateId]; !exists {
			// Get template details
			template, err := db.GetEmailTemplateDao().GetDataOne(dbConn, &tenantId, map[string]interface{}{"id": templateId})
			if err != nil {
				continue
			}

			templateMap[templateId] = &TemplateEngagement{
				TemplateId:   templateId,
				TemplateName: template.Name,
				TotalEvents:  0,
				Opened:       0,
				Clicked:      0,
				Submitted:    0,
			}
		}

		tmpl := templateMap[templateId]

		// Count different event types for this template
		switch eventLog.EventType {
		case db.EventTypeEmailSent:
			tmpl.TotalEvents++
		case db.EventTypeOpen:
			tmpl.Opened++
		case db.EventTypeClicked:
			tmpl.Clicked++
		case db.EventTypeDataSubmitted:
			tmpl.Submitted++
		}
	}

	// Calculate rates for each template
	var result []TemplateEngagement
	for _, tmpl := range templateMap {
		if tmpl.TotalEvents > 0 {
			tmpl.OpenRate = float64(tmpl.Opened) / float64(tmpl.TotalEvents) * 100
			tmpl.ClickRate = float64(tmpl.Clicked) / float64(tmpl.TotalEvents) * 100
			tmpl.SubmitRate = float64(tmpl.Submitted) / float64(tmpl.TotalEvents) * 100

			// Round rates
			tmpl.OpenRate = math.Round(tmpl.OpenRate*100) / 100
			tmpl.ClickRate = math.Round(tmpl.ClickRate*100) / 100
			tmpl.SubmitRate = math.Round(tmpl.SubmitRate*100) / 100
		}
		result = append(result, *tmpl)
	}

	return result, nil
}*/
