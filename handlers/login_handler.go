package handlers

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v4"
	"github.com/google/uuid"

	"phishsheriff/common/db"
	"phishsheriff/common/email"
	"phishsheriff/common/logging"
	"phishsheriff/common/models"
	openapi "phishsheriff/common/openapi/generated-server/go"
	"phishsheriff/common/utils"
)

func generateJWTToken(user *models.User) (string, error) {
	tenantID := ""
	if user.TenantID != nil {
		tenantID = user.TenantID.String()
	}
	logging.Debugf("Generating JWT token for user: %s (tenant: %s, role: %s)", user.Email, tenantID, user.Role)
	token := jwt.New(jwt.SigningMethodHS256)
	claims := token.Claims.(jwt.MapClaims)

	claims["user"] = user.ID.String()
	claims["tenant"] = tenantID
	claims["role"] = string(user.Role)
	claims["exp"] = time.Now().Add(5 * time.Hour).Unix()
	claims["iat"] = time.Now().Unix()
	claims["iss"] = "Phish-Sheriff-SIM"
	claims["type"] = "access"
	// TODO: Get JWT secret from environment variable
	jwtSecret := "your-jwt-secret-key" // This should come from environment variables
	tokenString, err := token.SignedString([]byte(jwtSecret))
	if err != nil {
		logging.Errorf("Failed to sign JWT token: %v", err)
		return "", err
	}
	logging.Debug("Successfully generated JWT token")
	return tokenString, nil
}

func generateRefreshToken(user *models.User) (string, error) {
	tenantID := ""
	if user.TenantID != nil {
		tenantID = user.TenantID.String()
	}
	logging.Debugf("Generating refresh token for user: %s (tenant: %s)", user.Email, tenantID)
	token := jwt.New(jwt.SigningMethodHS256)
	claims := token.Claims.(jwt.MapClaims)

	claims["user"] = user.ID.String()
	claims["tenant"] = tenantID
	claims["role"] = string(user.Role)
	claims["exp"] = time.Now().Add(7 * 24 * time.Hour).Unix() // 7 days
	claims["iat"] = time.Now().Unix()
	claims["iss"] = "Phish-Sheriff-SIM"
	claims["type"] = "refresh"
	// TODO: Get JWT secret from environment variable
	jwtSecret := "your-jwt-secret-key" // This should come from environment variables
	tokenString, err := token.SignedString([]byte(jwtSecret))
	if err != nil {
		logging.Errorf("Failed to sign refresh token: %v", err)
		return "", err
	}
	logging.Debug("Successfully generated refresh token")
	return tokenString, nil
}

// LoginPost - User login with 2FA
func (s *DefaultAPIService) LoginPost(ctx context.Context, loginPostRequest openapi.LoginPostRequest) (openapi.ImplResponse, error) {
	logging.Debugf("Login attempt for email: %s", loginPostRequest.Email)

	userRepo := db.NewUserRepository(s.DB)
	user, err := userRepo.GetByEmail(loginPostRequest.Email)
	if err != nil {
		if err.Error() == "record not found" {
			logging.Warnf("Login attempt with non-existent email: %s", loginPostRequest.Email)
			return openapi.Response(404, openapi.ModelError{
				Message: "User not found",
				Code:    404,
			}), nil
		}
		logging.Errorf("Database error during login lookup: %v", err)
		return openapi.Response(500, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	tenantUUID := uuid.Nil
	tenantIDForOTP := ""
	if user.TenantID != nil {
		tenantUUID = *user.TenantID
		tenantIDForOTP = user.TenantID.String()
	}
	logging.Debugf("User found: %s (ID: %s, Tenant: %s)", user.Email, user.ID.String(), tenantIDForOTP)

	// Validate OTP format
	if !utils.ValidateOTPFormat(loginPostRequest.Otp) {
		return openapi.Response(400, openapi.ModelError{
			Message: "Invalid OTP format. Please enter a 6-digit code.",
			Code:    400,
		}), nil
	}

	otpRepo := db.GetOTPTokenRepository()

	// Find and validate OTP
	otpToken, err := otpRepo.FindValidOTP(s.DB, tenantUUID, loginPostRequest.Otp)
	if err != nil {
		return openapi.Response(500, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	if otpToken == nil {
		return openapi.Response(401, openapi.ModelError{
			Message: "Invalid or expired OTP code",
			Code:    401,
		}), nil
	}

	// Verify OTP belongs to the user
	// For simulator users, UserID should be set
	if otpToken.UserID == nil || *otpToken.UserID != user.ID {
		return openapi.Response(401, openapi.ModelError{
			Message: "Invalid OTP code",
			Code:    401,
		}), nil
	}

	// Mark OTP as used
	err = otpRepo.MarkOTPAsUsed(s.DB, tenantUUID, otpToken.ID)
	if err != nil {
		return openapi.Response(500, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Generate access token
	accessToken, err := generateJWTToken(user)
	if err != nil {
		return openapi.Response(500, nil), err
	}

	// Generate refresh token
	refreshToken, err := generateRefreshToken(user)
	if err != nil {
		return openapi.Response(500, nil), err
	}

	// Get tenant information
	var tenantID string
	var tenantName string
	if user.TenantID != nil {
		tenantID = user.TenantID.String()
		tenant, err := db.GetTenantByIDHelper(s.DB, tenantID)
		if err != nil {
			logging.Errorf("Failed to get tenant: %v", err)
			return openapi.Response(500, openapi.ModelError{
				Message: "Internal server error",
				Code:    500,
			}), err
		}
		if tenant != nil {
			tenantName = tenant.Name
		}
	}

	// Construct response matching the new OpenAPI spec structure
	// Note: This will work once OpenAPI code is regenerated with: make common-openapi-go-server
	response := map[string]interface{}{
		"access_token":  accessToken,
		"refresh_token": refreshToken,
		"user": map[string]interface{}{
			"id":         user.ID.String(),
			"email":      user.Email,
			"first_name": user.FirstName,
			"last_name":  user.LastName,
			"role":       string(user.Role),
			"created_at": user.CreatedAt.Format(time.RFC3339),
			"updated_at": user.UpdatedAt.Format(time.RFC3339),
		},
		"tenant": map[string]interface{}{
			"id":   tenantID,
			"name": tenantName,
		},
	}

	return openapi.Response(200, response), nil
}

// RequestOtpPost - Request OTP for 2FA login
func (s *DefaultAPIService) RequestOtpPost(ctx context.Context, requestOtpPostRequest openapi.RequestOtpPostRequest) (openapi.ImplResponse, error) {
	logging.Debugf("OTP request for email: %s", requestOtpPostRequest.Email)

	userRepo := db.NewUserRepository(s.DB)
	user, err := userRepo.GetByEmail(requestOtpPostRequest.Email)
	if err != nil {
		if err.Error() == "record not found" {
			logging.Warnf("OTP request with non-existent user email: %s", requestOtpPostRequest.Email)
			return openapi.Response(404, openapi.ModelError{
				Message: "User not found",
				Code:    404,
			}), nil
		}
		logging.Errorf("Database error during user lookup: %v", err)
		return openapi.Response(500, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Validate password
	if requestOtpPostRequest.Password == "" {
		return openapi.Response(400, openapi.ModelError{
			Message: "Password is required",
			Code:    400,
		}), nil
	}

	// Verify password
	if user.Password != requestOtpPostRequest.Password {
		logging.Warnf("OTP request with incorrect password for email: %s", requestOtpPostRequest.Email)
		return openapi.Response(401, openapi.ModelError{
			Message: "Invalid password",
			Code:    401,
		}), nil
	}

	tenantUUID := uuid.Nil
	tenantID := ""
	if user.TenantID != nil {
		tenantUUID = *user.TenantID
		tenantID = user.TenantID.String()
	}
	logging.Debugf("User found: %s (ID: %s, Tenant: %s)", user.Email, user.ID.String(), tenantID)

	otpRepo := db.GetOTPTokenRepository()

	// Check for existing OTP for this email
	existingOTP, err := otpRepo.FindExistingOTPByEmail(s.DB, tenantUUID, requestOtpPostRequest.Email)
	if err != nil {
		return openapi.Response(500, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// If OTP exists, check if it was created within the last 2 minutes
	if existingOTP != nil {
		timeSinceCreation := time.Since(existingOTP.CreatedAt)
		if timeSinceCreation < 2*time.Minute {
			remainingTime := int(120 - timeSinceCreation.Seconds())
			if remainingTime < 0 {
				remainingTime = 0
			}
			return openapi.Response(429, openapi.ModelError{
				Message: fmt.Sprintf("Please wait %d seconds before requesting a new OTP", remainingTime),
				Code:    429,
			}), nil
		}

		// Delete the old OTP since it's older than 2 minutes
		err = otpRepo.DeleteOTPByID(s.DB, tenantUUID, existingOTP.ID)
		if err != nil {
			logging.Errorf("Failed to delete old OTP: %v", err)
			// Continue with creating new OTP even if deletion fails
		}
	}

	// Generate OTP
	otp, err := utils.GenerateOTP()
	if err != nil {
		return openapi.Response(500, openapi.ModelError{
			Message: "Failed to generate OTP",
			Code:    500,
		}), err
	}

	// Set expiry time (10 minutes)
	expiresAt := utils.GetOTPExpiryTime()

	// Generate session ID
	sessionId, err := utils.GenerateSessionId()
	if err != nil {
		return openapi.Response(500, openapi.ModelError{
			Message: "Failed to generate session ID",
			Code:    500,
		}), err
	}

	// Create OTP token in database
	if _, err = otpRepo.CreateOTPToken(s.DB, tenantUUID, sessionId, &user.ID, user.Email, otp, expiresAt); err != nil {
		return openapi.Response(500, openapi.ModelError{
			Message: "Failed to create OTP token",
			Code:    500,
		}), err
	}

	// Send OTP email
	emailData := map[string]string{
		"Email":         user.Email,
		"Username":      user.FirstName + " " + user.LastName,
		"OTPCode":       otp,
		"ExpiryMinutes": "10",
		"Year":          strconv.Itoa(time.Now().Year()),
	}

	err = email.SendOTPEmail(emailData)
	if err != nil {
		// Log the error but don't fail the request
		// In production, you might want to handle this differently
		return openapi.Response(500, openapi.ModelError{
			Message: "Failed to send OTP email",
			Code:    500,
		}), err
	}

	return openapi.Response(200, openapi.RequestOtpPost200Response{
		Message:   "OTP sent successfully",
		ExpiresIn: 10,
	}), nil
}
