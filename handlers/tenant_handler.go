package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/email"
	"phishsheriff/common/logging"
	"phishsheriff/common/models"
	openapi "phishsheriff/common/openapi/generated-server/go"
	"phishsheriff/common/utils"
	"phishsheriff/common/validation"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// TenantsGet - List tenants
func (s *DefaultAPIService) TenantsGet(ctx context.Context) (openapi.ImplResponse, error) {
	logging.Debug("TenantsGet endpoint called")
	//only super admin can see all the tenants
	//authorization is handled in the middleware

	tenants, err := db.GetAllTenantsExceptSuperAdmin(s.DB)
	if err != nil {
		logging.Errorf("Failed to get tenants: %v", err)
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	logging.Debugf("Retrieved %d tenants from database", len(tenants))

	return openapi.Response(200, tenants), nil
}
func (s *DefaultAPIService) TenantsPost(ctx context.Context, tenantsGet200ResponseInner openapi.TenantsGet200ResponseInner) (openapi.ImplResponse, error) {
	logging.Debugf("TenantsPost endpoint called for tenant: %s", tenantsGet200ResponseInner.Name)
	// 1. Normalize and validate admin user
	tenantsGet200ResponseInner.AdminUser.Email = validation.NormalizeEmail(tenantsGet200ResponseInner.AdminUser.Email)
	tenantsGet200ResponseInner.AdminUser.FirstName = validation.FormatName(tenantsGet200ResponseInner.AdminUser.FirstName)
	tenantsGet200ResponseInner.AdminUser.LastName = validation.FormatName(tenantsGet200ResponseInner.AdminUser.LastName)
	logging.Debugf("Normalized admin user: %s %s (%s)", tenantsGet200ResponseInner.AdminUser.FirstName, tenantsGet200ResponseInner.AdminUser.LastName, tenantsGet200ResponseInner.AdminUser.Email)

	if err := validation.ValidateAdminUser(tenantsGet200ResponseInner.AdminUser); err != nil {
		logging.Errorf("Admin user validation failed: %v", err)
		return openapi.Response(http.StatusBadRequest, map[string]string{
			"error": err.Error(),
		}), nil
	}

	// 2. Validate tenant name
	if err := validation.ValidateName(tenantsGet200ResponseInner.Name); err != nil {
		logging.Errorf("Tenant name validation failed: %v", err)
		return openapi.Response(http.StatusBadRequest, map[string]string{
			"error": "invalid tenant name: " + err.Error(),
		}), nil
	}

	// 2.1. Prevent creating tenant with name "PhishSheriff"
	if strings.EqualFold(tenantsGet200ResponseInner.Name, "PhishSheriff") {
		logging.Errorf("Attempt to create tenant with reserved name: %s", tenantsGet200ResponseInner.Name)
		return openapi.Response(http.StatusBadRequest, map[string]string{
			"error": "tenant name 'PhishSheriff' is reserved and cannot be used",
		}), nil
	}

	logging.Debugf("Tenant name validation passed: %s", tenantsGet200ResponseInner.Name)

	var newTenant models.Tenant
	newTenant.Name = tenantsGet200ResponseInner.Name
	newTenant.IsActive = true
	newTenant.SupportedDomains = tenantsGet200ResponseInner.SupportedDomains
	newTenant.SubscriptionID = "default" // Set a default subscription ID
	newTenant.EmployeeCount = 0
	newTenant.IsTemplateUpdateAvailable = false

	if len(tenantsGet200ResponseInner.SupportedDomains) == 0 {
		logging.Errorf("No supported domains provided for tenant: %s", tenantsGet200ResponseInner.Name)
		return openapi.Response(http.StatusBadRequest, map[string]string{
			"error": "at least one supported domain is required",
		}), nil
	}
	logging.Debugf("Supported domains validation passed: %v", tenantsGet200ResponseInner.SupportedDomains)

	// Generate secure password for admin user
	adminPassword, err := utils.GenerateSecurePassword()
	if err != nil {
		logging.Errorf("Failed to generate admin password: %v", err)
		return openapi.Response(http.StatusInternalServerError, map[string]string{
			"error": "failed to generate password: " + err.Error(),
		}), nil
	}
	logging.Debug("Successfully generated secure password for admin user")

	adminUser := models.User{
		Email:     tenantsGet200ResponseInner.AdminUser.Email,
		FirstName: tenantsGet200ResponseInner.AdminUser.FirstName,
		LastName:  tenantsGet200ResponseInner.AdminUser.LastName,
		Role:      models.RoleAdmin,
		Password:  adminPassword,
		TenantID:  &newTenant.ID,
		IsActive:  true,
	}

	splits := strings.Split(tenantsGet200ResponseInner.AdminUser.Email, "@")
	if len(splits) != 2 {
		logging.Errorf("Invalid email format: %s", tenantsGet200ResponseInner.AdminUser.Email)
		return openapi.Response(http.StatusBadRequest, map[string]string{
			"error": "invalid email: " + tenantsGet200ResponseInner.AdminUser.Email,
		}), nil
	}
	emailDomain := splits[1]
	logging.Debugf("Extracted email domain: %s", emailDomain)
	if !utils.Contains(tenantsGet200ResponseInner.SupportedDomains, emailDomain) {
		logging.Errorf("Email domain %s not in supported domains: %v", emailDomain, tenantsGet200ResponseInner.SupportedDomains)
		return openapi.Response(http.StatusBadRequest, map[string]string{
			"error": "email domain not supported for this tenant",
		}), nil
	}
	logging.Debugf("Email domain validation passed: %s", emailDomain)

	// 3. Check if admin email exists
	userRepo := db.NewUserRepository(s.DB)
	allUsers, err := userRepo.GetAll()
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	for _, u := range allUsers {
		if strings.EqualFold(u.Email, adminUser.Email) {
			return openapi.Response(http.StatusBadRequest, map[string]string{
				"error": "admin email already in use",
			}), nil
		}
	}

	// 4. Create tenant
	err = db.CreateTenant(s.DB, &newTenant)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// 5. Create admin user
	err = userRepo.Create(&adminUser)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// 5.2. Send welcome email with login credentials
	emailData := email.WelcomeEmailData{
		FirstName: adminUser.FirstName,
		LastName:  adminUser.LastName,
		Email:     adminUser.Email,
		Password:  adminPassword,
		LoginURL:  "https://console.phishsheriff.com",
	}

	if err := email.SendWelcomeEmail(emailData); err != nil {
		// Log the error but don't fail the tenant creation
		fmt.Printf("Warning: Failed to send welcome email to %s: %v\n", adminUser.Email, err)
	}

	tenantIdStr := newTenant.ID.String()

	// 6. Create default employee group
	groupName := utils.GetDefaultTenantObjectName(newTenant.Name)
	groupRepo := db.NewEmployeeGroupRepository(s.DB)
	employeeGroup := &models.EmployeeGroup{
		TenantID: newTenant.ID,
		Name:     groupName,
		Status:   "active",
		IsActive: true,
	}
	err = groupRepo.Create(employeeGroup)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	systemLandingPages, err := db.GetLandingPageDao().GetDataMany(s.DB, &utils.SuperAdminTenantId, nil)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	var systemToUserLandingPageMap = map[string]string{}
	for _, systemLandingPage := range systemLandingPages {
		originalId := systemLandingPage.Id
		systemLandingPage.Id = "" // we don't want to use the system landing page id
		systemLandingPage.TenantId = tenantIdStr
		err = db.GetLandingPageDao().Create(s.DB, &tenantIdStr, systemLandingPage)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
		systemToUserLandingPageMap[originalId] = systemLandingPage.Id
	}

	// 8. Create default simulation profile
	simulationProfile := db.SimulationProfileData{
		Name:                   newTenant.Name + " Default",
		Description:            "Default simulation profile",
		MinSimulationInterval:  7,
		MaxSimulationFrequency: 4,
		State:                  "ready",
		IsActive:               false,
		Intensity:              "moderate",
		StartDate:              time.Now().Unix(),
		EmployeeGroupIds:       []string{employeeGroup.ID.String()},
		TenantId:               tenantIdStr,
	}

	err = db.GetSimulationProfileDao().Create(s.DB, &tenantIdStr, &simulationProfile)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	//Create default training profile
	tenantUUID, err := uuid.Parse(tenantIdStr)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	description := newTenant.Name + " Default"
	trainingProfile := &models.TrainingProfile{
		TenantID:    tenantUUID,
		Name:        newTenant.Name + " Default",
		Description: &description,
		IsActive:    false, // Default profile is inactive until courses are assigned
	}
	trainingProfileRepo := db.NewTrainingProfileRepository(s.DB)
	err = trainingProfileRepo.Create(trainingProfile)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Associate default employee group with the training profile
	err = trainingProfileRepo.AddGroup(trainingProfile.ID, employeeGroup.ID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	//Set template update available for all tenants

	return openapi.Response(http.StatusCreated, newTenant), nil
}

// TenantsIdGet - Get tenant by ID
func (s *DefaultAPIService) TenantsIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	var tenant models.Tenant
	err := s.DB.Where("id = ?", id).First(&tenant).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, nil), nil
		}
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	return openapi.Response(200, tenant), nil
}

// TenantsIdPut - Update tenant
func (s *DefaultAPIService) TenantsIdPut(ctx context.Context, id string, tenantsGet200ResponseInner openapi.TenantsGet200ResponseInner) (openapi.ImplResponse, error) {
	// Fetch the existing tenant
	existingTenant, err := db.GetTenantByID(s.DB, id)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	// Update fields (only allow updatable fields)
	if tenantsGet200ResponseInner.Name != "" {
		// Prevent updating tenant name to "PhishSheriff"
		if strings.EqualFold(tenantsGet200ResponseInner.Name, "PhishSheriff") {
			logging.Errorf("Attempt to update tenant name to reserved name: %s", tenantsGet200ResponseInner.Name)
			return openapi.Response(http.StatusBadRequest, map[string]string{
				"error": "tenant name 'PhishSheriff' is reserved and cannot be used",
			}), nil
		}
		existingTenant.Name = tenantsGet200ResponseInner.Name
	}

	if len(tenantsGet200ResponseInner.SupportedDomains) > 0 {
		existingTenant.SupportedDomains = tenantsGet200ResponseInner.SupportedDomains
	}
	// Add more fields as needed

	// Save the updated tenant
	err = db.UpdateTenant(s.DB, existingTenant)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to update tenant",
			Code:    http.StatusInternalServerError,
		}), err
	}

	return openapi.Response(http.StatusOK, existingTenant), nil
}

// TenantsIdDelete - Delete tenant
func (s *DefaultAPIService) TenantsIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {

	//Validate that the tenant is not the super admin tenant
	if id == utils.SuperAdminTenantId {
		return openapi.Response(http.StatusForbidden, openapi.ModelError{
			Message: "cannot delete super admin tenant",
			Code:    http.StatusForbidden,
		}), nil
	}

	//Cleanup all employees
	idUUID, _ := uuid.Parse(id)
	empRepo := db.NewEmployeeRepository(s.DB)
	err := empRepo.DeleteByTenant(idUUID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	//Cleanup all phishing profiles
	phishingProfiles, err := db.GetSimulationProfileDao().GetDataMany(s.DB, &id, nil)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	for _, phishingProfile := range phishingProfiles {
		err = db.GetSimulationProfileDao().Delete(s.DB, nil, phishingProfile.Id)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
	}

	//Cleanup all email templates
	emailTemplates, err := db.GetEmailTemplateDao().GetDataMany(s.DB, &id, nil)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	for _, emailTemplate := range emailTemplates {
		err = db.GetEmailTemplateDao().Delete(s.DB, nil, emailTemplate.Id)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
	}

	//Cleanup all employee groups
	groupRepo := db.NewEmployeeGroupRepository(s.DB)
	employeeGroups, err := groupRepo.GetByTenant(idUUID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	for _, employeeGroup := range employeeGroups {
		err = groupRepo.Delete(employeeGroup.ID)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
	}

	//Cleanup all users
	userRepo := db.NewUserRepository(s.DB)
	tenantUUID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), err
	}
	users, err := userRepo.GetByTenant(tenantUUID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	for _, user := range users {
		err = userRepo.Delete(user.ID)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
	}

	//Delete all simulation events
	simulationEvents, err := db.GetSimulationEventDao().GetDataMany(s.DB, &id, nil)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	for _, simulationEvent := range simulationEvents {
		err = db.GetSimulationEventDao().Delete(s.DB, nil, simulationEvent.Id)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
	}

	//delete all password reset tokens

	tokenRepo := db.GetPasswordResetTokenRepository()
	passwordResetTokens, err := tokenRepo.ListTokensByTenant(s.DB, idUUID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}
	for _, passwordResetToken := range passwordResetTokens {
		if err := tokenRepo.DeleteTokenByIDUnscoped(s.DB, passwordResetToken.ID); err != nil {
			return openapi.Response(http.StatusInternalServerError, nil), err
		}
	}

	//delete all otp tokens
	otpRepo := db.GetOTPTokenRepository()
	if _, err := otpRepo.DeleteAllOTPsByTenant(s.DB, tenantUUID); err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	//Delete the tenant
	err = s.DB.Where("id = ?", id).Delete(&models.Tenant{}).Error
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, nil), err
	}

	return openapi.Response(204, nil), nil
}
