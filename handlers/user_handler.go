package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"phishsheriff/common/db"
	"phishsheriff/common/email"
	"phishsheriff/common/middleware"
	"phishsheriff/common/models"
	openapi "phishsheriff/common/openapi/generated-server/go"
	"phishsheriff/common/utils"
	"phishsheriff/common/validation"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// UsersGet - List users
func (s *DefaultAPIService) UsersGet(ctx context.Context) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	userRepo := db.NewUserRepository(s.DB)
	var users []models.User

	if tenantID == utils.SuperAdminTenantId {
		// PhishSheriff super admin can see all users
		users, err = userRepo.GetAll()
	} else {
		// Regular tenant admin can only see users from their tenant
		tenantUUID, err := uuid.Parse(tenantID)
		if err != nil {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Invalid tenant ID",
				Code:    400,
			}), err
		}
		users, err = userRepo.GetByTenant(tenantUUID)
	}

	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to retrieve users",
			Code:    500,
		}), err
	}

	// Convert models.User to openapi response format
	var responseUsers []openapi.UsersGet200ResponseInner
	for _, user := range users {
		responseUser := openapi.UsersGet200ResponseInner{
			Id:        user.ID.String(),
			Email:     user.Email,
			FirstName: user.FirstName,
			LastName:  user.LastName,
			Role:      string(user.Role),
			IsActive:  user.IsActive,
			TenantId:  user.TenantID.String(),
		}
		responseUsers = append(responseUsers, responseUser)
	}

	return openapi.Response(200, responseUsers), nil
}

// UsersPost - Create a new user under tenant
func (s *DefaultAPIService) UsersPost(ctx context.Context, newUser openapi.UsersGet200ResponseInner) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Normalize and format input
	newUser.Email = validation.NormalizeEmail(newUser.Email)
	newUser.FirstName = validation.FormatName(newUser.FirstName)
	newUser.LastName = validation.FormatName(newUser.LastName)

	// Validate user fields
	if err := validation.ValidateUser(newUser); err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    400,
		}), nil
	}

	// Parse tenant ID
	tenantUUID, err := uuid.Parse(tenantID)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid tenant ID",
			Code:    400,
		}), err
	}

	userRepo := db.NewUserRepository(s.DB)

	// Email uniqueness check (case-insensitive)
	exists, err := userRepo.ExistsByEmail(newUser.Email)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to check existing users",
			Code:    500,
		}), err
	}
	if exists {
		return openapi.Response(http.StatusConflict, openapi.ModelError{
			Message: "A user with this email already exists",
			Code:    409,
		}), nil
	}

	// Generate password if not provided
	userPassword := newUser.Password
	if userPassword == "" {
		generatedPassword, err := utils.GenerateSecurePassword()
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
				Message: "Failed to generate password: " + err.Error(),
				Code:    500,
			}), nil
		}
		userPassword = generatedPassword
	}

	// Create user model
	user := models.User{
		TenantID:  &tenantUUID,
		Email:     newUser.Email,
		Password:  userPassword,
		FirstName: newUser.FirstName,
		LastName:  newUser.LastName,
		Role:      models.RoleAdmin, // Default to admin role for tenant users
		IsActive:  true,
	}

	// Save user
	err = userRepo.Create(&user)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to create user",
			Code:    500,
		}), err
	}

	// Send welcome email with login credentials
	emailData := email.WelcomeEmailData{
		FirstName: user.FirstName,
		LastName:  user.LastName,
		Email:     user.Email,
		Password:  userPassword,
		LoginURL:  "https://console.phishsheriff.com",
	}

	if err := email.SendWelcomeEmail(emailData); err != nil {
		// Log the error but don't fail the user creation
		fmt.Printf("Warning: Failed to send welcome email to %s: %v\n", user.Email, err)
	}

	// Convert to response format
	responseUser := openapi.UsersGet200ResponseInner{
		Id:        user.ID.String(),
		Email:     user.Email,
		FirstName: user.FirstName,
		LastName:  user.LastName,
		Role:      string(user.Role),
		IsActive:  user.IsActive,
		TenantId:  user.TenantID.String(),
	}

	return openapi.Response(http.StatusCreated, responseUser), nil
}

// UsersIdGet - Get user
func (s *DefaultAPIService) UsersIdGet(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse user ID
	userUUID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid user ID",
			Code:    400,
		}), err
	}

	userRepo := db.NewUserRepository(s.DB)
	var user *models.User

	if tenantID == utils.SuperAdminTenantId {
		// PhishSheriff super admin can see any user
		user, err = userRepo.GetByID(userUUID)
	} else {
		// Regular tenant admin can only see users from their tenant
		tenantUUID, err := uuid.Parse(tenantID)
		if err != nil {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Invalid tenant ID",
				Code:    400,
			}), err
		}
		user, err = userRepo.GetByID(userUUID)
		if err == nil && user.TenantID != nil && *user.TenantID != tenantUUID {
			// User belongs to different tenant, return not found
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "User not found",
				Code:    404,
			}), nil
		}
	}

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "User not found",
				Code:    404,
			}), nil
		}
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to retrieve user",
			Code:    500,
		}), err
	}

	// Convert to response format
	responseUser := openapi.UsersGet200ResponseInner{
		Id:        user.ID.String(),
		Email:     user.Email,
		FirstName: user.FirstName,
		LastName:  user.LastName,
		Role:      string(user.Role),
		IsActive:  user.IsActive,
		TenantId:  user.TenantID.String(),
	}

	return openapi.Response(200, responseUser), nil
}

// UsersIdPut - Update user
func (s *DefaultAPIService) UsersIdPut(ctx context.Context, id string, updateUser openapi.UsersGet200ResponseInner) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse user ID
	userUUID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid user ID",
			Code:    400,
		}), err
	}

	userRepo := db.NewUserRepository(s.DB)

	// Get existing user
	var user *models.User
	if tenantID == utils.SuperAdminTenantId {
		// PhishSheriff super admin can update any user
		user, err = userRepo.GetByID(userUUID)
	} else {
		// Regular tenant admin can only update users from their tenant
		tenantUUID, err := uuid.Parse(tenantID)
		if err != nil {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Invalid tenant ID",
				Code:    400,
			}), err
		}
		user, err = userRepo.GetByID(userUUID)
		if err == nil && user.TenantID != nil && *user.TenantID != tenantUUID {
			// User belongs to different tenant, return not found
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "User not found",
				Code:    404,
			}), nil
		}
	}

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "User not found",
				Code:    404,
			}), nil
		}
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to retrieve user",
			Code:    500,
		}), err
	}

	// Normalize and format input
	if updateUser.Email != "" {
		updateUser.Email = validation.NormalizeEmail(updateUser.Email)
	}
	if updateUser.FirstName != "" {
		updateUser.FirstName = validation.FormatName(updateUser.FirstName)
	}
	if updateUser.LastName != "" {
		updateUser.LastName = validation.FormatName(updateUser.LastName)
	}

	// Validate user fields if provided
	if err := validation.ValidateUser(updateUser); err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: err.Error(),
			Code:    400,
		}), nil
	}

	// Check email uniqueness if email is being updated
	if updateUser.Email != "" && updateUser.Email != user.Email {
		exists, err := userRepo.ExistsByEmail(updateUser.Email)
		if err != nil {
			return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
				Message: "Failed to check existing users",
				Code:    500,
			}), err
		}
		if exists {
			return openapi.Response(http.StatusConflict, openapi.ModelError{
				Message: "A user with this email already exists",
				Code:    409,
			}), nil
		}
	}

	// Update user fields
	if updateUser.Email != "" {
		user.Email = updateUser.Email
	}
	if updateUser.FirstName != "" {
		user.FirstName = updateUser.FirstName
	}
	if updateUser.LastName != "" {
		user.LastName = updateUser.LastName
	}
	if updateUser.Password != "" {
		user.Password = updateUser.Password
	}
	if updateUser.Role != "" {
		user.Role = models.UserRole(updateUser.Role)
	}
	// Always update IsActive if provided
	user.IsActive = updateUser.IsActive

	// Save updated user
	err = userRepo.Update(user)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to update user",
			Code:    500,
		}), err
	}

	// Convert to response format
	responseUser := openapi.UsersGet200ResponseInner{
		Id:        user.ID.String(),
		Email:     user.Email,
		FirstName: user.FirstName,
		LastName:  user.LastName,
		Role:      string(user.Role),
		IsActive:  user.IsActive,
		TenantId:  user.TenantID.String(),
	}

	return openapi.Response(200, responseUser), nil
}

// UsersIdDelete - Delete user
func (s *DefaultAPIService) UsersIdDelete(ctx context.Context, id string) (openapi.ImplResponse, error) {
	_, tenantID, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(http.StatusUnauthorized, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Parse user ID
	userUUID, err := uuid.Parse(id)
	if err != nil {
		return openapi.Response(http.StatusBadRequest, openapi.ModelError{
			Message: "Invalid user ID",
			Code:    400,
		}), err
	}

	userRepo := db.NewUserRepository(s.DB)

	// Get existing user to verify ownership
	var user *models.User
	if tenantID == utils.SuperAdminTenantId {
		// PhishSheriff super admin can delete any user
		user, err = userRepo.GetByID(userUUID)
	} else {
		// Regular tenant admin can only delete users from their tenant
		tenantUUID, err := uuid.Parse(tenantID)
		if err != nil {
			return openapi.Response(http.StatusBadRequest, openapi.ModelError{
				Message: "Invalid tenant ID",
				Code:    400,
			}), err
		}
		user, err = userRepo.GetByID(userUUID)
		if err == nil && user.TenantID != nil && *user.TenantID != tenantUUID {
			// User belongs to different tenant, return not found
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "User not found",
				Code:    404,
			}), nil
		}
	}

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return openapi.Response(http.StatusNotFound, openapi.ModelError{
				Message: "User not found",
				Code:    404,
			}), nil
		}
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to retrieve user",
			Code:    500,
		}), err
	}

	// Perform soft delete
	err = userRepo.Delete(userUUID)
	if err != nil {
		return openapi.Response(http.StatusInternalServerError, openapi.ModelError{
			Message: "Failed to delete user",
			Code:    500,
		}), err
	}

	return openapi.Response(http.StatusNoContent, nil), nil
}
