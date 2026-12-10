package authhandler

import (
	"errors"
	"log"
	"net/http"
	"strings"

	"nalakarsa/internal/dto"
	authservice "nalakarsa/internal/service/auth"
	"nalakarsa/internal/utils"

	"github.com/gin-gonic/gin"
)

type AuthHandler struct {
	authService authservice.AuthService
}

func NewAuthHandler(authService authservice.AuthService) *AuthHandler {
	return &AuthHandler{authService: authService}
}

func (h *AuthHandler) Register(c *gin.Context) {
	var req dto.RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	res, err := h.authService.Register(req, h.buildRequestContext(c))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}

	// Keep the existing registration flow and internal session creation, but do
	// not expose access or refresh tokens in the registration response.
	utils.JSONResponse(c, http.StatusCreated, "Registration successful", dto.RegisterResponse{User: res.User}, nil)
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req dto.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	res, err := h.authService.Login(req, h.buildRequestContext(c))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, err.Error())
		return
	}
	if !res.User.EmailVerified {
		utils.ErrorJSONResponse(c, http.StatusForbidden, "EMAIL_NOT_VERIFIED", "email not verified", map[string]string{"email": req.Email})
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Login successful", res, nil)
}

func (h *AuthHandler) RefreshToken(c *gin.Context) {
	var req dto.RefreshTokenRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	res, err := h.authService.RefreshToken(req, h.buildRequestContext(c))
	if err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusUnauthorized, err.Error())
		return
	}

	utils.JSONResponse(c, http.StatusOK, "Token refreshed successfully", res, nil)
}

func (h *AuthHandler) Logout(c *gin.Context) {
	var req dto.LogoutRequest
	_ = c.ShouldBindJSON(&req)
	userID, _ := c.Get("user_id")
	if req.RefreshToken != "" {
		log.Printf("[auth][logout] user_id=%v ip=%s action=logout_refresh_revoke requested=true", userID, c.ClientIP())
		if err := h.authService.Logout(req.RefreshToken); err != nil {
			log.Printf("[auth][logout] user_id=%v ip=%s action=logout_refresh_revoke result=failed error=%v", userID, c.ClientIP(), err)
		} else {
			log.Printf("[auth][logout] user_id=%v ip=%s action=logout_refresh_revoke result=success", userID, c.ClientIP())
		}
		utils.JSONResponse(c, http.StatusOK, "Logout successful", nil, nil)
		return
	}

	log.Printf("[auth][logout] user_id=%v ip=%s action=logout request_no_token", userID, c.ClientIP())
	utils.JSONResponse(c, http.StatusOK, "Logout successful", nil, nil)
}

func (h *AuthHandler) buildRequestContext(c *gin.Context) *dto.AuthRequestContext {
	deviceInfo := strings.TrimSpace(c.GetHeader("X-Device-Info"))
	if deviceInfo == "" {
		deviceInfo = strings.TrimSpace(c.GetHeader("User-Agent"))
	}

	return &dto.AuthRequestContext{
		DeviceInfo: deviceInfo,
		IPAddress:  c.ClientIP(),
		UserAgent:  c.GetHeader("User-Agent"),
	}
}

func (h *AuthHandler) ForgotPassword(c *gin.Context) {
	var req dto.ForgotPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	_, err := h.authService.RequestPasswordReset(req)
	if err != nil {
		if errors.Is(err, authservice.ErrPasswordResetInvalid) {
			utils.JSONResponse(c, http.StatusOK, "If the information is valid, a password reset link has been sent to your email", nil, nil)
			return
		}
		utils.ErrorJSONResponseWithMessage(c, http.StatusInternalServerError, err.Error())
		return
	}
	utils.JSONResponse(c, http.StatusOK, "If the information is valid, a password reset link has been sent to your email", nil, nil)
}

func (h *AuthHandler) ResetPassword(c *gin.Context) {
	var req dto.ResetPasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}

	if err := h.authService.ResetPassword(req); err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.JSONResponse(c, http.StatusOK, "Password reset successfully", nil, nil)
}

func (h *AuthHandler) VerifyEmail(c *gin.Context) {
	var req dto.VerifyEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}
	if err := h.authService.VerifyEmail(req); err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusBadRequest, err.Error())
		return
	}
	utils.JSONResponse(c, http.StatusOK, "Email verified successfully", nil, nil)
}

func (h *AuthHandler) ResendVerificationEmail(c *gin.Context) {
	var req dto.ResendVerificationEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.ValidationErrorResponse(c, err)
		return
	}
	if err := h.authService.ResendVerificationEmail(req); err != nil {
		utils.ErrorJSONResponseWithMessage(c, http.StatusInternalServerError, err.Error())
		return
	}
	utils.JSONResponse(c, http.StatusOK, "If the email is not verified, a verification code has been sent", nil, nil)
}
