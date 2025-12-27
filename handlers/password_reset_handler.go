package handlers

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strconv"
	"time"

	"phishsheriff/common/db"
	"phishsheriff/common/email"
	"phishsheriff/common/middleware"
	openapi "phishsheriff/common/openapi/generated-server/go"
	"phishsheriff/common/validation"

	"github.com/google/uuid"
)

// Note: Using generated types from openapi package instead of custom types

// ChangePasswordPost - Change user password
func (s *DefaultAPIService) ChangePasswordPost(ctx context.Context, request openapi.ChangePasswordPostRequest) (openapi.ImplResponse, error) {
	// Get authenticated user from context
	userID, _, err := middleware.RequireAuth(ctx)
	if err != nil {
		return openapi.Response(401, openapi.ModelError{
			Message: "Authentication required",
			Code:    401,
		}), err
	}

	// Check if user has permission to change password (all authenticated users can change their own password)
	// This is handled by the authentication middleware, so we just need to ensure user is authenticated
	_, err = middleware.RequireUserID(ctx)
	if err != nil {
		return openapi.Response(403, openapi.ModelError{
			Message: "Authentication required to change password",
			Code:    403,
		}), err
	}

	// Validate request
	if request.CurrentPassword == "" {
		return openapi.Response(400, openapi.ModelError{
			Message: "Current password is required",
			Code:    400,
		}), nil
	}

	if request.NewPassword == "" {
		return openapi.Response(400, openapi.ModelError{
			Message: "New password is required",
			Code:    400,
		}), nil
	}

	if len(request.NewPassword) < 8 {
		return openapi.Response(400, openapi.ModelError{
			Message: "New password must be at least 8 characters long",
			Code:    400,
		}), nil
	}

	// Find the user
	userRepo := db.NewUserRepository(s.DB)
	userUUID, err := uuid.Parse(userID)
	if err != nil {
		return openapi.Response(400, openapi.ModelError{
			Message: "Invalid user ID",
			Code:    400,
		}), err
	}
	user, err := userRepo.GetByID(userUUID)
	if err != nil {
		return openapi.Response(500, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	if user == nil {
		return openapi.Response(404, openapi.ModelError{
			Message: "User not found",
			Code:    404,
		}), nil
	}

	// Verify current password
	if user.Password != request.CurrentPassword {
		return openapi.Response(401, openapi.ModelError{
			Message: "Current password is incorrect",
			Code:    401,
		}), nil
	}

	// Update user password
	user.Password = request.NewPassword

	err = userRepo.Update(user)
	if err != nil {
		return openapi.Response(500, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Send email notification about password change
	emailData := map[string]string{
		"Username": user.FirstName + " " + user.LastName,
		"Email":    user.Email,
		"LoginURL": "https://console.phishsheriff.com",
		"Year":     strconv.Itoa(time.Now().Year()),
	}
	if err := email.NotifyPasswordReset(emailData); err != nil {
		// Log the error but don't fail the request
		fmt.Printf("Warning: Failed to send password change notification to %s: %v\n", user.Email, err)
	}

	return openapi.Response(200, map[string]string{
		"message": "Password has been changed successfully.",
	}), nil
}

// ResetPasswordGet - Get reset password page
func (s *DefaultAPIService) ResetPasswordGet(ctx context.Context, token string) (openapi.ImplResponse, error) {
	// Validate token parameter
	if token == "" {
		return openapi.Response(400, openapi.ModelError{
			Message: "Token parameter is required",
			Code:    400,
		}), nil
	}

	// Check if the token exists and is valid
	resetToken, err := db.GetPasswordResetTokenRepository().FindValidTokenByToken(s.DB, token)
	if err != nil {
		return openapi.Response(500, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	if resetToken == nil {
		return openapi.Response(401, openapi.ModelError{
			Message: "Invalid or expired token",
			Code:    401,
		}), nil
	}

	// Return success - the frontend will handle the form display
	return openapi.Response(200, map[string]string{
		"message": "Token is valid",
		"token":   token,
	}), nil
}

// generateResetToken generates a secure random token for password reset
func generateResetToken() (string, error) {
	bytes := make([]byte, 32)
	if _, err := rand.Read(bytes); err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}

// ResetPasswordPost - Request password reset
func (s *DefaultAPIService) ResetPasswordPost(ctx context.Context, request openapi.ResetPasswordPostRequest) (openapi.ImplResponse, error) {
	// Validate email
	if err := validation.ValidateEmail(request.Email); err != nil {
		return openapi.Response(400, openapi.ModelError{
			Message: "Invalid email format",
			Code:    400,
		}), nil
	}

	// Find user by email
	userRepo := db.NewUserRepository(s.DB)
	user, err := userRepo.GetByEmail(request.Email)
	if err != nil {
		if err.Error() == "record not found" {
			// Always return success to prevent email enumeration attacks
			return openapi.Response(200, map[string]string{
				"message": "If an account with that email exists, a password reset link has been sent.",
			}), nil
		}
		return openapi.Response(500, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Generate reset token
	token, err := generateResetToken()
	if err != nil {
		return openapi.Response(500, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Store reset token in the dedicated password reset tokens table
	expiresAt := time.Now().Add(48 * time.Hour) // Token expires in 48 hours
	if user.TenantID == nil {
		return openapi.Response(400, openapi.ModelError{
			Message: "Tenant information is required for password reset",
			Code:    400,
		}), nil
	}

	tokenRepo := db.GetPasswordResetTokenRepository()
	_, err = tokenRepo.CreatePasswordResetToken(s.DB, *user.TenantID, user.ID, user.Email, token, expiresAt, nil)
	if err != nil {
		return openapi.Response(500, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Send password reset email
	resetURL := fmt.Sprintf("https://console.phishsheriff.com/reset-password?token=%s", token)
	emailData := email.PasswordResetEmailData{
		FirstName: user.FirstName,
		LastName:  user.LastName,
		Email:     user.Email,
		ResetURL:  resetURL,
	}

	if err := email.SendPasswordResetEmail(emailData); err != nil {
		// Log the error but don't fail the request
		fmt.Printf("Warning: Failed to send password reset email to %s: %v\n", user.Email, err)
	}

	return openapi.Response(200, map[string]string{
		"message": "If an account with that email exists, a password reset link has been sent. Password reset link expires in 48 hours.",
	}), nil
}

// ResetPasswordConfirmPost - Confirm password reset
func (s *DefaultAPIService) ResetPasswordConfirmPost(ctx context.Context, request openapi.ResetPasswordConfirmPostRequest) (openapi.ImplResponse, error) {
	// Validate request
	if request.Token == "" {
		return openapi.Response(400, openapi.ModelError{
			Message: "Token is required",
			Code:    400,
		}), nil
	}

	if request.NewPassword == "" {
		return openapi.Response(400, openapi.ModelError{
			Message: "New password is required",
			Code:    400,
		}), nil
	}

	if len(request.NewPassword) < 8 {
		return openapi.Response(400, openapi.ModelError{
			Message: "Password must be at least 8 characters long",
			Code:    400,
		}), nil
	}

	// Find valid reset token in the database
	tokenRepo := db.GetPasswordResetTokenRepository()
	resetToken, err := tokenRepo.FindValidTokenByToken(s.DB, request.Token)
	if err != nil {
		return openapi.Response(500, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	if resetToken == nil {
		return openapi.Response(401, openapi.ModelError{
			Message: "Invalid or expired token",
			Code:    401,
		}), nil
	}

	// Find the user associated with this token
	userRepo := db.NewUserRepository(s.DB)
	targetUser, err := userRepo.GetByID(resetToken.UserID)
	if err != nil {
		return openapi.Response(401, openapi.ModelError{
			Message: "Invalid token - user not found",
			Code:    401,
		}), err
	}

	// Update user password
	targetUser.Password = request.NewPassword

	err = userRepo.Update(targetUser)
	if err != nil {
		return openapi.Response(500, openapi.ModelError{
			Message: "Internal server error",
			Code:    500,
		}), err
	}

	// Mark the token as used
	if err := tokenRepo.MarkTokenAsUsedByID(s.DB, resetToken.ID); err != nil {
		fmt.Printf("Warning: Failed to mark token as used: %v\n", err)
	}

	// Send email to user that their password has been reset and they can login with their new password
	emailData := map[string]string{
		"Username": targetUser.FirstName + " " + targetUser.LastName,
		"Email":    targetUser.Email,
		"LoginURL": fmt.Sprintf("https://console.phishsheriff.com/login"),
		"Year":     strconv.Itoa(time.Now().Year()),
	}
	if err := email.NotifyPasswordReset(emailData); err != nil {
		// Log the error but don't fail the request
		fmt.Printf("Warning: Failed to send password reset email to %s: %v\n", targetUser.Email, err)
	}

	return openapi.Response(200, map[string]string{
		"message": "Password has been reset successfully.",
	}), nil
}
