package api

import (
	"errors"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"chronos/internal/auth"
	"chronos/internal/store"
)

var (
	dummyHashOnce sync.Once
	dummyHash     string
)

func getDummyHash() string {
	dummyHashOnce.Do(func() {
		dummyHash, _ = auth.HashPassword("chronos-timing-equalizer")
	})
	return dummyHash
}

func setSessionCookie(c *gin.Context, token string, ttl time.Duration, secure bool) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(ttl),
		MaxAge:   int(ttl.Seconds()),
	})
}

func clearSessionCookie(c *gin.Context, secure bool) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookie,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Unix(0, 0),
		MaxAge:   -1,
	})
}

type registerRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

func (s *Server) handleRegister(c *gin.Context) {
	var req registerRequest
	if err := decodeJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	email := auth.NormalizeEmail(req.Email)
	displayName := strings.TrimSpace(req.DisplayName)
	if !store.IsValidEmail(email) {
		writeError(c, http.StatusBadRequest, "validation_error", "a valid email address is required")
		return
	}
	if len(displayName) < 1 || len(displayName) > 80 {
		writeError(c, http.StatusBadRequest, "validation_error", "display_name must be between 1 and 80 characters")
		return
	}
	if err := auth.ValidatePassword(req.Password); err != nil {
		writeError(c, http.StatusBadRequest, "validation_error", "password must be between 8 and 72 bytes")
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		s.internalError(c, err)
		return
	}
	u, err := s.store.CreateUser(c.Request.Context(), email, displayName, hash)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(c, http.StatusConflict, "email_taken", "an account with this email already exists")
			return
		}
		s.internalError(c, err)
		return
	}
	if err := s.issueSession(c, u.ID); err != nil {
		s.internalError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"user": u})
}

func (s *Server) issueSession(c *gin.Context, userID uuid.UUID) error {
	token, err := auth.GenerateToken()
	if err != nil {
		return err
	}
	expires := time.Now().Add(s.cfg.SessionTTL)
	if err := s.store.CreateSession(c.Request.Context(), userID, auth.HashToken(token), expires); err != nil {
		return err
	}
	setSessionCookie(c, token, s.cfg.SessionTTL, s.cfg.CookieSecure)
	return nil
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (s *Server) handleLogin(c *gin.Context) {
	var req loginRequest
	if err := decodeJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	email := auth.NormalizeEmail(req.Email)
	u, err := s.store.GetUserByEmail(c.Request.Context(), email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			_ = auth.CheckPassword(getDummyHash(), req.Password)
			writeError(c, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
			return
		}
		s.internalError(c, err)
		return
	}
	if !auth.CheckPassword(u.PasswordHash, req.Password) {
		writeError(c, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
		return
	}
	if err := s.issueSession(c, u.ID); err != nil {
		s.internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": u})
}

func (s *Server) handleLogout(c *gin.Context) {
	if token, err := c.Cookie(sessionCookie); err == nil && token != "" {
		_ = s.store.DeleteSession(c.Request.Context(), auth.HashToken(token))
	}
	clearSessionCookie(c, s.cfg.CookieSecure)
	c.Status(http.StatusNoContent)
}

func (s *Server) handleMe(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"user": currentUser(c)})
}

type patchMeRequest struct {
	DisplayName *string `json:"display_name"`
}

func (s *Server) handlePatchMe(c *gin.Context) {
	var req patchMeRequest
	if err := decodeJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if req.DisplayName == nil {
		writeError(c, http.StatusBadRequest, "validation_error", "display_name is required")
		return
	}
	name := strings.TrimSpace(*req.DisplayName)
	if len(name) < 1 || len(name) > 80 {
		writeError(c, http.StatusBadRequest, "validation_error", "display_name must be between 1 and 80 characters")
		return
	}
	u, err := s.store.UpdateUserProfile(c.Request.Context(), currentUser(c).ID, name)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": u})
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (s *Server) handleChangePassword(c *gin.Context) {
	var req changePasswordRequest
	if err := decodeJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	u := currentUser(c)
	full, err := s.store.GetUserByID(c.Request.Context(), u.ID)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	if !auth.CheckPassword(full.PasswordHash, req.CurrentPassword) {
		writeError(c, http.StatusUnauthorized, "invalid_credentials", "current password is incorrect")
		return
	}
	hash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeError(c, http.StatusBadRequest, "validation_error", "new password must be between 8 and 72 bytes")
		return
	}
	keepHash := ""
	if token, err := c.Cookie(sessionCookie); err == nil {
		keepHash = auth.HashToken(token)
	}
	if err := s.store.UpdateUserPassword(c.Request.Context(), u.ID, hash, keepHash); err != nil {
		s.internalError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
