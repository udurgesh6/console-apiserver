package handlers

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/email"
	"phishsheriff/common/logging"
	"phishsheriff/common/models"
	"phishsheriff/common/utils"
	"phishsheriff/common/validation"
	"phishsheriff/console-apiserver/services"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"gorm.io/datatypes"
	"gorm.io/gorm"
)

// OperationWorker handles background processing of async operations
type OperationWorker struct {
	db            *gorm.DB
	openaiService *services.OpenAIService
	stopChan      chan bool
}

// NewOperationWorker creates a new operation worker instance
func NewOperationWorker(db *gorm.DB) *OperationWorker {
	return &OperationWorker{
		db:            db,
		openaiService: services.NewOpenAIService(),
		stopChan:      make(chan bool),
	}
}

// Start begins the background worker processing
func (ow *OperationWorker) Start() {
	logging.Infof("OperationWorker: Starting background operation processor")

	go func() {
		ticker := time.NewTicker(5 * time.Second) // Check for pending operations every 5 seconds
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				ow.processPendingOperations()
			case <-ow.stopChan:
				logging.Infof("OperationWorker: Stopping background operation processor")
				return
			}
		}
	}()
}

// Stop stops the background worker
func (ow *OperationWorker) Stop() {
	close(ow.stopChan)
}

// processPendingOperations finds and processes pending operations
func (ow *OperationWorker) processPendingOperations() {
	// Email template generation
	pendingTemplates, err := db.GetOperationDao().GetPendingOperations(ow.db, nil, db.OperationTypeEmailTemplateGeneration, nil)
	if err == nil {
		for _, operation := range pendingTemplates {
			ow.processEmailTemplateGeneration(operation)
		}
	} else {
		logging.Errorf("OperationWorker: Failed to get pending email template operations: %v", err)
	}

	// Employee import
	pendingImports, err := db.GetOperationDao().GetPendingOperations(ow.db, nil, db.OperationTypeEmployeeImport, nil)
	if err == nil {
		for _, operation := range pendingImports {
			go ow.processEmployeeImport(operation)
		}
	} else {
		logging.Errorf("OperationWorker: Failed to get pending employee import operations: %v", err)
	}

	// Employee export
	pendingExports, err := db.GetOperationDao().GetPendingOperations(ow.db, nil, db.OperationTypeEmployeeExport, nil)
	if err == nil {
		for _, operation := range pendingExports {
			go ow.processEmployeeExport(operation)
		}
	} else {
		logging.Errorf("OperationWorker: Failed to get pending employee export operations: %v", err)
	}

	// Employee bulk assign
	pendingBulkAssigns, err := db.GetOperationDao().GetPendingOperations(ow.db, nil, db.OperationTypeEmployeeBulkAssign, nil)
	if err == nil {
		for _, operation := range pendingBulkAssigns {
			go ow.processEmployeeBulkAssign(operation)
		}
	} else {
		logging.Errorf("OperationWorker: Failed to get pending employee bulk assign operations: %v", err)
	}

	// Employee bulk delete
	pendingBulkDeletes, err := db.GetOperationDao().GetPendingOperations(ow.db, nil, db.OperationTypeEmployeeBulkDelete, nil)
	if err == nil {
		for _, operation := range pendingBulkDeletes {
			go ow.processEmployeeBulkDelete(operation)
		}
	} else {
		logging.Errorf("OperationWorker: Failed to get pending employee bulk delete operations: %v", err)
	}
}

// processEmailTemplateGeneration processes a single email template generation operation
func (ow *OperationWorker) processEmailTemplateGeneration(operation *db.OperationData) {
	logging.Debugf("OperationWorker: Processing email template generation for operation: %s", operation.Id)

	// Update status to processing
	err := db.GetOperationDao().UpdateOperationStatus(ow.db, &operation.TenantId, operation.Id, db.OperationStatusProcessing, nil, "")
	if err != nil {
		logging.Errorf("OperationWorker: Failed to update operation status to processing: %v", err)
		return
	}

	// Parse input data
	var inputData map[string]interface{}
	err = json.Unmarshal(operation.Input, &inputData)
	if err != nil {
		logging.Errorf("OperationWorker: Failed to parse input data for operation %s: %v", operation.Id, err)
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to parse input data: %v", err))
		return
	}

	// Extract parameters
	subject, ok := inputData["subject"].(string)
	if !ok {
		ow.markOperationFailed(operation, "Invalid or missing subject parameter")
		return
	}

	details, ok := inputData["details"].(string)
	if !ok {
		ow.markOperationFailed(operation, "Invalid or missing details parameter")
		return
	}

	colorScheme, ok := inputData["colorScheme"].(string)
	if !ok {
		colorScheme = "blue" // Default color scheme
	}

	logging.Debugf("OperationWorker: Generating template with subject: %s, details: %s, colorScheme: %s", subject, details, colorScheme)

	// Generate HTML template using OpenAI
	now := time.Now()
	htmlTemplate, err := ow.openaiService.GenerateEmailTemplate(subject, details, colorScheme)
	elapsed := time.Since(now)
	logging.Debugf("OperationWorker: OpenAI template generated successfully in %v", elapsed)

	if err != nil {
		logging.Errorf("OperationWorker: Failed to generate template for operation %s: %v", operation.Id, err)
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to generate template: %v", err))
		return
	}

	// Encode HTML template to base64
	encodedTemplate := base64.StdEncoding.EncodeToString([]byte(htmlTemplate))
	logging.Debugf("OperationWorker: Template encoded, length: %d characters", len(encodedTemplate))

	// Create output data
	outputData := map[string]interface{}{
		"htmlTemplate": encodedTemplate,
	}

	// Marshal output data to JSON
	outputJSON, err := json.Marshal(outputData)
	if err != nil {
		logging.Errorf("OperationWorker: Failed to marshal output data for operation %s: %v", operation.Id, err)
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to process output: %v", err))
		return
	}

	// Update operation with completed status and output
	output := datatypes.JSON(outputJSON)
	err = db.GetOperationDao().UpdateOperationStatus(ow.db, &operation.TenantId, operation.Id, db.OperationStatusCompleted, &output, "")
	if err != nil {
		logging.Errorf("OperationWorker: Failed to update operation status to completed: %v", err)
		return
	}

	logging.Infof("OperationWorker: Successfully completed email template generation for operation: %s", operation.Id)
}

// markOperationFailed marks an operation as failed with an error message
func (ow *OperationWorker) markOperationFailed(operation *db.OperationData, errorMessage string) {
	err := db.GetOperationDao().UpdateOperationStatus(ow.db, &operation.TenantId, operation.Id, db.OperationStatusFailed, nil, errorMessage)
	if err != nil {
		logging.Errorf("OperationWorker: Failed to mark operation %s as failed: %v", operation.Id, err)
	}
	logging.Errorf("OperationWorker: Operation %s failed: %s", operation.Id, errorMessage)
}

// processEmployeeImport processes a saved Excel file and imports employees
func (ow *OperationWorker) processEmployeeImport(operation *db.OperationData) {
	logging.Debugf("OperationWorker: Processing employee import for operation: %s", operation.Id)

	// Update status to processing
	if err := db.GetOperationDao().UpdateOperationStatus(ow.db, &operation.TenantId, operation.Id, db.OperationStatusProcessing, nil, ""); err != nil {
		logging.Errorf("OperationWorker: Failed to update operation status to processing: %v", err)
		return
	}

	// Parse input
	var inputData map[string]interface{}
	if err := json.Unmarshal(operation.Input, &inputData); err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to parse input data: %v", err))
		return
	}

	filePath, _ := inputData["filePath"].(string)
	if filePath == "" {
		ow.markOperationFailed(operation, "Missing filePath in operation input")
		return
	}

	// Open saved file
	fStat, err := os.Stat(filePath)
	if err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to stat file: %v", err))
		return
	}

	src, err := os.Open(filePath)
	if err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to open file: %v", err))
		return
	}
	defer src.Close()

	// Read into buffer for excelize
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, src); err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to read file: %v", err))
		return
	}

	xls, err := excelize.OpenReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to open excel: %v", err))
		return
	}
	defer xls.Close()

	sheetName := xls.GetSheetName(0)
	rows, err := xls.GetRows(sheetName)
	if err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to get rows: %v", err))
		return
	}
	if len(rows) == 0 {
		ow.markOperationFailed(operation, "Empty sheet")
		return
	}

	header := rows[0]
	for i, v := range header {
		header[i] = strings.ToLower(v)
	}
	headernames := []string{"name", "email", "title", "department", "group", "manager email"}
	mapval := map[string]int{}
	for i, hv := range header {
		matched := false
		for _, hn := range headernames {
			if hv == hn {
				mapval[hn] = i
				matched = true
				break
			}
		}
		if !matched {
			ow.markOperationFailed(operation, "Invalid header row")
			return
		}
	}

	tenant, err := db.GetTenantByIDHelper(ow.db, operation.TenantId)
	if err != nil || tenant == nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to get tenant: %v", err))
		return
	}

	tenantUUID, _ := uuid.Parse(operation.TenantId)
	groupRepo := db.NewEmployeeGroupRepository(ow.db)
	defaultEmployeeGroup, err := groupRepo.GetByName(tenantUUID, utils.GetDefaultTenantObjectName(tenant.Name))
	if err != nil {
		// fallback via utils like in handler if needed; but keep processing
		defaultEmployeeGroup = nil
	}

	totalRows := len(rows) - 1
	var imported, rejected, skipped int64

	// Build an Excel result summary in memory
	resultFile := excelize.NewFile()
	defer resultFile.Close()

	resultSheetName := "Import Results"
	resultSheetIndex, err := resultFile.NewSheet(resultSheetName)
	if err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to create result sheet: %v", err))
		return
	}
	resultFile.SetActiveSheet(resultSheetIndex)
	resultFile.DeleteSheet("Sheet1")

	// Write header
	headers := []string{"Name", "Email", "Status", "Message"}
	for colIdx, header := range headers {
		cell, _ := excelize.CoordinatesToCellName(colIdx+1, 1)
		resultFile.SetCellValue(resultSheetName, cell, header)
	}

	// Style the header
	headerStyle, _ := resultFile.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 11, Color: "#FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#4472C4"}, Pattern: 1},
		Border: []excelize.Border{
			{Type: "left", Color: "#000000", Style: 1},
			{Type: "top", Color: "#000000", Style: 1},
			{Type: "bottom", Color: "#000000", Style: 1},
			{Type: "right", Color: "#000000", Style: 1},
		},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	endCol, _ := excelize.CoordinatesToCellName(len(headers), 1)
	resultFile.SetCellStyle(resultSheetName, "A1", endCol, headerStyle)

	currentRow := 2

	lastProgressUpdate := time.Now()
	for i, record := range rows {
		if i == 0 {
			continue
		}
		// Initialize row summary
		rowName := ""
		rowEmail := ""
		rowStatus := "imported"
		rowMessage := ""

		if len(record) > mapval["name"] {
			rowName = record[mapval["name"]]
		}
		if len(record) > mapval["email"] {
			rowEmail = record[mapval["email"]]
		}

		if len(record) < 2 {
			rejected++
			rowStatus = "rejected"
			rowMessage = "missing required fields"
			ow.writeImportResultRow(resultFile, resultSheetName, currentRow, rowName, rowEmail, rowStatus, rowMessage)
			currentRow++
			continue
		}
		if err := validation.ValidateEmployeeFields(record[mapval["name"]], record[mapval["email"]]); err != nil {
			rejected++
			rowStatus = "rejected"
			rowMessage = err.Error()
			ow.writeImportResultRow(resultFile, resultSheetName, currentRow, rowName, rowEmail, rowStatus, rowMessage)
			currentRow++
			continue
		}

		emp := db.EmployeeData{
			TenantId: operation.TenantId,
			Name:     validation.FormatName(record[mapval["name"]]),
			Email:    validation.NormalizeEmail(record[mapval["email"]]),
			IsActive: true,
		}
		if v := record[mapval["department"]]; v != "" {
			emp.Department = v
		}
		if v := record[mapval["title"]]; v != "" {
			emp.PositionTitle = v
		}

		if idx, ok := mapval["group"]; ok {
			if record[idx] == "" && defaultEmployeeGroup != nil {
				emp.EmployeeGroupId = defaultEmployeeGroup.ID.String()
			} else if record[idx] != "" {
				// Look for existing employee group by name
				empGroup, err := groupRepo.GetByName(tenantUUID, record[idx])
				if err == nil && empGroup != nil {
					//employee group found, set it
					emp.EmployeeGroupId = empGroup.ID.String()
				} else {
					//employee group not found, create it
					newEmpGroup := &models.EmployeeGroup{
						TenantID: tenantUUID,
						Name:     record[idx],
						Status:   "active",
						IsActive: true,
					}
					if err := groupRepo.Create(newEmpGroup); err != nil {
						rejected++
						rowStatus = "rejected"
						rowMessage = fmt.Sprintf("create employee group failed: %v", err)
						ow.writeImportResultRow(resultFile, resultSheetName, currentRow, rowName, rowEmail, rowStatus, rowMessage)
						currentRow++
						continue
					}
					emp.EmployeeGroupId = newEmpGroup.ID.String()
				}
			}
		}
		// Note: manager email field not directly supported in OpenAPI schema
		// Skip manager email mapping for now

		// Check if employee already exists
		empRepo := db.NewEmployeeRepository(ow.db)
		exists, err := empRepo.ExistsByEmail(tenantUUID, emp.Email)
		if err != nil {
			rejected++
			rowStatus = "rejected"
			rowMessage = fmt.Sprintf("check failed: %v", err)
			ow.writeImportResultRow(resultFile, resultSheetName, currentRow, rowName, rowEmail, rowStatus, rowMessage)
			currentRow++
			continue
		}
		if exists {
			// Employee already exists - mark as skipped duplicate
			skipped++
			rowStatus = "skipped"
			rowMessage = "duplicate employee (email already exists)"
			ow.writeImportResultRow(resultFile, resultSheetName, currentRow, rowName, rowEmail, rowStatus, rowMessage)
			currentRow++
			continue
		}

		// Create employee using repository
		empModel, err := db.DataToEmployee(&emp)
		if err != nil {
			rejected++
			rowStatus = "rejected"
			rowMessage = fmt.Sprintf("conversion failed: %v", err)
			ow.writeImportResultRow(resultFile, resultSheetName, currentRow, rowName, rowEmail, rowStatus, rowMessage)
			currentRow++
			continue
		}

		if err := empRepo.Create(empModel); err != nil {
			rejected++
			rowStatus = "rejected"
			rowMessage = fmt.Sprintf("create failed: %v", err)
			ow.writeImportResultRow(resultFile, resultSheetName, currentRow, rowName, rowEmail, rowStatus, rowMessage)
			currentRow++
			continue
		}

		imported++
		ow.writeImportResultRow(resultFile, resultSheetName, currentRow, rowName, rowEmail, rowStatus, rowMessage)
		currentRow++

		// Periodically update progress in operation output (every ~1s)
		if time.Since(lastProgressUpdate) > time.Second {
			progress := map[string]interface{}{
				"processed": i,
				"totalRows": totalRows,
				"imported":  imported,
				"rejected":  rejected,
				"skipped":   skipped,
			}
			pj, _ := json.Marshal(progress)
			po := datatypes.JSON(pj)
			_ = db.GetOperationDao().UpdateOperationStatus(ow.db, &operation.TenantId, operation.Id, db.OperationStatusProcessing, &po, "")
			lastProgressUpdate = time.Now()
		}
	}

	// Auto-fit column widths
	for colIdx := 1; colIdx <= 4; colIdx++ {
		col, _ := excelize.ColumnNumberToName(colIdx)
		resultFile.SetColWidth(resultSheetName, col, col, 20)
	}

	// Generate Excel file bytes
	var resultBuf bytes.Buffer
	if err := resultFile.Write(&resultBuf); err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to generate result file: %v", err))
		return
	}

	// Base64-encode result summary
	encodedSummary := base64.StdEncoding.EncodeToString(resultBuf.Bytes())

	output := map[string]interface{}{
		"totalRows":  totalRows,
		"imported":   imported,
		"rejected":   rejected,
		"skipped":    skipped,
		"fileSize":   fStat.Size(),
		"resultFile": encodedSummary,
	}
	outputJSON, _ := json.Marshal(output)
	out := datatypes.JSON(outputJSON)
	if err := db.GetOperationDao().UpdateOperationStatus(ow.db, &operation.TenantId, operation.Id, db.OperationStatusCompleted, &out, ""); err != nil {
		logging.Errorf("OperationWorker: Failed to mark employee import completed: %v", err)
		return
	}
	logging.Infof("OperationWorker: Employee import completed op=%s imported=%d rejected=%d skipped=%d", operation.Id, imported, rejected, skipped)

	// Send email to user who initiated the import
	initiatedByUserId, _ := inputData["initiatedByUserId"].(string)
	if initiatedByUserId != "" {
		// Get user details
		userRepo := db.NewUserRepository(ow.db)
		userUUID, err := uuid.Parse(initiatedByUserId)
		if err == nil {
			user, err := userRepo.GetByID(userUUID)
			if err == nil && user != nil {
				if err := ow.sendImportResultEmail(user.Email, resultBuf.Bytes(), imported, rejected, skipped, int64(totalRows)); err != nil {
					logging.Errorf("OperationWorker: Failed to send import result email: %v", err)
				}
			} else {
				logging.Errorf("OperationWorker: Failed to get user %s for email notification: %v", initiatedByUserId, err)
			}
		} else {
			logging.Errorf("OperationWorker: Invalid user ID %s: %v", initiatedByUserId, err)
		}
	} else {
		logging.Warnf("OperationWorker: No initiatedByUserId found in operation input, skipping email notification")
	}

	// Cleanup saved file to save space
	if err := os.Remove(filePath); err != nil {
		logging.Errorf("OperationWorker: Failed to cleanup imported file %s: %v", filePath, err)
	}
}

// processEmployeeExport processes a employee export operation
func (ow *OperationWorker) processEmployeeExport(operation *db.OperationData) {
	logging.Debugf("OperationWorker: Processing employee export for operation: %s", operation.Id)

	// Update status to processing
	if err := db.GetOperationDao().UpdateOperationStatus(ow.db, &operation.TenantId, operation.Id, db.OperationStatusProcessing, nil, ""); err != nil {
		logging.Errorf("OperationWorker: Failed to update operation status to processing: %v", err)
		return
	}

	// Parse input
	var inputData map[string]interface{}
	if err := json.Unmarshal(operation.Input, &inputData); err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to parse input data: %v", err))
		return
	}

	adminEmail, ok := inputData["email"].(string)
	if !ok {
		logging.Errorf("OperationWorker: Invalid or missing email parameter")
		ow.markOperationFailed(operation, "Invalid or missing email parameter")
		return
	}

	filter := map[string]interface{}{}
	department, ok := inputData["department"].(string)
	if ok {
		filter["department"] = department
	} else {
		logging.Errorf("OperationWorker: Invalid or missing department parameter")
	}

	positionTitle, ok := inputData["positionTitle"].(string)
	if ok {
		filter["positionTitle"] = positionTitle
	} else {
		logging.Errorf("OperationWorker: Invalid or missing positionTitle parameter")
	}

	employeeGroupId, ok := inputData["employeeGroupId"].(string)
	if ok {
		filter["employeeGroupId"] = employeeGroupId
	} else {
		logging.Errorf("OperationWorker: Invalid or missing employeeGroupId parameter")
	}

	managerEmployeeId, ok := inputData["managerEmployeeId"].(string)
	if ok {
		filter["managerEmployeeId"] = managerEmployeeId
	} else {
		logging.Errorf("OperationWorker: Invalid or missing managerEmployeeId parameter")
	}
	logging.Infof("OperationWorker(not used): Filter: %v", filter)

	// Get employees using new repository
	employeeModels, err := db.GetEmployeesByTenant(ow.db, operation.TenantId)
	if err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to get employees: %v", err))
		return
	}

	// Convert to EmployeeData format
	employees := make([]*db.EmployeeData, 0, len(employeeModels))
	for i := range employeeModels {
		employees = append(employees, db.EmployeeToData(&employeeModels[i]))
	}

	logging.Infof("OperationWorker: Found %d employees for export", len(employees))

	// Generate Excel file with batch processing
	filePath, err := ow.generateEmployeeCourseReport(operation.TenantId, employees)
	if err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to generate report: %v", err))
		return
	}

	// Send email with attachment
	if err := ow.sendReportEmail(adminEmail, filePath); err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to send email: %v", err))
		// Clean up file
		os.Remove(filePath)
		return
	}

	// Mark operation as completed
	output := map[string]interface{}{
		"totalEmployees": len(employees),
		"reportSent":     true,
		"emailSentTo":    adminEmail,
	}
	outputJSON, _ := json.Marshal(output)
	out := datatypes.JSON(outputJSON)
	if err := db.GetOperationDao().UpdateOperationStatus(ow.db, &operation.TenantId, operation.Id, db.OperationStatusCompleted, &out, ""); err != nil {
		logging.Errorf("OperationWorker: Failed to mark employee export completed: %v", err)
	}

	// Clean up file
	os.Remove(filePath)

	logging.Infof("OperationWorker: Employee export completed op=%s employees=%d", operation.Id, len(employees))
}

// EmployeeCourseData represents course assignment and progress for an employee
type EmployeeCourseData struct {
	CourseName string
	Status     string // pending, inProgress, completed
	QuizScore  *int
}

// generateEmployeeCourseReport generates an Excel report with employee course data
func (ow *OperationWorker) generateEmployeeCourseReport(tenantID string, employees []*db.EmployeeData) (string, error) {
	xlsx := excelize.NewFile()
	defer xlsx.Close()

	sheetName := "Employee Course Report"
	index, err := xlsx.NewSheet(sheetName)
	if err != nil {
		return "", fmt.Errorf("failed to create sheet: %w", err)
	}
	xlsx.SetActiveSheet(index)
	xlsx.DeleteSheet("Sheet1")

	const batchSize = 100 // Process 100 employees at a time

	// First pass: determine maximum number of courses across all employees by querying employee_assigned_courses
	logging.Infof("OperationWorker: Calculating maximum courses across %d employees", len(employees))

	// Collect all employee IDs
	employeeIDs := make([]string, len(employees))
	for i, emp := range employees {
		employeeIDs[i] = emp.Id
	}

	// Query to get course count per employee
	type EmployeeCourseCount struct {
		EmployeeID  string
		CourseCount int
	}

	var courseCounts []EmployeeCourseCount
	if err := ow.db.Table("employee_assigned_courses").
		Select("employee_id, COUNT(*) as course_count").
		Where("employee_id IN ? AND tenant_id = ?", employeeIDs, tenantID).
		Group("employee_id").
		Find(&courseCounts).Error; err != nil {
		logging.Errorf("OperationWorker: Failed to get course counts: %v", err)
		// Continue with 0 as default
	}

	// Find maximum
	maxCourses := 0
	for _, count := range courseCounts {
		if count.CourseCount > maxCourses {
			maxCourses = count.CourseCount
		}
	}

	logging.Infof("OperationWorker: Maximum courses per employee: %d", maxCourses)

	// Build header row
	headers := []string{
		"Name", "Email", "Title", "Department", "Group", "Manager Email",
		"Number of Assigned Courses", "Number of Courses in Progress", "Number of Courses Completed",
	}

	// Add dynamic course headers
	for i := 1; i <= maxCourses; i++ {
		headers = append(headers, fmt.Sprintf("Course %d Name", i))
		headers = append(headers, fmt.Sprintf("Course %d Status", i))
		headers = append(headers, fmt.Sprintf("Course %d Score", i))
	}

	// Write headers
	for colIdx, header := range headers {
		cell, _ := excelize.CoordinatesToCellName(colIdx+1, 1)
		xlsx.SetCellValue(sheetName, cell, header)
	}

	// Apply header styling
	headerStyle, _ := xlsx.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true, Size: 11, Color: "#FFFFFF"},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"#4472C4"}, Pattern: 1},
		Border: []excelize.Border{
			{Type: "left", Color: "#000000", Style: 1},
			{Type: "top", Color: "#000000", Style: 1},
			{Type: "right", Color: "#000000", Style: 1},
			{Type: "bottom", Color: "#000000", Style: 1},
		},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	endCol, _ := excelize.CoordinatesToCellName(len(headers), 1)
	xlsx.SetCellStyle(sheetName, "A1", endCol, headerStyle)

	// Second pass: write employee data in batches
	logging.Infof("OperationWorker: Writing employee data in batches")
	rowIdx := 2
	lastProgressUpdate := time.Now()

	for i := 0; i < len(employees); i += batchSize {
		end := i + batchSize
		if end > len(employees) {
			end = len(employees)
		}
		batch := employees[i:end]

		// Fetch course data for this batch
		batchCourseData, err := ow.fetchBatchCourseData(tenantID, batch)
		if err != nil {
			logging.Errorf("OperationWorker: Failed to fetch course data for batch: %v", err)
			// Continue with empty course data
			batchCourseData = make(map[string][]EmployeeCourseData)
		}

		// Write each employee row
		for _, emp := range batch {
			if err := ow.writeEmployeeRow(xlsx, sheetName, rowIdx, emp, batchCourseData[emp.Id], tenantID); err != nil {
				logging.Errorf("OperationWorker: Failed to write employee row: %v", err)
				continue
			}
			rowIdx++
		}

		// Update progress periodically
		if time.Since(lastProgressUpdate) > 2*time.Second {
			logging.Infof("OperationWorker: Processed %d/%d employees", end, len(employees))
			lastProgressUpdate = time.Now()
		}
	}

	logging.Infof("OperationWorker: Finished writing %d employee rows", len(employees))

	// Auto-fit columns
	for colIdx := 1; colIdx <= len(headers); colIdx++ {
		col, _ := excelize.ColumnNumberToName(colIdx)
		xlsx.SetColWidth(sheetName, col, col, 15)
	}

	// Save to temporary file
	tmpDir := os.Getenv("PHISH_SHARED_DIR")
	if tmpDir == "" {
		tmpDir = "/tmp/phishsheriff"
	}
	tmpDir = fmt.Sprintf("%s/exports/%s", tmpDir, tenantID)
	if err := os.MkdirAll(tmpDir, 0o755); err != nil {
		logging.Errorf("Failed to create shared export dir: %v", err)
		// Fallback to /tmp if /shared not writable
		tmpDir = fmt.Sprintf("/tmp/phishsheriff/exports/%s", tenantID)
		if err2 := os.MkdirAll(tmpDir, 0o755); err2 != nil {
			return "", fmt.Errorf("failed to create temp directory (fallback also failed): %w", err2)
		}
	}

	filePath := fmt.Sprintf("%s/employee_course_report_%d.xlsx", tmpDir, time.Now().UnixNano())
	if err := xlsx.SaveAs(filePath); err != nil {
		return "", fmt.Errorf("failed to save Excel file: %w", err)
	}

	logging.Infof("OperationWorker: Excel file saved to %s", filePath)
	return filePath, nil
}

// writeEmployeeRow writes a single employee's data to the Excel sheet
func (ow *OperationWorker) writeEmployeeRow(xlsx *excelize.File, sheetName string, rowIdx int, emp *db.EmployeeData, courses []EmployeeCourseData, tenantID string) error {
	// Get employee group name
	groupName := ""
	if emp.EmployeeGroupId != "" {
		groupUUID, err := uuid.Parse(emp.EmployeeGroupId)
		if err == nil {
			groupRepo := db.NewEmployeeGroupRepository(ow.db)
			group, err := groupRepo.GetByID(groupUUID)
			if err == nil && group != nil {
				groupName = group.Name
			}
		}
	}

	// Calculate course statistics
	numAssigned := len(courses)
	numInProgress := 0
	numCompleted := 0
	for _, course := range courses {
		if course.Status == "inProgress" {
			numInProgress++
		} else if course.Status == "completed" {
			numCompleted++
		}
	}

	// Write basic employee info
	colIdx := 1
	cell, _ := excelize.CoordinatesToCellName(colIdx, rowIdx)
	xlsx.SetCellValue(sheetName, cell, emp.Name)
	colIdx++
	cell, _ = excelize.CoordinatesToCellName(colIdx, rowIdx)
	xlsx.SetCellValue(sheetName, cell, emp.Email)
	colIdx++
	cell, _ = excelize.CoordinatesToCellName(colIdx, rowIdx)
	xlsx.SetCellValue(sheetName, cell, emp.PositionTitle)
	colIdx++
	cell, _ = excelize.CoordinatesToCellName(colIdx, rowIdx)
	xlsx.SetCellValue(sheetName, cell, emp.Department)
	colIdx++
	cell, _ = excelize.CoordinatesToCellName(colIdx, rowIdx)
	xlsx.SetCellValue(sheetName, cell, groupName)
	colIdx++
	cell, _ = excelize.CoordinatesToCellName(colIdx, rowIdx)
	xlsx.SetCellValue(sheetName, cell, "") // ManagerEmail not in EmployeeData schema
	colIdx++
	cell, _ = excelize.CoordinatesToCellName(colIdx, rowIdx)
	xlsx.SetCellValue(sheetName, cell, numAssigned)
	colIdx++
	cell, _ = excelize.CoordinatesToCellName(colIdx, rowIdx)
	xlsx.SetCellValue(sheetName, cell, numInProgress)
	colIdx++
	cell, _ = excelize.CoordinatesToCellName(colIdx, rowIdx)
	xlsx.SetCellValue(sheetName, cell, numCompleted)
	colIdx++

	// Write course details
	for _, course := range courses {
		cell, _ = excelize.CoordinatesToCellName(colIdx, rowIdx)
		xlsx.SetCellValue(sheetName, cell, course.CourseName)
		colIdx++
		cell, _ = excelize.CoordinatesToCellName(colIdx, rowIdx)
		xlsx.SetCellValue(sheetName, cell, course.Status)
		colIdx++
		cell, _ = excelize.CoordinatesToCellName(colIdx, rowIdx)
		if course.QuizScore != nil {
			xlsx.SetCellValue(sheetName, cell, *course.QuizScore)
		} else {
			xlsx.SetCellValue(sheetName, cell, "N/A")
		}
		colIdx++
	}

	return nil
}

// fetchBatchCourseData fetches course data for a batch of employees
func (ow *OperationWorker) fetchBatchCourseData(tenantID string, employees []*db.EmployeeData) (map[string][]EmployeeCourseData, error) {
	result := make(map[string][]EmployeeCourseData)

	if len(employees) == 0 {
		return result, nil
	}

	// Collect all employee IDs
	employeeIDs := make([]string, len(employees))
	for i, emp := range employees {
		employeeIDs[i] = emp.Id
	}

	// Query employee_assigned_courses table for course assignments
	type EmployeeCourseAssignment struct {
		ID         string
		EmployeeID string
		CourseID   string
		TenantID   string
	}

	var assignments []EmployeeCourseAssignment
	if err := ow.db.Table("employee_assigned_courses").
		Where("employee_id IN ? AND tenant_id = ?", employeeIDs, tenantID).
		Select("id, employee_id, course_id, tenant_id").
		Find(&assignments).Error; err != nil {
		return result, fmt.Errorf("failed to fetch course assignments: %w", err)
	}

	// Get unique course IDs
	courseIDMap := make(map[string]bool)
	for _, assignment := range assignments {
		courseIDMap[assignment.CourseID] = true
	}

	courseIDs := make([]string, 0, len(courseIDMap))
	for courseID := range courseIDMap {
		courseIDs = append(courseIDs, courseID)
	}

	// Fetch course names
	type CourseInfo struct {
		ID   string
		Name string
	}

	courseNames := make(map[string]string)
	if len(courseIDs) > 0 {
		var courses []CourseInfo
		if err := ow.db.Table("courses").
			Where("id IN ?", courseIDs).
			Select("id, name").
			Find(&courses).Error; err != nil {
			logging.Errorf("OperationWorker: Failed to fetch course names: %v", err)
		} else {
			for _, course := range courses {
				courseNames[course.ID] = course.Name
			}
		}
	}

	// Fetch progress data for all employees
	type EpisodeProgressData struct {
		EmployeeID       string
		EpisodeID        string
		CourseID         string
		CompletedSeconds int
		QuizScore        *int
		QuizPassed       *bool
	}

	var progressData []EpisodeProgressData
	if len(courseIDs) > 0 {
		// Join with episodes to get course_id
		if err := ow.db.Table("employee_episode_progress").
			Select("employee_episode_progress.employee_id, employee_episode_progress.episode_id, employee_episode_progress.completed_seconds, employee_episode_progress.quiz_score, employee_episode_progress.quiz_passed, episodes.course_id").
			Joins("JOIN episodes ON episodes.id = employee_episode_progress.episode_id").
			Where("employee_episode_progress.employee_id IN ? AND employee_episode_progress.tenant_id = ?", employeeIDs, tenantID).
			Find(&progressData).Error; err != nil {
			logging.Errorf("OperationWorker: Failed to fetch progress data: %v", err)
		}
	}

	// Organize progress by employee and course
	type CourseProgress struct {
		HasProgress      bool
		CompletedEpisode bool
		QuizScore        *int
	}

	employeeCourseProgress := make(map[string]map[string]CourseProgress)
	for _, progress := range progressData {
		if _, exists := employeeCourseProgress[progress.EmployeeID]; !exists {
			employeeCourseProgress[progress.EmployeeID] = make(map[string]CourseProgress)
		}

		existing := employeeCourseProgress[progress.EmployeeID][progress.CourseID]
		existing.HasProgress = true
		if progress.CompletedSeconds > 0 {
			existing.CompletedEpisode = true
		}
		if progress.QuizScore != nil {
			existing.QuizScore = progress.QuizScore
		}
		employeeCourseProgress[progress.EmployeeID][progress.CourseID] = existing
	}

	// Build result
	for _, assignment := range assignments {
		courseName := courseNames[assignment.CourseID]
		if courseName == "" {
			courseName = "Unknown Course"
		}

		// Determine status
		status := "pending"
		var quizScore *int

		if progress, hasProgress := employeeCourseProgress[assignment.EmployeeID][assignment.CourseID]; hasProgress {
			if progress.CompletedEpisode {
				if progress.QuizScore != nil {
					status = "completed"
					quizScore = progress.QuizScore
				} else {
					status = "inProgress"
				}
			} else if progress.HasProgress {
				status = "inProgress"
			}
		}

		courseData := EmployeeCourseData{
			CourseName: courseName,
			Status:     status,
			QuizScore:  quizScore,
		}

		result[assignment.EmployeeID] = append(result[assignment.EmployeeID], courseData)
	}

	return result, nil
}

// sendReportEmail sends the generated report to the admin email
func (ow *OperationWorker) sendReportEmail(toEmail, filePath string) error {
	logging.Infof("OperationWorker: Sending report email to %s", toEmail)

	// Read file content
	fileContent, err := os.ReadFile(filePath)
	if err != nil {
		return fmt.Errorf("failed to read report file: %w", err)
	}

	// Get file name from path
	fileName := "employee_course_report.xlsx"
	if parts := strings.Split(filePath, "/"); len(parts) > 0 {
		fileName = parts[len(parts)-1]
	}

	// Create email with attachment
	smtpConfig := email.GetPhishSheriffSMTPConfig()
	sender := email.NewSMTPClient(smtpConfig)

	// Create HTML body
	htmlBody := `
<!DOCTYPE html>
<html>
<head>
	<style>
		body { font-family: Arial, sans-serif; line-height: 1.6; color: #333; }
		.container { max-width: 600px; margin: 0 auto; padding: 20px; }
		.header { background-color: #4472C4; color: white; padding: 20px; text-align: center; border-radius: 5px 5px 0 0; }
		.content { background-color: #f9f9f9; padding: 30px; border: 1px solid #ddd; border-radius: 0 0 5px 5px; }
		.button { display: inline-block; padding: 10px 20px; background-color: #4472C4; color: white; text-decoration: none; border-radius: 3px; margin-top: 15px; }
		.footer { margin-top: 20px; padding-top: 20px; border-top: 1px solid #ddd; font-size: 12px; color: #777; text-align: center; }
	</style>
</head>
<body>
	<div class="container">
		<div class="header">
			<h1>Employee Course Report</h1>
		</div>
		<div class="content">
			<p>Hello,</p>
			<p>Your employee course report has been generated successfully. The report includes the following information for all employees:</p>
			<ul>
				<li>Basic employee information (Name, Email, Title, Department, Group, Manager)</li>
				<li>Course statistics (Number of assigned, in-progress, and completed courses)</li>
				<li>Detailed course information (Course names, status, and quiz scores)</li>
			</ul>
			<p>The report is attached to this email as an Excel file. You can open it with Microsoft Excel, Google Sheets, or any compatible spreadsheet application.</p>
			<p><strong>File:</strong> ` + fileName + `</p>
			<p>If you have any questions or need assistance, please don't hesitate to reach out to our support team.</p>
		</div>
		<div class="footer">
			<p>&copy; 2025 PhishSheriff. All rights reserved.</p>
			<p>This is an automated message. Please do not reply to this email.</p>
		</div>
	</div>
</body>
</html>
`

	emailMsg := email.Email{
		From:    smtpConfig.From,
		To:      []string{toEmail},
		Subject: "Employee Course Report - Ready for Download",
		Body:    htmlBody,
		Attachments: []email.Attachment{
			{
				Filename: fileName,
				Content:  fileContent,
				MimeType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
			},
		},
	}

	if err := sender.Send(emailMsg); err != nil {
		return fmt.Errorf("failed to send email: %w", err)
	}

	logging.Infof("OperationWorker: Report email sent successfully to %s", toEmail)
	return nil
}

// sendImportResultEmail sends the import result Excel file to the tenant admin email
func (ow *OperationWorker) sendImportResultEmail(toEmail string, excelContent []byte, imported, rejected, skipped, totalRows int64) error {
	logging.Infof("OperationWorker: Sending import result email to %s", toEmail)

	// Create email with attachment
	smtpConfig := email.GetPhishSheriffSMTPConfig()
	sender := email.NewSMTPClient(smtpConfig)

	fileName := fmt.Sprintf("employee_import_results_%d.xlsx", time.Now().Unix())

	// Create HTML body
	htmlBody := fmt.Sprintf(`
<!DOCTYPE html>
<html>
<head>
	<style>
		body { font-family: Arial, sans-serif; line-height: 1.6; color: #333; }
		.container { max-width: 600px; margin: 0 auto; padding: 20px; }
		.header { background-color: #4472C4; color: white; padding: 20px; text-align: center; border-radius: 5px 5px 0 0; }
		.content { background-color: #f9f9f9; padding: 30px; border: 1px solid #ddd; border-radius: 0 0 5px 5px; }
		.stats { background-color: white; padding: 15px; border-radius: 5px; margin: 15px 0; }
		.stat-row { display: flex; justify-content: space-between; margin: 8px 0; padding: 8px; border-bottom: 1px solid #eee; }
		.stat-label { font-weight: bold; color: #555; }
		.stat-value { color: #4472C4; font-weight: bold; }
		.success { color: #28a745; }
		.warning { color: #ffc107; }
		.info { color: #17a2b8; }
		.footer { margin-top: 20px; padding-top: 20px; border-top: 1px solid #ddd; font-size: 12px; color: #777; text-align: center; }
	</style>
</head>
<body>
	<div class="container">
		<div class="header">
			<h1>Employee Import Complete</h1>
		</div>
		<div class="content">
			<p>Hello,</p>
			<p>Your employee import has been processed successfully. Here's a summary of the results:</p>
			
			<div class="stats">
				<div class="stat-row">
					<span class="stat-label">Total Rows Processed:</span>
					<span class="stat-value">%d</span>
				</div>
				<div class="stat-row">
					<span class="stat-label">Successfully Imported:</span>
					<span class="stat-value success">%d</span>
				</div>
				<div class="stat-row">
					<span class="stat-label">Skipped (Duplicates):</span>
					<span class="stat-value info">%d</span>
				</div>
				<div class="stat-row">
					<span class="stat-label">Rejected (Validation Errors):</span>
					<span class="stat-value warning">%d</span>
				</div>
			</div>

			<p>A detailed Excel file is attached to this email, containing:</p>
			<ul>
				<li>All processed employee records</li>
				<li>Import status for each employee (imported/skipped/rejected)</li>
				<li>Details for skipped entries (duplicate employees)</li>
				<li>Error messages for rejected entries</li>
			</ul>
			
			<p><strong>Attached File:</strong> %s</p>
			
			<p>You can open this Excel file with Microsoft Excel, Google Sheets, or any compatible spreadsheet application to review the detailed results.</p>
			
			<p>If you have any questions or need assistance with the rejected entries, please don't hesitate to reach out to our support team.</p>
		</div>
		<div class="footer">
			<p>&copy; 2025 PhishSheriff. All rights reserved.</p>
			<p>This is an automated message. Please do not reply to this email.</p>
		</div>
	</div>
</body>
</html>
`, totalRows, imported, skipped, rejected, fileName)

	emailMsg := email.Email{
		From:    smtpConfig.From,
		To:      []string{toEmail},
		Subject: "Employee Import Results - Processing Complete",
		Body:    htmlBody,
		Attachments: []email.Attachment{
			{
				Filename: fileName,
				Content:  excelContent,
				MimeType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
			},
		},
	}

	if err := sender.Send(emailMsg); err != nil {
		return fmt.Errorf("failed to send email: %w", err)
	}

	logging.Infof("OperationWorker: Import result email sent successfully to %s", toEmail)
	return nil
}

// processEmployeeBulkAssign processes bulk assignment of employees to groups
func (ow *OperationWorker) processEmployeeBulkAssign(operation *db.OperationData) {
	logging.Debugf("OperationWorker: Processing employee bulk assign for operation: %s", operation.Id)

	// Update status to processing
	if err := db.GetOperationDao().UpdateOperationStatus(ow.db, &operation.TenantId, operation.Id, db.OperationStatusProcessing, nil, ""); err != nil {
		logging.Errorf("OperationWorker: Failed to update operation status to processing: %v", err)
		return
	}

	// Parse input
	var inputData map[string]interface{}
	if err := json.Unmarshal(operation.Input, &inputData); err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to parse input data: %v", err))
		return
	}

	// Extract employeeIds and employeeGroupIds from input
	employeeIdsRaw, ok := inputData["employeeIds"]
	if !ok {
		ow.markOperationFailed(operation, "Missing employeeIds in operation input")
		return
	}

	employeeGroupIdsRaw, ok := inputData["employeeGroupIds"]
	if !ok {
		ow.markOperationFailed(operation, "Missing employeeGroupIds in operation input")
		return
	}

	// Convert employeeIds to []uuid.UUID
	employeeIdsArray, ok := employeeIdsRaw.([]interface{})
	if !ok {
		ow.markOperationFailed(operation, "employeeIds must be an array")
		return
	}

	employeeGroupIdsArray, ok := employeeGroupIdsRaw.([]interface{})
	if !ok {
		ow.markOperationFailed(operation, "employeeGroupIds must be an array")
		return
	}

	if len(employeeIdsArray) == 0 {
		ow.markOperationFailed(operation, "employeeIds array cannot be empty")
		return
	}

	if len(employeeGroupIdsArray) == 0 {
		ow.markOperationFailed(operation, "employeeGroupIds array cannot be empty")
		return
	}

	// Parse tenant ID
	tenantUUID, err := uuid.Parse(operation.TenantId)
	if err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Invalid tenant ID: %v", err))
		return
	}

	// Convert employee IDs to UUIDs
	employeeUUIDs := make([]uuid.UUID, 0, len(employeeIdsArray))
	for _, idRaw := range employeeIdsArray {
		idStr, ok := idRaw.(string)
		if !ok {
			ow.markOperationFailed(operation, fmt.Sprintf("Invalid employee ID format: %v", idRaw))
			return
		}
		empUUID, err := uuid.Parse(idStr)
		if err != nil {
			ow.markOperationFailed(operation, fmt.Sprintf("Invalid employee ID: %s", idStr))
			return
		}
		employeeUUIDs = append(employeeUUIDs, empUUID)
	}

	// Convert group IDs to UUIDs
	groupUUIDs := make([]uuid.UUID, 0, len(employeeGroupIdsArray))
	for _, idRaw := range employeeGroupIdsArray {
		idStr, ok := idRaw.(string)
		if !ok {
			ow.markOperationFailed(operation, fmt.Sprintf("Invalid group ID format: %v", idRaw))
			return
		}
		groupUUID, err := uuid.Parse(idStr)
		if err != nil {
			ow.markOperationFailed(operation, fmt.Sprintf("Invalid group ID: %s", idStr))
			return
		}
		groupUUIDs = append(groupUUIDs, groupUUID)
	}

	// Verify employees belong to tenant
	employeeRepo := db.NewEmployeeRepository(ow.db)
	var employees []models.Employee
	if err := ow.db.Where("id IN ? AND tenant_id = ?", employeeUUIDs, tenantUUID).Find(&employees).Error; err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to verify employees: %v", err))
		return
	}

	if len(employees) != len(employeeUUIDs) {
		ow.markOperationFailed(operation, "Some employees not found or do not belong to tenant")
		return
	}

	// Verify groups belong to tenant
	var groups []models.EmployeeGroup
	if err := ow.db.Where("id IN ? AND tenant_id = ?", groupUUIDs, tenantUUID).Find(&groups).Error; err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to verify groups: %v", err))
		return
	}

	if len(groups) != len(groupUUIDs) {
		ow.markOperationFailed(operation, "Some groups not found or do not belong to tenant")
		return
	}

	// Assign employees to groups
	// If multiple groups, assign employees to all groups (each employee gets assigned to all specified groups)
	// If single group, assign all employees to that group
	assignedCount := 0
	failedCount := 0
	var failedEmployees []string

	if len(groupUUIDs) == 1 {
		// Single group: assign all employees to this group
		groupID := groupUUIDs[0]
		for _, empUUID := range employeeUUIDs {
			if err := employeeRepo.UpdateGroup(empUUID, &groupID); err != nil {
				logging.Errorf("OperationWorker: Failed to assign employee %s to group %s: %v", empUUID, groupID, err)
				failedCount++
				failedEmployees = append(failedEmployees, empUUID.String())
			} else {
				assignedCount++
			}
		}
	} else {
		// Multiple groups: assign each employee to all groups
		// This means updating each employee's group_id to the first group (or we could create a many-to-many relationship)
		// For now, we'll assign to the first group
		groupID := groupUUIDs[0]
		for _, empUUID := range employeeUUIDs {
			if err := employeeRepo.UpdateGroup(empUUID, &groupID); err != nil {
				logging.Errorf("OperationWorker: Failed to assign employee %s to group %s: %v", empUUID, groupID, err)
				failedCount++
				failedEmployees = append(failedEmployees, empUUID.String())
			} else {
				assignedCount++
			}
		}
	}

	// Prepare output
	output := map[string]interface{}{
		"totalEmployees":  len(employeeUUIDs),
		"totalGroups":     len(groupUUIDs),
		"assignedCount":   assignedCount,
		"failedCount":     failedCount,
		"failedEmployees": failedEmployees,
	}

	outputJSON, err := json.Marshal(output)
	if err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to marshal output: %v", err))
		return
	}

	// Update operation status
	outputData := datatypes.JSON(outputJSON)
	if failedCount > 0 {
		err = db.GetOperationDao().UpdateOperationStatus(ow.db, &operation.TenantId, operation.Id, db.OperationStatusCompleted, &outputData, fmt.Sprintf("Completed with %d failures", failedCount))
	} else {
		err = db.GetOperationDao().UpdateOperationStatus(ow.db, &operation.TenantId, operation.Id, db.OperationStatusCompleted, &outputData, "")
	}

	if err != nil {
		logging.Errorf("OperationWorker: Failed to update operation status: %v", err)
		return
	}

	logging.Infof("OperationWorker: Successfully completed bulk assign for operation: %s (assigned: %d, failed: %d)", operation.Id, assignedCount, failedCount)
}

// processEmployeeBulkDelete processes bulk deletion of employees
func (ow *OperationWorker) processEmployeeBulkDelete(operation *db.OperationData) {
	logging.Debugf("OperationWorker: Processing employee bulk delete for operation: %s", operation.Id)

	// Update status to processing
	if err := db.GetOperationDao().UpdateOperationStatus(ow.db, &operation.TenantId, operation.Id, db.OperationStatusProcessing, nil, ""); err != nil {
		logging.Errorf("OperationWorker: Failed to update operation status to processing: %v", err)
		return
	}

	// Parse input
	var inputData map[string]interface{}
	if err := json.Unmarshal(operation.Input, &inputData); err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to parse input data: %v", err))
		return
	}

	// Extract employeeIds from input
	employeeIdsRaw, ok := inputData["employeeIds"]
	if !ok {
		ow.markOperationFailed(operation, "Missing employeeIds in operation input")
		return
	}

	// Convert employeeIds to []uuid.UUID
	employeeIdsArray, ok := employeeIdsRaw.([]interface{})
	if !ok {
		ow.markOperationFailed(operation, "employeeIds must be an array")
		return
	}

	if len(employeeIdsArray) == 0 {
		ow.markOperationFailed(operation, "employeeIds array cannot be empty")
		return
	}

	// Parse tenant ID
	tenantUUID, err := uuid.Parse(operation.TenantId)
	if err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Invalid tenant ID: %v", err))
		return
	}

	// Convert employee IDs to UUIDs
	employeeUUIDs := make([]uuid.UUID, 0, len(employeeIdsArray))
	for _, idRaw := range employeeIdsArray {
		idStr, ok := idRaw.(string)
		if !ok {
			ow.markOperationFailed(operation, fmt.Sprintf("Invalid employee ID format: %v", idRaw))
			return
		}
		empUUID, err := uuid.Parse(idStr)
		if err != nil {
			ow.markOperationFailed(operation, fmt.Sprintf("Invalid employee ID: %s", idStr))
			return
		}
		employeeUUIDs = append(employeeUUIDs, empUUID)
	}

	// Verify employees belong to tenant
	var employees []models.Employee
	if err := ow.db.Where("id IN ? AND tenant_id = ?", employeeUUIDs, tenantUUID).Find(&employees).Error; err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to verify employees: %v", err))
		return
	}

	if len(employees) != len(employeeUUIDs) {
		ow.markOperationFailed(operation, "Some employees not found or do not belong to tenant")
		return
	}

	// Delete employees (soft delete)
	employeeRepo := db.NewEmployeeRepository(ow.db)
	deletedCount := 0
	failedCount := 0
	var failedEmployees []string

	for _, empUUID := range employeeUUIDs {
		if err := employeeRepo.Delete(empUUID); err != nil {
			logging.Errorf("OperationWorker: Failed to delete employee %s: %v", empUUID, err)
			failedCount++
			failedEmployees = append(failedEmployees, empUUID.String())
		} else {
			deletedCount++
		}
	}

	// Prepare output
	output := map[string]interface{}{
		"totalEmployees":  len(employeeUUIDs),
		"deletedCount":    deletedCount,
		"failedCount":     failedCount,
		"failedEmployees": failedEmployees,
	}

	outputJSON, err := json.Marshal(output)
	if err != nil {
		ow.markOperationFailed(operation, fmt.Sprintf("Failed to marshal output: %v", err))
		return
	}

	// Update operation status
	outputData := datatypes.JSON(outputJSON)
	if failedCount > 0 {
		err = db.GetOperationDao().UpdateOperationStatus(ow.db, &operation.TenantId, operation.Id, db.OperationStatusCompleted, &outputData, fmt.Sprintf("Completed with %d failures", failedCount))
	} else {
		err = db.GetOperationDao().UpdateOperationStatus(ow.db, &operation.TenantId, operation.Id, db.OperationStatusCompleted, &outputData, "")
	}

	if err != nil {
		logging.Errorf("OperationWorker: Failed to update operation status: %v", err)
		return
	}

	logging.Infof("OperationWorker: Successfully completed bulk delete for operation: %s (deleted: %d, failed: %d)", operation.Id, deletedCount, failedCount)
}

// writeImportResultRow writes a row to the import result Excel file
func (ow *OperationWorker) writeImportResultRow(xlsx *excelize.File, sheetName string, rowIdx int, name, email, status, message string) {
	cell, _ := excelize.CoordinatesToCellName(1, rowIdx)
	xlsx.SetCellValue(sheetName, cell, name)

	cell, _ = excelize.CoordinatesToCellName(2, rowIdx)
	xlsx.SetCellValue(sheetName, cell, email)

	cell, _ = excelize.CoordinatesToCellName(3, rowIdx)
	xlsx.SetCellValue(sheetName, cell, status)

	cell, _ = excelize.CoordinatesToCellName(4, rowIdx)
	xlsx.SetCellValue(sheetName, cell, message)
}
