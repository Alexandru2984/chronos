package api

import (
	"net/http"
	"strings"

	"chronos/backend/internal/store"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

type registerRequest struct {
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type profileRequest struct {
	DisplayName string `json:"display_name,omitempty"`
	Password    string `json:"password,omitempty"`
	CurrentPassword string `json:"current_password,omitempty"`
}

func (s *Server) register(c *gin.Context) {
	var req registerRequest
	if err := decodeJSON(c, &req, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	email := strings.ToLower(strings.TrimSpace(req.Email))
	if !strings.Contains(email, "@") || len(email) < 3 || len(email) > 254 || strings.ContainsAny(email, " \t\n") {
		fail(c, http.StatusBadRequest, "invalid_email", "valid email is required")
		return
	}
	if strings.TrimSpace(req.DisplayName) == "" || len(req.DisplayName) > 120 {
		fail(c, http.StatusBadRequest, "invalid_name", "display name must be 1..120 characters")
		return
	}
	if len(req.Password) < 8 || len(req.Password) > 72 {
		fail(c, http.StatusBadRequest, "invalid_password", "password must be 8..72 bytes")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), s.cfg.BcryptCost)
	if err != nil {
		fail(c, http.StatusInternalServerError, "internal_error", "could not hash password")
		return
	}
	user, err := s.cfg.Store.CreateUser(c.Request.Context(), email, strings.TrimSpace(req.DisplayName), string(hash))
	if err != nil {
		mapStoreError(c, err)
		return
	}
	if err := s.startSession(c, user.ID); err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"user": user})
}

func (s *Server) login(c *gin.Context) {
	var req loginRequest
	if err := decodeJSON(c, &req, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	key := c.ClientIP() + ":" + strings.ToLower(strings.TrimSpace(req.Email))
	if !s.allowIP(key) {
		fail(c, http.StatusTooManyRequests, "rate_limited", "too many login attempts; try again later")
		return
	}
	user, err := s.cfg.Store.GetUserByEmail(c.Request.Context(), req.Email)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.Password)) != nil {
		fail(c, http.StatusUnauthorized, "invalid_credentials", "invalid email or password")
		return
	}
	s.resetIP(key)
	if err := s.startSession(c, user.ID); err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}

func (s *Server) startSession(c *gin.Context, userID string) error {
	token, err := store.RandomToken()
	if err != nil {
		return err
	}
	if _, err := s.cfg.Store.CreateSession(c.Request.Context(), userID, token, s.cfg.SessionTTL); err != nil {
		return err
	}
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(SessionCookie, token, int(s.cfg.SessionTTL.Seconds()), "/", "", s.cfg.CookieSecure, true)
	return nil
}

func (s *Server) logout(c *gin.Context) {
	token, _ := c.Get("token")
	if t, ok := token.(string); ok {
		_ = s.cfg.Store.DeleteSession(c.Request.Context(), t)
	}
	c.SetSameSite(http.SameSiteStrictMode)
	c.SetCookie(SessionCookie, "", -1, "/", "", s.cfg.CookieSecure, true)
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (s *Server) me(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"user": currentUser(c)})
}

func (s *Server) updateProfile(c *gin.Context) {
	var req profileRequest
	if err := decodeJSON(c, &req, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	user := currentUser(c)
	var hash *string
	if req.Password != "" {
		if len(req.Password) < 8 || len(req.Password) > 72 {
			fail(c, http.StatusBadRequest, "invalid_password", "password must be 8..72 bytes")
			return
		}
		if bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.CurrentPassword)) != nil {
			fail(c, http.StatusBadRequest, "invalid_password", "current password is incorrect")
			return
		}
		h, err := bcrypt.GenerateFromPassword([]byte(req.Password), s.cfg.BcryptCost)
		if err != nil {
			fail(c, http.StatusInternalServerError, "internal_error", "could not hash password")
			return
		}
		hs := string(h)
		hash = &hs
	}
	name := user.DisplayName
	if req.DisplayName != "" {
		if len(req.DisplayName) > 120 {
			fail(c, http.StatusBadRequest, "invalid_name", "display name too long")
			return
		}
		name = strings.TrimSpace(req.DisplayName)
	}
	updated, err := s.cfg.Store.UpdateUserProfile(c.Request.Context(), user.ID, name, hash)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	if hash != nil {
		// Invalidate existing sessions after a password change.
		if err := s.cfg.Store.WithTx(c.Request.Context(), func(tx pgx.Tx) error {
			return s.cfg.Store.ReplaceUserSessionsTx(c.Request.Context(), tx, user.ID)
		}); err != nil {
			mapStoreError(c, err)
			return
		}
		c.SetCookie(SessionCookie, "", -1, "/", "", s.cfg.CookieSecure, true)
	}
	c.JSON(http.StatusOK, gin.H{"user": updated})
}
