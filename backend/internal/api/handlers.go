package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/chronos/backend/internal/domain"
	"github.com/chronos/backend/internal/repository"
	"github.com/chronos/backend/internal/service"
	"github.com/chronos/backend/openapi"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Server struct {
	svc          *service.ChronosService
	pool         *pgxpool.Pool
	cookieSecure bool
	sessionTTL   time.Duration
}

func NewServer(svc *service.ChronosService, pool *pgxpool.Pool, cookieSecure bool, sessionTTL time.Duration) *Server {
	return &Server{
		svc:          svc,
		pool:         pool,
		cookieSecure: cookieSecure,
		sessionTTL:   sessionTTL,
	}
}

type ErrorResponse struct {
	Error ErrorBody `json:"error"`
}

type ErrorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeError(c *gin.Context, status int, code, msg string) {
	c.JSON(status, ErrorResponse{Error: ErrorBody{Code: code, Message: msg}})
}

func handleServiceError(c *gin.Context, err error) {
	var valErr service.ValidationError
	switch {
	case errors.As(err, &valErr):
		writeError(c, http.StatusBadRequest, "validation_error", valErr.Message)
	case errors.Is(err, repository.ErrNotFound):
		writeError(c, http.StatusNotFound, "not_found", "Requested resource not found")
	case errors.Is(err, repository.ErrForbidden):
		writeError(c, http.StatusForbidden, "forbidden", "You do not have permission to access or modify this resource")
	case errors.Is(err, repository.ErrActiveJobExists):
		writeError(c, http.StatusConflict, "active_job_exists", err.Error())
	case errors.Is(err, repository.ErrHasChildTimelines):
		writeError(c, http.StatusConflict, "has_child_timelines", err.Error())
	case errors.Is(err, repository.ErrRootTimeline):
		writeError(c, http.StatusConflict, "root_timeline", err.Error())
	case errors.Is(err, repository.ErrConflict):
		writeError(c, http.StatusConflict, "conflict", err.Error())
	default:
		writeError(c, http.StatusInternalServerError, "internal_error", "An unexpected internal error occurred")
	}
}

func parseUUIDParam(c *gin.Context, param string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(param))
	if err != nil {
		writeError(c, http.StatusBadRequest, "invalid_id", fmt.Sprintf("invalid %s UUID", param))
		return uuid.Nil, false
	}
	return id, true
}

func bindJSON(c *gin.Context, dst any) bool {
	if err := c.ShouldBindJSON(dst); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			writeError(c, http.StatusRequestEntityTooLarge, "payload_too_large", "Request payload exceeds maximum allowed size")
			return false
		}
		if errors.Is(err, io.EOF) {
			writeError(c, http.StatusBadRequest, "empty_body", "Request body is required")
			return false
		}
		writeError(c, http.StatusBadRequest, "invalid_json", "Invalid request body: "+err.Error())
		return false
	}
	return true
}

func (s *Server) setAuthCookies(c *gin.Context, sessionToken, csrfToken string) {
	maxAge := int(s.sessionTTL.Seconds())
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookieName,
		Value:    sessionToken,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     csrfCookieName,
		Value:    csrfToken,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: false,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearAuthCookies(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     csrfCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: false,
		Secure:   s.cookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

// --- Health & OpenAPI ---

func (s *Server) Healthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (s *Server) Readyz(c *gin.Context) {
	ctx := c.Request.Context()
	if err := s.pool.Ping(ctx); err != nil {
		writeError(c, http.StatusServiceUnavailable, "not_ready", "Database connection unavailable")
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ready"})
}

func (s *Server) OpenAPISpec(c *gin.Context) {
	c.Data(http.StatusOK, "application/yaml; charset=utf-8", openapi.SpecYAML)
}

// --- Auth Handlers ---

type registerRequest struct {
	Email       string `json:"email"`
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Password    string `json:"password"`
}

func (s *Server) Register(c *gin.Context) {
	var req registerRequest
	if !bindJSON(c, &req) {
		return
	}
	res, err := s.svc.Register(c.Request.Context(), req.Email, req.Username, req.DisplayName, req.Password, c.Request.UserAgent(), c.ClientIP())
	if err != nil {
		handleServiceError(c, err)
		return
	}
	s.setAuthCookies(c, res.SessionToken, res.CSRFToken)
	c.JSON(http.StatusCreated, gin.H{
		"user":       res.User,
		"csrf_token": res.CSRFToken,
		"expires_at": res.ExpiresAt,
	})
}

type loginRequest struct {
	Identifier string `json:"identifier"`
	Email      string `json:"email"`
	Password   string `json:"password"`
}

func (s *Server) Login(c *gin.Context) {
	var req loginRequest
	if !bindJSON(c, &req) {
		return
	}
	ident := req.Identifier
	if ident == "" {
		ident = req.Email
	}
	res, err := s.svc.Login(c.Request.Context(), ident, req.Password, c.Request.UserAgent(), c.ClientIP())
	if err != nil {
		if errors.Is(err, repository.ErrForbidden) {
			writeError(c, http.StatusUnauthorized, "invalid_credentials", "Invalid email/username or password")
			return
		}
		handleServiceError(c, err)
		return
	}
	s.setAuthCookies(c, res.SessionToken, res.CSRFToken)
	c.JSON(http.StatusOK, gin.H{
		"user":       res.User,
		"csrf_token": res.CSRFToken,
		"expires_at": res.ExpiresAt,
	})
}

func (s *Server) Logout(c *gin.Context) {
	rawToken, _ := c.Cookie(sessionCookieName)
	if rawToken == "" {
		authHeader := c.GetHeader("Authorization")
		if len(authHeader) > 7 && authHeader[:7] == "Bearer " {
			rawToken = authHeader[7:]
		}
	}
	_ = s.svc.Logout(c.Request.Context(), rawToken)
	s.clearAuthCookies(c)
	c.JSON(http.StatusOK, gin.H{"status": "logged_out"})
}

func (s *Server) Me(c *gin.Context) {
	user := currentUser(c)
	sess := currentSession(c)
	csrf, _ := c.Cookie(csrfCookieName)
	c.JSON(http.StatusOK, gin.H{
		"user":          user,
		"csrf_token":    csrf,
		"expires_at":    sess.ExpiresAt,
		"max_job_ticks": s.svc.MaxJobTicks(),
	})
}

func (s *Server) UpdateMe(c *gin.Context) {
	var req struct {
		DisplayName string `json:"display_name"`
	}
	if !bindJSON(c, &req) {
		return
	}
	u, err := s.svc.UpdateProfile(c.Request.Context(), currentUser(c).ID, req.DisplayName)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": u})
}

func (s *Server) ChangePassword(c *gin.Context) {
	var req struct {
		CurrentPassword string `json:"current_password"`
		NewPassword     string `json:"new_password"`
	}
	if !bindJSON(c, &req) {
		return
	}
	err := s.svc.ChangePassword(c.Request.Context(), currentUser(c).ID, currentSession(c).ID, req.CurrentPassword, req.NewPassword)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "password_updated"})
}

// --- Universe Handlers ---

func (s *Server) ListUniverses(c *gin.Context) {
	includeArchived := c.Query("include_archived") == "true"
	list, err := s.svc.ListUniverses(c.Request.Context(), currentUser(c).ID, includeArchived)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universes": list})
}

type createUniverseRequest struct {
	Name          string                  `json:"name"`
	Description   string                  `json:"description"`
	Seed          int64                   `json:"seed"`
	InitialConfig *domain.RuleConfig      `json:"initial_config"`
	Factions      []domain.Faction        `json:"factions"`
	Relationships []domain.Relationship   `json:"relationships"`
	Rules         []domain.SimulationRule `json:"rules"`
	RootName      string                  `json:"root_timeline_name"`
}

func (s *Server) CreateUniverse(c *gin.Context) {
	var req createUniverseRequest
	if !bindJSON(c, &req) {
		return
	}
	u, rootTL, err := s.svc.CreateUniverse(c.Request.Context(), currentUser(c).ID, service.CreateUniverseInput{
		Name:          req.Name,
		Description:   req.Description,
		Seed:          req.Seed,
		InitialConfig: req.InitialConfig,
		Factions:      req.Factions,
		Relationships: req.Relationships,
		Rules:         req.Rules,
		RootName:      req.RootName,
	})
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"universe": u, "root_timeline": rootTL})
}

func (s *Server) GetUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	details, err := s.svc.GetUniverseDetails(c.Request.Context(), id, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, details)
}

type updateUniverseRequest struct {
	Name          *string            `json:"name"`
	Description   *string            `json:"description"`
	Seed          *int64             `json:"seed"`
	InitialConfig *domain.RuleConfig `json:"initial_config"`
	IsArchived    *bool              `json:"is_archived"`
}

func (s *Server) UpdateUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req updateUniverseRequest
	if !bindJSON(c, &req) {
		return
	}
	u, err := s.svc.UpdateUniverse(c.Request.Context(), id, currentUser(c).ID, service.UpdateUniverseInput{
		Name:          req.Name,
		Description:   req.Description,
		Seed:          req.Seed,
		InitialConfig: req.InitialConfig,
		IsArchived:    req.IsArchived,
	})
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universe": u})
}

func (s *Server) DeleteUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if err := s.svc.DeleteUniverse(c.Request.Context(), id, currentUser(c).ID); err != nil {
		handleServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) DuplicateUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	_ = c.ShouldBindJSON(&req)
	u, err := s.svc.DuplicateUniverse(c.Request.Context(), id, currentUser(c).ID, req.Name)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"universe": u})
}

func (s *Server) ReplaceUniverseEntities(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		Factions      []domain.Faction      `json:"factions"`
		Relationships []domain.Relationship `json:"relationships"`
	}
	if !bindJSON(c, &req) {
		return
	}
	if err := s.svc.ReplaceInitialEntities(c.Request.Context(), id, currentUser(c).ID, req.Factions, req.Relationships); err != nil {
		handleServiceError(c, err)
		return
	}
	details, err := s.svc.GetUniverseDetails(c.Request.Context(), id, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, details)
}

// --- Sharing Handlers ---

func (s *Server) ListShares(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	shares, err := s.svc.ListShares(c.Request.Context(), id, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"shares": shares})
}

func (s *Server) CreateShare(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		TargetIdentifier string `json:"target_identifier"`
		Label            string `json:"label"`
	}
	if !bindJSON(c, &req) {
		return
	}
	share, err := s.svc.CreateShare(c.Request.Context(), id, currentUser(c).ID, req.TargetIdentifier, req.Label)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"share": share})
}

func (s *Server) RevokeShare(c *gin.Context) {
	uID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	shareID, ok := parseUUIDParam(c, "shareId")
	if !ok {
		return
	}
	if err := s.svc.RevokeShare(c.Request.Context(), uID, shareID, currentUser(c).ID); err != nil {
		handleServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) GetSharedUniverse(c *gin.Context) {
	token := c.Param("token")
	details, err := s.svc.GetSharedUniverseByToken(c.Request.Context(), token)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, details)
}

func (s *Server) ListSharedSnapshots(c *gin.Context) {
	token := c.Param("token")
	tlID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	snaps, err := s.svc.ListSharedSnapshots(c.Request.Context(), token, tlID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"snapshots": snaps})
}

func (s *Server) GetSharedSnapshot(c *gin.Context) {
	token := c.Param("token")
	tlID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	tick, err := strconv.ParseInt(c.Param("tick"), 10, 64)
	if err != nil || tick < 0 {
		writeError(c, http.StatusBadRequest, "invalid_tick", "tick must be a non-negative integer")
		return
	}
	snap, err := s.svc.GetSharedSnapshot(c.Request.Context(), token, tlID, tick)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"snapshot": snap})
}

// --- Timeline Handlers ---

func (s *Server) ListTimelines(c *gin.Context) {
	uID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	timelines, err := s.svc.ListTimelines(c.Request.Context(), uID, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timelines": timelines})
}

func (s *Server) CreateTimeline(c *gin.Context) {
	uID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		ParentTimelineID *uuid.UUID         `json:"parent_timeline_id"`
		ForkTick         *int64             `json:"fork_tick"`
		Name             string             `json:"name"`
		Description      string             `json:"description"`
		Config           *domain.RuleConfig `json:"config"`
	}
	if !bindJSON(c, &req) {
		return
	}

	timelines, err := s.svc.ListTimelines(c.Request.Context(), uID, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	var parent domain.Timeline
	foundParent := false
	if req.ParentTimelineID != nil {
		for _, tl := range timelines {
			if tl.ID == *req.ParentTimelineID {
				parent = tl
				foundParent = true
				break
			}
		}
		if !foundParent {
			writeError(c, http.StatusBadRequest, "invalid_parent", "parent_timeline_id does not belong to this universe")
			return
		}
	} else {
		for _, tl := range timelines {
			if tl.IsRoot {
				parent = tl
				foundParent = true
				break
			}
		}
	}
	if !foundParent {
		writeError(c, http.StatusBadRequest, "no_root_timeline", "universe has no root timeline")
		return
	}

	forkTick := parent.CurrentTick
	if req.ForkTick != nil {
		forkTick = *req.ForkTick
	}

	created, err := s.svc.ForkTimeline(c.Request.Context(), parent.ID, currentUser(c).ID, forkTick, req.Name, req.Description, req.Config)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"timeline": created})
}

func (s *Server) GetTimeline(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	tl, err := s.svc.GetTimeline(c.Request.Context(), id, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timeline": tl})
}

func (s *Server) UpdateTimeline(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		Name        string             `json:"name"`
		Description string             `json:"description"`
		Status      string             `json:"status"`
		Config      *domain.RuleConfig `json:"config"`
	}
	if !bindJSON(c, &req) {
		return
	}
	tl, err := s.svc.UpdateTimeline(c.Request.Context(), id, currentUser(c).ID, req.Name, req.Description, req.Status, req.Config)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timeline": tl})
}

func (s *Server) DeleteTimeline(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if err := s.svc.DeleteTimeline(c.Request.Context(), id, currentUser(c).ID); err != nil {
		handleServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) ForkTimeline(c *gin.Context) {
	parentID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		ForkTick    int64              `json:"fork_tick"`
		Name        string             `json:"name"`
		Description string             `json:"description"`
		Config      *domain.RuleConfig `json:"config"`
	}
	if !bindJSON(c, &req) {
		return
	}
	tl, err := s.svc.ForkTimeline(c.Request.Context(), parentID, currentUser(c).ID, req.ForkTick, req.Name, req.Description, req.Config)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"timeline": tl})
}

func (s *Server) SimulateTimeline(c *gin.Context) {
	tlID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		Ticks int64 `json:"ticks"`
		Async *bool `json:"async"`
	}
	if !bindJSON(c, &req) {
		return
	}
	if req.Ticks == 0 {
		req.Ticks = 1
	}
	async := req.Ticks > 1
	if req.Async != nil {
		async = *req.Async
	}

	job, snap, err := s.svc.StartSimulation(c.Request.Context(), tlID, currentUser(c).ID, req.Ticks, async)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	status := http.StatusAccepted
	if !async && snap != nil {
		status = http.StatusOK
	}
	c.JSON(status, gin.H{
		"job":      job,
		"snapshot": snap,
	})
}

func (s *Server) ReplayTimeline(c *gin.Context) {
	tlID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req struct {
		ToTick *int64 `json:"to_tick"`
	}
	_ = c.ShouldBindJSON(&req)
	res, err := s.svc.ReplayTimeline(c.Request.Context(), tlID, currentUser(c).ID, req.ToTick)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

// --- Snapshots ---

func (s *Server) ListSnapshots(c *gin.Context) {
	tlID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	snaps, err := s.svc.ListSnapshots(c.Request.Context(), tlID, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"snapshots": snaps})
}

func (s *Server) GetSnapshot(c *gin.Context) {
	tlID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	tick, err := strconv.ParseInt(c.Param("tick"), 10, 64)
	if err != nil || tick < 0 {
		writeError(c, http.StatusBadRequest, "invalid_tick", "tick must be a non-negative integer")
		return
	}
	snap, err := s.svc.GetSnapshot(c.Request.Context(), tlID, tick, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"snapshot": snap})
}

// --- Rules ---

func (s *Server) ListTimelineRules(c *gin.Context) {
	tlID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	rules, err := s.svc.ListTimelineRules(c.Request.Context(), tlID, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"rules": rules})
}

func (s *Server) CreateTimelineRule(c *gin.Context) {
	tlID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req domain.SimulationRule
	if !bindJSON(c, &req) {
		return
	}
	created, err := s.svc.CreateTimelineRule(c.Request.Context(), tlID, currentUser(c).ID, req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"rule": created})
}

func (s *Server) DeleteTimelineRule(c *gin.Context) {
	tlID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	ruleID, ok := parseUUIDParam(c, "ruleId")
	if !ok {
		return
	}
	if err := s.svc.DeleteTimelineRule(c.Request.Context(), tlID, ruleID, currentUser(c).ID); err != nil {
		handleServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// --- Events ---

func (s *Server) ListTimelineEvents(c *gin.Context) {
	tlID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	events, executions, err := s.svc.ListTimelineEvents(c.Request.Context(), tlID, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"events": events, "executions": executions})
}

func (s *Server) CreateTimelineEvent(c *gin.Context) {
	tlID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req domain.TimelineEvent
	if !bindJSON(c, &req) {
		return
	}
	created, err := s.svc.CreateTimelineEvent(c.Request.Context(), tlID, currentUser(c).ID, req)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"event": created})
}

func (s *Server) DeleteTimelineEvent(c *gin.Context) {
	tlID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	evID, ok := parseUUIDParam(c, "eventId")
	if !ok {
		return
	}
	if err := s.svc.DeleteTimelineEvent(c.Request.Context(), tlID, evID, currentUser(c).ID); err != nil {
		handleServiceError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// --- Jobs & SSE ---

func (s *Server) ListTimelineJobs(c *gin.Context) {
	tlID, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	list, err := s.svc.ListTimelineJobs(c.Request.Context(), tlID, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"jobs": list})
}

func (s *Server) GetJob(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	job, err := s.svc.GetJob(c.Request.Context(), id, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"job": job})
}

func (s *Server) CancelJob(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	job, err := s.svc.CancelJob(c.Request.Context(), id, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"job": job})
}

func (s *Server) StreamJob(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	job, err := s.svc.GetJob(c.Request.Context(), id, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}

	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)

	flusher, canFlush := c.Writer.(http.Flusher)

	// Subscribe BEFORE sending current state so we don't miss completion between read and subscribe.
	ch, unsub := s.svc.Runner().Broker().Subscribe(job.ID)
	defer unsub()

	sendSSE := func(eventName string, payload any) bool {
		raw, err := json.Marshal(payload)
		if err != nil {
			return false
		}
		_, err = fmt.Fprintf(c.Writer, "event: %s\ndata: %s\n\n", eventName, raw)
		if err != nil {
			return false
		}
		if canFlush {
			flusher.Flush()
		}
		return true
	}

	// Send initial job snapshot immediately.
	if !sendSSE("status", gin.H{
		"type":          job.Status,
		"job_id":        job.ID,
		"timeline_id":   job.TimelineID,
		"status":        job.Status,
		"start_tick":    job.StartTick,
		"current_tick":  job.CurrentTick,
		"target_tick":   job.TargetTick,
		"error_message": job.ErrorMessage,
	}) {
		return
	}

	if job.Status == "completed" || job.Status == "cancelled" || job.Status == "failed" {
		return
	}

	heartbeat := time.NewTicker(15 * time.Second)
	defer heartbeat.Stop()

	ctx := c.Request.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-heartbeat.C:
			_, _ = fmt.Fprint(c.Writer, ": heartbeat\n\n")
			if canFlush {
				flusher.Flush()
			}
		case ev := <-ch:
			if !sendSSE(ev.Type, ev) {
				return
			}
			if ev.Status == "completed" || ev.Status == "cancelled" || ev.Status == "failed" {
				return
			}
		}
	}
}

// --- Compare & Import/Export ---

func (s *Server) CompareTimelines(c *gin.Context) {
	var req struct {
		TimelineIDs []string `json:"timeline_ids"`
		Tick        *int64   `json:"tick"`
	}
	if !bindJSON(c, &req) {
		return
	}
	ids := make([]uuid.UUID, 0, len(req.TimelineIDs))
	for _, raw := range req.TimelineIDs {
		id, err := uuid.Parse(raw)
		if err != nil {
			writeError(c, http.StatusBadRequest, "invalid_id", "invalid timeline UUID in timeline_ids")
			return
		}
		ids = append(ids, id)
	}
	res, err := s.svc.CompareTimelines(c.Request.Context(), currentUser(c).ID, ids, req.Tick)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (s *Server) ExportUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	doc, err := s.svc.ExportUniverse(c.Request.Context(), id, currentUser(c).ID)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="chronos-universe-%s.json"`, id.String()))
	c.JSON(http.StatusOK, doc)
}

func (s *Server) ImportUniverse(c *gin.Context) {
	var doc repository.ExportDocument
	if !bindJSON(c, &doc) {
		return
	}
	u, err := s.svc.ImportUniverse(c.Request.Context(), currentUser(c).ID, doc)
	if err != nil {
		handleServiceError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"universe": u})
}
