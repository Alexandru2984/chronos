package api

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"chronos/backend/internal/auth"
	"chronos/backend/internal/domain"
	"chronos/backend/internal/store"

	"github.com/gin-gonic/gin"
)

type registerRequest struct {
	Email       string `json:"email"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

type loginRequest struct {
	Identifier string `json:"identifier"` // Email or username (also accepts "email" field via fallback)
	Email      string `json:"email"`
	Password   string `json:"password"`
}

type updateProfileRequest struct {
	DisplayName *string `json:"display_name"`
	Theme       *string `json:"theme"`
}

type changePasswordRequest struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

type authResponse struct {
	User      domain.User `json:"user"`
	CSRFToken string      `json:"csrf_token"`
}

func (s *Server) setSessionCookies(c *gin.Context, rawToken, csrfToken string) {
	maxAge := int(s.cfg.SessionTTL.Seconds())
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    rawToken,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     auth.CSRFCookieName,
		Value:    csrfToken,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: false,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearSessionCookies(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     auth.SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     auth.CSRFCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: false,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) handleRegister(c *gin.Context) {
	var req registerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			respondStoreError(c, err)
			return
		}
		respondError(c, http.StatusBadRequest, "validation_error", "invalid JSON request body")
		return
	}

	displayName := strings.TrimSpace(req.DisplayName)
	if displayName == "" {
		displayName = strings.TrimSpace(req.Username)
	}
	if err := auth.ValidateRegistration(req.Email, req.Username, displayName, req.Password); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	pwHash, err := auth.HashPassword(req.Password)
	if err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	user, err := s.store.CreateUser(c.Request.Context(), domain.User{
		Email:        req.Email,
		Username:     req.Username,
		DisplayName:  displayName,
		PasswordHash: pwHash,
		Theme:        "dark",
	})
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			respondError(c, http.StatusConflict, "user_exists", "an account with that email or username already exists")
			return
		}
		respondStoreError(c, err)
		return
	}

	rawToken, tokenHash, err := auth.GenerateSessionToken()
	if err != nil {
		respondError(c, http.StatusInternalServerError, "internal_error", "failed to initialize session")
		return
	}
	sess := domain.Session{
		UserID:    user.ID,
		TokenHash: tokenHash,
		UserAgent: c.Request.UserAgent(),
		IPAddress: c.ClientIP(),
		ExpiresAt: time.Now().UTC().Add(s.cfg.SessionTTL),
	}
	if err := s.store.CreateSession(c.Request.Context(), sess); err != nil {
		respondStoreError(c, err)
		return
	}

	csrfToken := auth.DeriveCSRFToken(s.cfg.CSRFSecret, tokenHash)
	s.setSessionCookies(c, rawToken, csrfToken)
	c.JSON(http.StatusCreated, authResponse{
		User:      user,
		CSRFToken: csrfToken,
	})
}

func (s *Server) handleLogin(c *gin.Context) {
	var req loginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			respondStoreError(c, err)
			return
		}
		respondError(c, http.StatusBadRequest, "validation_error", "invalid JSON request body")
		return
	}

	ident := strings.TrimSpace(req.Identifier)
	if ident == "" {
		ident = strings.TrimSpace(req.Email)
	}
	if ident == "" || req.Password == "" {
		respondError(c, http.StatusBadRequest, "validation_error", "identifier/email and password are required")
		return
	}

	var user domain.User
	var err error
	if strings.Contains(ident, "@") {
		user, err = s.store.GetUserByEmail(c.Request.Context(), ident)
	} else {
		user, err = s.store.GetUserByUsername(c.Request.Context(), ident)
	}
	if err != nil || !auth.VerifyPassword(user.PasswordHash, req.Password) {
		respondError(c, http.StatusUnauthorized, "invalid_credentials", "invalid credentials")
		return
	}

	rawToken, tokenHash, err := auth.GenerateSessionToken()
	if err != nil {
		respondError(c, http.StatusInternalServerError, "internal_error", "failed to initialize session")
		return
	}
	sess := domain.Session{
		UserID:    user.ID,
		TokenHash: tokenHash,
		UserAgent: c.Request.UserAgent(),
		IPAddress: c.ClientIP(),
		ExpiresAt: time.Now().UTC().Add(s.cfg.SessionTTL),
	}
	if err := s.store.CreateSession(c.Request.Context(), sess); err != nil {
		respondStoreError(c, err)
		return
	}

	csrfToken := auth.DeriveCSRFToken(s.cfg.CSRFSecret, tokenHash)
	s.setSessionCookies(c, rawToken, csrfToken)
	c.JSON(http.StatusOK, authResponse{
		User:      user,
		CSRFToken: csrfToken,
	})
}

func (s *Server) handleLogout(c *gin.Context) {
	tokenHash := currentTokenHash(c)
	if tokenHash != "" {
		_ = s.store.RevokeSession(c.Request.Context(), tokenHash)
	}
	s.clearSessionCookies(c)
	c.JSON(http.StatusOK, gin.H{"status": "logged_out"})
}

func (s *Server) handleMe(c *gin.Context) {
	user := currentUser(c)
	tokenHash := currentTokenHash(c)
	csrfToken := auth.DeriveCSRFToken(s.cfg.CSRFSecret, tokenHash)
	c.JSON(http.StatusOK, authResponse{
		User:      user,
		CSRFToken: csrfToken,
	})
}

func (s *Server) handleUpdateProfile(c *gin.Context) {
	user := currentUser(c)
	var req updateProfileRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "invalid JSON request body")
		return
	}

	displayName := user.DisplayName
	if req.DisplayName != nil {
		dn := strings.TrimSpace(*req.DisplayName)
		if dn == "" || len(dn) > 80 {
			respondError(c, http.StatusBadRequest, "validation_error", "display_name must be 1..80 characters")
			return
		}
		displayName = dn
	}

	theme := user.Theme
	if req.Theme != nil {
		if *req.Theme != "dark" && *req.Theme != "light" {
			respondError(c, http.StatusBadRequest, "validation_error", "theme must be 'dark' or 'light'")
			return
		}
		theme = *req.Theme
	}

	updated, err := s.store.UpdateUserProfile(c.Request.Context(), user.ID, displayName, theme)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": updated})
}

func (s *Server) handleChangePassword(c *gin.Context) {
	user := currentUser(c)
	tokenHash := currentTokenHash(c)

	var req changePasswordRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", "invalid JSON request body")
		return
	}
	if !auth.VerifyPassword(user.PasswordHash, req.CurrentPassword) {
		respondError(c, http.StatusUnauthorized, "invalid_credentials", "current password is incorrect")
		return
	}
	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}
	if err := s.store.UpdateUserPassword(c.Request.Context(), user.ID, newHash, tokenHash); err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "password_updated"})
}
