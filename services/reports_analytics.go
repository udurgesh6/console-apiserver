package services

import (
	"errors"

	"gorm.io/gorm"
)

// EmployeeRiskScore represents a risk score for an employee based on their behavior
type EmployeeRiskScore struct {
	EmployeeId    string  `json:"employeeId"`
	EmployeeEmail string  `json:"employeeEmail"`
	EmployeeName  string  `json:"employeeName"`
	RiskScore     float64 `json:"riskScore"` // 0-100 scale
	RiskLevel     string  `json:"riskLevel"` // Low, Medium, High, Critical
	TotalEvents   int     `json:"totalEvents"`
	Opened        int     `json:"opened"`
	Clicked       int     `json:"clicked"`
	Submitted     int     `json:"submitted"`
	OpenRate      float64 `json:"openRate"`
	ClickRate     float64 `json:"clickRate"`
	SubmitRate    float64 `json:"submitRate"`
	LastActivity  int64   `json:"lastActivity"` // Unix timestamp
}

// EventLogAnalytics represents comprehensive analytics from email event logs
type EventLogAnalytics struct {
	TenantId           string               `json:"tenantId"`
	Period             string               `json:"period"`
	TotalEvents        int                  `json:"totalEvents"`
	TotalSent          int                  `json:"totalSent"`
	TotalOpened        int                  `json:"totalOpened"`
	TotalClicked       int                  `json:"totalClicked"`
	TotalSubmitted     int                  `json:"totalSubmitted"`
	OpenRate           float64              `json:"openRate"`
	ClickRate          float64              `json:"clickRate"`
	SubmitRate         float64              `json:"submitRate"`
	EmployeeRiskScores []EmployeeRiskScore  `json:"employeeRiskScores"`
	TimeSeriesData     []TimeSeriesInterval `json:"timeSeriesData"`
	TopRiskEmployees   []EmployeeRiskScore  `json:"topRiskEmployees"`
	EventTrends        map[string]int       `json:"eventTrends"`
}

var ErrEventLogAnalyticsDisabled = errors.New("email event log analytics are disabled because the email_event_logs table is not available")

// GenerateEventLogAnalytics generates comprehensive analytics from email event logs.
// The underlying table does not exist in the current environment, so this
// functionality is disabled.
func GenerateEventLogAnalytics(dbConn *gorm.DB, query ReportQuery) (*EventLogAnalytics, error) {
	return nil, ErrEventLogAnalyticsDisabled
}

/*
// GenerateEventLogAnalytics generates comprehensive analytics from email event logs
func GenerateEventLogAnalytics(dbConn *gorm.DB, query ReportQuery) (*EventLogAnalytics, error) {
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

	// Calculate basic statistics
	analytics := &EventLogAnalytics{
		TenantId:       query.TenantId,
		Period:         query.StartDate.Format("2006-01-02") + " to " + query.EndDate.Format("2006-01-02"),
		TotalEvents:    len(filteredEventLogs),
		TotalSent:      0,
		TotalOpened:    0,
		TotalClicked:   0,
		TotalSubmitted: 0,
		EventTrends:    make(map[string]int),
	}

	// Count different event types
	for _, eventLog := range filteredEventLogs {
		analytics.EventTrends[eventLog.EventType]++

		switch eventLog.EventType {
		case db.EventTypeEmailSent:
			analytics.TotalSent++
		case db.EventTypeOpen:
			analytics.TotalOpened++
		case db.EventTypeClicked:
			analytics.TotalClicked++
		case db.EventTypeDataSubmitted:
			analytics.TotalSubmitted++
		}
	}

	// Calculate rates
	if analytics.TotalSent > 0 {
		analytics.OpenRate = float64(analytics.TotalOpened) / float64(analytics.TotalSent) * 100
		analytics.ClickRate = float64(analytics.TotalClicked) / float64(analytics.TotalSent) * 100
		analytics.SubmitRate = float64(analytics.TotalSubmitted) / float64(analytics.TotalSent) * 100
	}

	// Round rates to 2 decimal places
	analytics.OpenRate = math.Round(analytics.OpenRate*100) / 100
	analytics.ClickRate = math.Round(analytics.ClickRate*100) / 100
	analytics.SubmitRate = math.Round(analytics.SubmitRate*100) / 100

	// Generate employee risk scores
	riskScores, err := generateEmployeeRiskScores(dbConn, filteredEventLogs, query.TenantId)
	if err != nil {
		return nil, err
	}
	analytics.EmployeeRiskScores = riskScores

	// Get top risk employees (top 10)
	analytics.TopRiskEmployees = getTopRiskEmployees(riskScores, 10)

	// Generate time series data
	timeSeriesData, err := generateTimeSeriesFromEventLogs(filteredEventLogs, query.StartDate, query.EndDate, "day")
	if err != nil {
		return nil, err
	}
	analytics.TimeSeriesData = timeSeriesData

	return analytics, nil
}

// generateEmployeeRiskScores calculates risk scores for employees based on their behavior
func generateEmployeeRiskScores(dbConn *gorm.DB, eventLogs []*db.EmailEventLogData, tenantId string) ([]EmployeeRiskScore, error) {
	employeeMap := make(map[string]*EmployeeRiskScore)

	for _, eventLog := range eventLogs {
		employeeId := eventLog.EmployeeId

		if _, exists := employeeMap[employeeId]; !exists {
			// Get employee details
			emp, err := db.GetEmployeeByID(dbConn, employeeId)
			if err != nil {
				continue
			}
			employee := db.EmployeeToData(emp)

			employeeMap[employeeId] = &EmployeeRiskScore{
				EmployeeId:    employeeId,
				EmployeeEmail: employee.Email,
				EmployeeName:  employee.Name,
				RiskScore:     0.0,
				RiskLevel:     "Low",
				TotalEvents:   0,
				Opened:        0,
				Clicked:       0,
				Submitted:     0,
				LastActivity:  0,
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

		// Update last activity timestamp
		if eventLog.Timestamp.Unix() > emp.LastActivity {
			emp.LastActivity = eventLog.Timestamp.Unix()
		}
	}

	// Calculate risk scores and rates for each employee
	var result []EmployeeRiskScore
	for _, emp := range employeeMap {
		if emp.TotalEvents > 0 {
			emp.OpenRate = float64(emp.Opened) / float64(emp.TotalEvents) * 100
			emp.ClickRate = float64(emp.Clicked) / float64(emp.TotalEvents) * 100
			emp.SubmitRate = float64(emp.Submitted) / float64(emp.TotalEvents) * 100

			// Round rates
			emp.OpenRate = math.Round(emp.OpenRate*100) / 100
			emp.ClickRate = math.Round(emp.ClickRate*100) / 100
			emp.SubmitRate = math.Round(emp.SubmitRate*100) / 100

			// Calculate risk score (weighted combination of rates)
			// Submit rate has highest weight (40%), click rate (35%), open rate (25%)
			emp.RiskScore = (emp.SubmitRate * 0.4) + (emp.ClickRate * 0.35) + (emp.OpenRate * 0.25)
			emp.RiskScore = math.Round(emp.RiskScore*100) / 100

			// Determine risk level
			if emp.RiskScore >= 80 {
				emp.RiskLevel = "Critical"
			} else if emp.RiskScore >= 60 {
				emp.RiskLevel = "High"
			} else if emp.RiskScore >= 30 {
				emp.RiskLevel = "Medium"
			} else {
				emp.RiskLevel = "Low"
			}
		}
		result = append(result, *emp)
	}

	return result, nil
}

// generateTimeSeriesFromEventLogs creates time series data from event logs
func generateTimeSeriesFromEventLogs(eventLogs []*db.EmailEventLogData, startDate, endDate time.Time, resolution string) ([]TimeSeriesInterval, error) {
	// Generate time intervals based on resolution
	intervals := generateTimeIntervals(startDate, endDate, resolution)

	// Calculate metrics for each interval
	var timeSeries []TimeSeriesInterval
	for _, interval := range intervals {
		intervalMetrics := calculateIntervalMetricsFromEventLogs(eventLogs, interval.Start, interval.End)
		timeSeries = append(timeSeries, intervalMetrics)
	}

	return timeSeries, nil
}

// calculateIntervalMetricsFromEventLogs calculates metrics for a specific time interval from event logs
func calculateIntervalMetricsFromEventLogs(eventLogs []*db.EmailEventLogData, intervalStart, intervalEnd time.Time) TimeSeriesInterval {
	var totalSent, totalOpened, totalClicked, totalSubmitted int

	for _, eventLog := range eventLogs {
		eventTime := eventLog.Timestamp
		if eventTime.After(intervalStart) && eventTime.Before(intervalEnd) {
			switch eventLog.EventType {
			case db.EventTypeEmailSent:
				totalSent++
			case db.EventTypeOpen:
				totalOpened++
			case db.EventTypeClicked:
				totalClicked++
			case db.EventTypeDataSubmitted:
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

// getTopRiskEmployees returns the top N employees with highest risk scores
func getTopRiskEmployees(riskScores []EmployeeRiskScore, limit int) []EmployeeRiskScore {
	// Sort by risk score in descending order
	for i := 0; i < len(riskScores)-1; i++ {
		for j := i + 1; j < len(riskScores); j++ {
			if riskScores[i].RiskScore < riskScores[j].RiskScore {
				riskScores[i], riskScores[j] = riskScores[j], riskScores[i]
			}
		}
	}

	// Return top N employees
	if limit > len(riskScores) {
		limit = len(riskScores)
	}
	return riskScores[:limit]
}
*/
