package api

import (
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"

	"chronos/internal/auth"
	"chronos/internal/store"

	"github.com/gin-gonic/gin"
)

type userResponse struct {
	ID          string    `json:"id"`
	Email       string    `json:"email"`
	Username    string    `json:"username"`
	DisplayName string    `json:"display_name"`
	CreatedAt   time.Time `json:"created_at"`
}

func toUserResponse(u *store.User) userResponse {
	return userResponse{ID: u.ID, Email: u.Email, Username: u.Username, DisplayName: u.DisplayName, CreatedAt: u.CreatedAt}
}

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)
var usernameRe = regexp.MustCompile(`^[a-z0-9_]{3,32}$`)

type registerRequest struct {
	Email       string `json:"email"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

type loginRequest struct {
	Login    string `json:"login"`
	Password string `json:"password"`
}

func (s *Server) registerAuthRoutes(rg *gin.RouterGroup) {
	rg.POST("/auth/register", s.handleRegister)
	rg.POST("/auth/login", s.handleLogin)
	rg.POST("/auth/logout", s.handleLogout)
	rg.GET("/auth/me", s.handleMe)
	rg.PATCH("/auth/me", s.handleUpdateProfile)
}

func (s *Server) issueSession(c *gin.Context, userID string) (*store.User, error) {
	rawToken, digest, err := auth.NewSessionToken()
	if err != nil {
		return nil, err
	}
	csrf, err := auth.NewCSRFToken()
	if err != nil {
		return nil, err
	}
	expires := time.Now().Add(s.cfg.SessionTTL)
	sess, err := s.store.CreateSession(c.Request.Context(), userID, digest, csrf, expires)
	if err != nil {
		return nil, err
	}
	setSessionCookies(c, rawToken, sess.CSRFToken, expires, s.cfg.CookieSecure)
	u, err := s.store.UserByID(c.Request.Context(), userID)
	if err != nil {
		return nil, err
	}
	c.Set(ctxUserID, userID)
	c.Set(ctxSession, sess)
	c.Set(ctxCSRF, sess.CSRFToken)
	return u, nil
}

func (s *Server) handleRegister(c *gin.Context) {
	var req registerRequest
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	req.Username = strings.ToLower(strings.TrimSpace(req.Username))
	if !emailRe.MatchString(req.Email) || len(req.Email) > 320 {
		respondError(c, validation(errors.New("valid email is required")))
		return
	}
	if !usernameRe.MatchString(req.Username) {
		respondError(c, validation(errors.New("username must be 3..32 characters of lowercase letters, digits and underscores")))
		return
	}
	if len(req.Password) < 10 || len(req.Password) > 200 {
		respondError(c, validation(errors.New("password must be between 10 and 200 characters")))
		return
	}
	if len(req.DisplayName) > 100 {
		respondError(c, validation(errors.New("display name must be at most 100 characters")))
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		respondError(c, err)
		return
	}
	u, err := s.store.CreateUser(c.Request.Context(), req.Email, req.Username, req.DisplayName, hash)
	if err != nil {
		var pgErr interface{ SQLState() string }
		if errors.As(err, &pgErr) && pgErr.SQLState() == "23505" {
			respondError(c, errConflict("email or username is already registered"))
			return
		}
		respondError(c, err)
		return
	}
	u, err = s.issueSession(c, u.ID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"user": toUserResponse(u), "csrf_token": c.MustGet(ctxCSRF).(string)})
}

func (s *Server) handleLogin(c *gin.Context) {
	var req loginRequest
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	key := strings.ToLower(strings.TrimSpace(req.Login)) + "|" + c.ClientIP()
	if !s.loginLimiter.allow(key) {
		respondError(c, newAPIError(http.StatusTooManyRequests, CodeRateLimited, "too many login attempts; try again later"))
		return
	}
	if strings.TrimSpace(req.Login) == "" || req.Password == "" {
		respondError(c, errUnauthorized("invalid credentials"))
		return
	}
	u, err := s.store.UserByEmailOrUsername(c.Request.Context(), req.Login)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			respondError(c, errUnauthorized("invalid credentials"))
			return
		}
		respondError(c, err)
		return
	}
	if !auth.VerifyPassword(u.PasswordHash, req.Password) {
		respondError(c, errUnauthorized("invalid credentials"))
		return
	}
	u, err = s.issueSession(c, u.ID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": toUserResponse(u), "csrf_token": c.MustGet(ctxCSRF).(string)})
}

func (s *Server) handleLogout(c *gin.Context) {
	if v, ok := c.Get(ctxSession); ok {
		if sess, ok := v.(*store.Session); ok && sess != nil {
			_ = s.store.RevokeSession(c.Request.Context(), sess.ID)
		}
	}
	clearSessionCookies(c, s.cfg.CookieSecure)
	c.Status(http.StatusNoContent)
}

func (s *Server) handleMe(c *gin.Context) {
	u, ok := requireUser(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": toUserResponse(u)})
}

func (s *Server) handleUpdateProfile(c *gin.Context) {
	u, ok := requireUser(c)
	if !ok {
		return
	}
	var req struct {
		DisplayName *string `json:"display_name"`
	}
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	display := u.DisplayName
	if req.DisplayName != nil {
		display = strings.TrimSpace(*req.DisplayName)
		if len(display) > 100 {
			respondError(c, validation(errors.New("display name must be at most 100 characters")))
			return
		}
	}
	updated, err := s.store.UpdateProfile(c.Request.Context(), u.ID, display)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": toUserResponse(updated)})
}
