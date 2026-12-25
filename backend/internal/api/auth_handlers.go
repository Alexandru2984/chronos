package api

import (
	"errors"
	"net/http"
	"net/mail"
	"regexp"
	"strings"
	"time"

	"github.com/chronos-sim/chronos/internal/config"
	"github.com/chronos-sim/chronos/internal/store"
	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9_-]{3,32}$`)

type AuthHandler struct {
	store *store.Store
	cfg   config.Config
}

type registerRequest struct {
	Email       string `json:"email" binding:"required"`
	Username    string `json:"username" binding:"required"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password" binding:"required"`
}

type loginRequest struct {
	Login    string `json:"login" binding:"required"`
	Password string `json:"password" binding:"required"`
}

type updateProfileRequest struct {
	DisplayName     string `json:"display_name"`
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h *AuthHandler) Register(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "invalid registration payload")
		return
	}
	req.Email = strings.TrimSpace(req.Email)
	req.Username = strings.TrimSpace(req.Username)
	if _, err := mail.ParseAddress(req.Email); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "invalid email address")
		return
	}
	if !usernameRe.MatchString(req.Username) {
		respondError(c, http.StatusBadRequest, "validation_error", "username must be 3-32 alphanumeric, hyphen, or underscore characters")
		return
	}
	if len(req.Password) < 8 || len(req.Password) > 72 {
		respondError(c, http.StatusBadRequest, "validation_error", "password must be between 8 and 72 characters")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "internal_error", "failed to hash password")
		return
	}

	user, err := h.store.CreateUser(c.Request.Context(), req.Email, req.Username, req.DisplayName, string(hash))
	if err != nil {
		mapStoreError(c, err)
		return
	}

	rawToken, err := GenerateRandomHex(32)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "internal_error", "failed to create session")
		return
	}
	csrfToken, err := GenerateRandomHex(32)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "internal_error", "failed to create csrf token")
		return
	}

	expiresAt := time.Now().UTC().Add(h.cfg.SessionTTL)
	if _, err := h.store.CreateSession(c.Request.Context(), user.ID, HashToken(rawToken), csrfToken, expiresAt); err != nil {
		respondError(c, http.StatusInternalServerError, "internal_error", "failed to persist session")
		return
	}

	setSessionCookies(c, rawToken, csrfToken, h.cfg)
	c.JSON(http.StatusCreated, gin.H{
		"user":       user,
		"csrf_token": csrfToken,
	})
}

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "login and password are required")
		return
	}
	user, err := h.store.GetUserByLogin(c.Request.Context(), req.Login)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			respondError(c, http.StatusUnauthorized, "invalid_credentials", "invalid credentials")
			return
		}
		respondError(c, http.StatusInternalServerError, "internal_error", "login failed")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)); err != nil {
		respondError(c, http.StatusUnauthorized, "invalid_credentials", "invalid credentials")
		return
	}

	rawToken, err := GenerateRandomHex(32)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "internal_error", "failed to create session")
		return
	}
	csrfToken, err := GenerateRandomHex(32)
	if err != nil {
		respondError(c, http.StatusInternalServerError, "internal_error", "failed to create csrf token")
		return
	}
	expiresAt := time.Now().UTC().Add(h.cfg.SessionTTL)
	if _, err := h.store.CreateSession(c.Request.Context(), user.ID, HashToken(rawToken), csrfToken, expiresAt); err != nil {
		respondError(c, http.StatusInternalServerError, "internal_error", "failed to persist session")
		return
	}

	setSessionCookies(c, rawToken, csrfToken, h.cfg)
	c.JSON(http.StatusOK, gin.H{
		"user":       user,
		"csrf_token": csrfToken,
	})
}

func (h *AuthHandler) Logout(c *gin.Context) {
	tokenHash := currentTokenHash(c)
	_ = h.store.DeleteSessionByTokenHash(c.Request.Context(), tokenHash)
	clearSessionCookies(c, h.cfg)
	c.JSON(http.StatusOK, gin.H{"status": "logged_out"})
}

func (h *AuthHandler) Me(c *gin.Context) {
	user := currentUser(c)
	sess := currentSession(c)
	c.JSON(http.StatusOK, gin.H{
		"user":       user,
		"csrf_token": sess.CSRFToken,
	})
}

func (h *AuthHandler) UpdateMe(c *gin.Context) {
	var req updateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "invalid profile update payload")
		return
	}
	user := currentUser(c)
	var newHashPtr *string
	if req.NewPassword != "" {
		if len(req.NewPassword) < 8 || len(req.NewPassword) > 72 {
			respondError(c, http.StatusBadRequest, "validation_error", "new password must be between 8 and 72 characters")
			return
		}
		if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.CurrentPassword)); err != nil {
			respondError(c, http.StatusUnauthorized, "invalid_credentials", "current password is incorrect")
			return
		}
		hashBytes, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), 12)
		if err != nil {
			respondError(c, http.StatusInternalServerError, "internal_error", "failed to hash password")
			return
		}
		hStr := string(hashBytes)
		newHashPtr = &hStr
	}

	updated, err := h.store.UpdateUserProfile(c.Request.Context(), user.ID, req.DisplayName, newHashPtr)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": updated})
}
