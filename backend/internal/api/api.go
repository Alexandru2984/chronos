package api

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"chronos/internal/sim"
	"chronos/internal/store"
)

type Server struct {
	Store        *store.Store
	Hub          *store.Hub
	MaxJobTicks  int64
	SecureCookie bool
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

func errResp(c *gin.Context, status int, code, msg string) {
	c.JSON(status, gin.H{"error": gin.H{"code": code, "message": msg}})
}

func badRequest(c *gin.Context, msg string) { errResp(c, 400, "bad_request", msg) }
func notFound(c *gin.Context, msg string)   { errResp(c, 404, "not_found", msg) }
func forbidden(c *gin.Context, msg string)  { errResp(c, 403, "forbidden", msg) }

func internalErr(c *gin.Context, err error) {
	errResp(c, 500, "internal_error", err.Error())
}

func isNotFound(err error) bool { return errors.Is(err, pgx.ErrNoRows) }

// requestBodyLimit enforces a global request size limit.
func requestBodyLimit(limit int64) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, limit)
		c.Next()
	}
}

// csrfOriginCheck: mutating requests with an Origin header must match Host.
func csrfOriginCheck() gin.HandlerFunc {
	return func(c *gin.Context) {
		m := c.Request.Method
		if m == http.MethodGet || m == http.MethodHead || m == http.MethodOptions {
			c.Next()
			return
		}
		if origin := c.GetHeader("Origin"); origin != "" {
			u, err := url.Parse(origin)
			// Same-site semantics: compare hostnames, ignoring ports (dev
			// proxies rewrite Host ports; cross-site origins still differ).
			reqHost := c.Request.Host
			reqHostname := reqHost
			if i := strings.LastIndex(reqHost, ":"); i > 0 && !strings.Contains(reqHost[i:], "]") {
				reqHostname = reqHost[:i]
			}
			if err != nil || u.Hostname() != reqHostname {
				errResp(c, 403, "csrf_rejected", "origin does not match host")
				c.Abort()
				return
			}
		}
		c.Next()
	}
}

func securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Header("Content-Security-Policy", "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; script-src 'self'")
		c.Next()
	}
}

func (s *Server) authUser(c *gin.Context) (string, bool) {
	cookie, err := c.Cookie("chronos_session")
	if err != nil || cookie == "" {
		errResp(c, 401, "unauthorized", "authentication required")
		return "", false
	}
	uid, err := s.Store.SessionUser(c.Request.Context(), hashToken(cookie))
	if err != nil || uid == "" {
		errResp(c, 401, "unauthorized", "invalid or expired session")
		return "", false
	}
	c.Set("user_id", uid)
	return uid, true
}

func (s *Server) setSessionCookie(c *gin.Context, raw string) {
	secure := s.SecureCookie || c.GetHeader("X-Forwarded-Proto") == "https"
	http.SetCookie(c.Writer, &http.Cookie{
		Name: "chronos_session", Value: raw, Path: "/", MaxAge: 7 * 24 * 3600,
		HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) clearSessionCookie(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{
		Name: "chronos_session", Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}

// Router builds the Gin engine.
func (s *Server) Router() *gin.Engine {
	r := gin.New()
	r.Use(gin.Logger(), gin.Recovery(), securityHeaders(), requestBodyLimit(10<<20), csrfOriginCheck())

	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.GET("/readyz", func(c *gin.Context) {
		if err := s.Store.Pool.Ping(c.Request.Context()); err != nil {
			errResp(c, 503, "not_ready", "database unavailable")
			return
		}
		c.JSON(200, gin.H{"status": "ready"})
	})

	v1 := r.Group("/api/v1")
	// Auth
	v1.POST("/auth/register", s.register)
	v1.POST("/auth/login", s.login)
	v1.POST("/auth/logout", s.logout)
	v1.GET("/auth/me", func(c *gin.Context) {
		uid, ok := s.authUser(c)
		if !ok {
			return
		}
		u, err := s.Store.UserByID(c.Request.Context(), uid)
		if err != nil {
			internalErr(c, err)
			return
		}
		c.JSON(200, u)
	})
	v1.PATCH("/auth/me", s.updateMe)

	// Universes
	v1.GET("/universes", s.listUniverses)
	v1.POST("/universes", s.createUniverse)
	v1.GET("/universes/:id", s.getUniverse)
	v1.PATCH("/universes/:id", s.updateUniverse)
	v1.DELETE("/universes/:id", s.deleteUniverse)
	v1.POST("/universes/:id/duplicate", s.duplicateUniverse)
	v1.GET("/universes/:id/factions", s.listFactions)
	v1.POST("/universes/:id/factions", s.createFaction)
	v1.PATCH("/universes/:id/factions/:fid", s.updateFaction)
	v1.DELETE("/universes/:id/factions/:fid", s.deleteFaction)
	v1.GET("/universes/:id/relationships", s.listRelationships)
	v1.POST("/universes/:id/relationships", s.createRelationship)
	v1.PATCH("/universes/:id/relationships/:rid", s.updateRelationship)
	v1.DELETE("/universes/:id/relationships/:rid", s.deleteRelationship)
	v1.GET("/universes/:id/shares", s.listShares)
	v1.POST("/universes/:id/shares", s.addShare)
	v1.DELETE("/universes/:id/shares/:uid", s.removeShare)
	v1.GET("/universes/:id/export", s.exportUniverse)
	v1.POST("/universes/import", s.importUniverse)

	// Timelines
	v1.GET("/universes/:id/timelines", s.listTimelines)
	v1.POST("/universes/:id/timelines", s.createTimeline) // creates additional root-like timeline? fork preferred; creates independent branch at tick0 of definitions
	v1.GET("/timelines/:id", s.getTimeline)
	v1.PATCH("/timelines/:id", s.updateTimeline)
	v1.DELETE("/timelines/:id", s.deleteTimeline)
	v1.POST("/timelines/:id/fork", s.forkTimeline)
	v1.POST("/timelines/:id/simulate", s.simulate)
	v1.POST("/timelines/:id/replay", s.replay)
	v1.GET("/timelines/:id/snapshots", s.listSnapshots)
	v1.GET("/timelines/:id/snapshots/:tick", s.getSnapshot)
	v1.GET("/timelines/:id/events", s.listEvents)
	v1.POST("/timelines/:id/events", s.createEvent)
	v1.PATCH("/timelines/:id/events/:eid", s.updateEvent)
	v1.DELETE("/timelines/:id/events/:eid", s.deleteEvent)
	v1.GET("/timelines/:id/executions", s.listExecutions)

	// Jobs
	v1.GET("/jobs/:id", s.getJob)
	v1.POST("/jobs/:id/cancel", s.cancelJob)
	v1.GET("/jobs/:id/stream", s.streamJob)

	// Compare
	v1.POST("/compare", s.compare)

	// OpenAPI served by main (static file registered there if present).
	return r
}

// --- Auth handlers ---

type registerReq struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

func validEmail(e string) bool {
	return strings.Contains(e, "@") && strings.Contains(e, ".") && len(e) >= 3 && len(e) <= 254 && !strings.ContainsAny(e, " \t\n<>\"'")
}

func (s *Server) register(c *gin.Context) {
	var req registerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	if !validEmail(req.Email) {
		badRequest(c, "invalid email address")
		return
	}
	if len(req.Password) < 8 || len(req.Password) > 200 {
		badRequest(c, "password must be 8..200 characters")
		return
	}
	if len(req.DisplayName) > 100 {
		badRequest(c, "display_name too long")
		return
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 12)
	if err != nil {
		internalErr(c, err)
		return
	}
	u, err := s.Store.CreateUser(c.Request.Context(), req.Email, string(hash), strings.TrimSpace(req.DisplayName))
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "unique") {
			errResp(c, 409, "email_taken", "an account with this email already exists")
			return
		}
		internalErr(c, err)
		return
	}
	s.startSession(c, u.ID)
	c.JSON(201, u)
}

func (s *Server) login(c *gin.Context) {
	var req registerReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	u, hash, err := s.Store.UserByEmail(c.Request.Context(), req.Email)
	if err != nil {
		// Timing-safe-ish: still run bcrypt against dummy? Keep simple generic error.
		errResp(c, 401, "invalid_credentials", "invalid email or password")
		return
	}
	if bcrypt.CompareHashAndPassword([]byte(hash), []byte(req.Password)) != nil {
		errResp(c, 401, "invalid_credentials", "invalid email or password")
		return
	}
	s.startSession(c, u.ID)
	c.JSON(200, u)
}

func (s *Server) startSession(c *gin.Context, userID string) {
	rawBytes := make([]byte, 32)
	if _, err := rand.Read(rawBytes); err != nil {
		internalErr(c, err)
		return
	}
	raw := hex.EncodeToString(rawBytes)
	if err := s.Store.CreateSession(c.Request.Context(), hashToken(raw), userID, 7*24*time.Hour); err != nil {
		internalErr(c, err)
		return
	}
	s.setSessionCookie(c, raw)
}

func (s *Server) logout(c *gin.Context) {
	if cookie, err := c.Cookie("chronos_session"); err == nil && cookie != "" {
		_ = s.Store.DeleteSession(c.Request.Context(), hashToken(cookie))
	}
	s.clearSessionCookie(c)
	c.JSON(200, gin.H{"status": "logged_out"})
}

func (s *Server) updateMe(c *gin.Context) {
	uid, ok := s.authUser(c)
	if !ok {
		return
	}
	var req struct {
		DisplayName string `json:"display_name"`
		NewPassword string `json:"new_password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	hash := ""
	if req.NewPassword != "" {
		if len(req.NewPassword) < 8 || len(req.NewPassword) > 200 {
			badRequest(c, "new_password must be 8..200 characters")
			return
		}
		h, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), 12)
		if err != nil {
			internalErr(c, err)
			return
		}
		hash = string(h)
	}
	if err := s.Store.UpdateUser(c.Request.Context(), uid, strings.TrimSpace(req.DisplayName), hash); err != nil {
		internalErr(c, err)
		return
	}
	u, err := s.Store.UserByID(c.Request.Context(), uid)
	if err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(200, u)
}

// --- Access helpers ---

// universeForUser loads universe + role; writes error and returns ok=false.
func (s *Server) universeForUser(c *gin.Context, universeID string) (store.Universe, string, bool) {
	uid, ok := s.authUser(c)
	if !ok {
		return store.Universe{}, "", false
	}
	u, role, err := s.Store.UniverseAccess(c.Request.Context(), universeID, uid)
	if err != nil && isNotFound(err) {
		notFound(c, "universe not found")
		return u, "", false
	}
	if err != nil {
		internalErr(c, err)
		return u, "", false
	}
	if role == "" {
		// Do not leak existence.
		notFound(c, "universe not found")
		return u, "", false
	}
	return u, role, true
}

func (s *Server) requireOwner(c *gin.Context, role string) bool {
	if role != "owner" {
		forbidden(c, "read-only access: owner required")
		return false
	}
	return true
}

// timelineForUser loads timeline + its universe access.
func (s *Server) timelineForUser(c *gin.Context, timelineID string) (store.Timeline, store.Universe, string, bool) {
	uid, ok := s.authUser(c)
	if !ok {
		return store.Timeline{}, store.Universe{}, "", false
	}
	_ = uid
	tl, err := s.Store.TimelineByID(c.Request.Context(), timelineID)
	if err != nil {
		if isNotFound(err) {
			notFound(c, "timeline not found")
		} else {
			internalErr(c, err)
		}
		return tl, store.Universe{}, "", false
	}
	u, role, err := s.Store.UniverseAccess(c.Request.Context(), tl.UniverseID, uid)
	if err != nil || role == "" {
		notFound(c, "timeline not found")
		return tl, u, "", false
	}
	return tl, u, role, true
}

// --- Universe handlers ---

func (s *Server) listUniverses(c *gin.Context) {
	uid, ok := s.authUser(c)
	if !ok {
		return
	}
	list, err := s.Store.ListUniverses(c.Request.Context(), uid)
	if err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(200, gin.H{"universes": list})
}

type factionInput struct {
	ClientRef              string `json:"client_ref,omitempty"`
	ID                     string `json:"id,omitempty"`
	Name                   string `json:"name"`
	Description            string `json:"description"`
	Population             int64  `json:"population"`
	Food                   int64  `json:"food"`
	Energy                 int64  `json:"energy"`
	Materials              int64  `json:"materials"`
	Technology             int64  `json:"technology"`
	Stability              int64  `json:"stability"`
	ProductionModifierBps  *int64 `json:"production_modifier_bps"`
	ConsumptionModifierBps *int64 `json:"consumption_modifier_bps"`
}

func (fi factionInput) toFaction() store.Faction {
	prod := int64(10000)
	if fi.ProductionModifierBps != nil {
		prod = *fi.ProductionModifierBps
	}
	cons := int64(10000)
	if fi.ConsumptionModifierBps != nil {
		cons = *fi.ConsumptionModifierBps
	}
	return store.Faction{
		ID: fi.ID, Name: strings.TrimSpace(fi.Name), Description: fi.Description,
		Population: fi.Population, Food: fi.Food, Energy: fi.Energy, Materials: fi.Materials,
		Technology: fi.Technology, Stability: fi.Stability,
		ProductionModifierBps: prod, ConsumptionModifierBps: cons,
	}
}

func validateFactionInput(fi factionInput) error {
	f := fi.toFaction()
	return sim.ValidateFactionState(sim.FactionState{
		ID: "x", Population: f.Population, Food: f.Food, Energy: f.Energy, Materials: f.Materials,
		Technology: f.Technology, Stability: f.Stability,
		ProductionModifierBps: f.ProductionModifierBps, ConsumptionModifierBps: f.ConsumptionModifierBps,
	})
}

type relationshipInput struct {
	SourceFactionID string `json:"source_faction_id"`
	TargetFactionID string `json:"target_faction_id"`
	SourceRef       string `json:"source_ref,omitempty"`
	TargetRef       string `json:"target_ref,omitempty"`
	Score           int64  `json:"score"`
}

type createUniverseReq struct {
	Name          string              `json:"name"`
	Description   string              `json:"description"`
	Seed          *int64              `json:"seed"`
	Factions      []factionInput      `json:"factions"`
	Relationships []relationshipInput `json:"relationships"`
	Rules         *sim.Rules          `json:"rules"`
}

func (s *Server) createUniverse(c *gin.Context) {
	uid, ok := s.authUser(c)
	if !ok {
		return
	}
	var req createUniverseReq
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 200 {
		badRequest(c, "name must be 1..200 characters")
		return
	}
	if len(req.Description) > 5000 {
		badRequest(c, "description too long")
		return
	}
	if len(req.Factions) > 200 {
		badRequest(c, "too many factions (max 200)")
		return
	}
	rules := sim.DefaultRules()
	if req.Rules != nil {
		rules = *req.Rules
	}
	if err := sim.ValidateRules(rules); err != nil {
		badRequest(c, err.Error())
		return
	}
	seed := int64(1)
	if req.Seed != nil {
		seed = *req.Seed
	}
	refToIdx := map[string]int{}
	for i, fi := range req.Factions {
		// client_ref is optional for API convenience: fall back to a
		// client-supplied id, then to a generated positional ref.
		ref := fi.ClientRef
		if ref == "" {
			ref = fi.ID
		}
		if ref == "" {
			ref = fmt.Sprintf("f%d", i+1)
		}
		if _, dup := refToIdx[ref]; dup {
			badRequest(c, "duplicate faction client_ref")
			return
		}
		refToIdx[ref] = i
		// Also allow relationships to reference factions by generated ref.
		refToIdx[fmt.Sprintf("f%d", i+1)] = i
		if fi.Name == "" || len(fi.Name) > 200 {
			badRequest(c, "faction name must be 1..200 characters")
			return
		}
		if err := validateFactionInput(fi); err != nil {
			badRequest(c, err.Error())
			return
		}
	}
	resolveRef := func(r relationshipInput, isSource bool) string {
		if isSource {
			if r.SourceRef != "" {
				return r.SourceRef
			}
			return r.SourceFactionID
		}
		if r.TargetRef != "" {
			return r.TargetRef
		}
		return r.TargetFactionID
	}
	for _, r := range req.Relationships {
		if _, ok := refToIdx[resolveRef(r, true)]; !ok {
			badRequest(c, "relationship source refers to unknown faction")
			return
		}
		if _, ok := refToIdx[resolveRef(r, false)]; !ok {
			badRequest(c, "relationship target refers to unknown faction")
			return
		}
		if resolveRef(r, true) == resolveRef(r, false) {
			badRequest(c, "relationship source and target must differ")
			return
		}
		if r.Score < -100 || r.Score > 100 {
			badRequest(c, "relationship score out of range [-100,100]")
			return
		}
	}

	ctx := c.Request.Context()
	tx, err := s.Store.Pool.Begin(ctx)
	if err != nil {
		internalErr(c, err)
		return
	}
	defer tx.Rollback(ctx) //nolint
	var universeID string
	err = tx.QueryRow(ctx,
		`INSERT INTO universes(owner_id,name,description,seed) VALUES($1,$2,$3,$4) RETURNING id`,
		uid, name, req.Description, seed).Scan(&universeID)
	if err != nil {
		internalErr(c, err)
		return
	}
	factionIDs := make([]string, len(req.Factions))
	for i, fi := range req.Factions {
		f := fi.toFaction()
		err := tx.QueryRow(ctx,
			`INSERT INTO factions(universe_id,name,description,population,food,energy,materials,technology,stability,production_modifier_bps,consumption_modifier_bps)
			 VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
			universeID, f.Name, f.Description, f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability,
			f.ProductionModifierBps, f.ConsumptionModifierBps).Scan(&factionIDs[i])
		if err != nil {
			internalErr(c, err)
			return
		}
	}
	for _, r := range req.Relationships {
		_, err := tx.Exec(ctx,
			`INSERT INTO relationships(universe_id,source_faction_id,target_faction_id,score) VALUES($1,$2,$3,$4)`,
			universeID, factionIDs[refToIdx[resolveRef(r, true)]], factionIDs[refToIdx[resolveRef(r, false)]], r.Score)
		if err != nil {
			internalErr(c, err)
			return
		}
	}
	rulesJSON, _ := marshalRulesJSON(rules)
	var timelineID string
	err = tx.QueryRow(ctx,
		`INSERT INTO timelines(universe_id,parent_id,fork_tick,name,current_tick,rules) VALUES($1,NULL,0,'Root timeline',0,$2) RETURNING id`,
		universeID, rulesJSON).Scan(&timelineID)
	if err != nil {
		internalErr(c, err)
		return
	}
	// Build tick-0 state inside tx.
	st := sim.State{Tick: 0}
	for i, fi := range req.Factions {
		f := fi.toFaction()
		st.Factions = append(st.Factions, sim.FactionState{
			ID: factionIDs[i], Population: f.Population, Food: f.Food, Energy: f.Energy, Materials: f.Materials,
			Technology: f.Technology, Stability: f.Stability,
			ProductionModifierBps: f.ProductionModifierBps, ConsumptionModifierBps: f.ConsumptionModifierBps,
		})
	}
	for _, r := range req.Relationships {
		st.Relationships = append(st.Relationships, sim.Relationship{
			SourceFactionID: factionIDs[refToIdx[resolveRef(r, true)]], TargetFactionID: factionIDs[refToIdx[resolveRef(r, false)]],
			Score: r.Score, Status: sim.StatusForScore(r.Score),
		})
	}
	sim.SortState(&st)
	hash, _ := sim.Hash(st)
	stateJSON, _ := marshalJSON(st)
	if _, err := tx.Exec(ctx, `INSERT INTO snapshots(timeline_id,tick,state,state_hash) VALUES($1,0,$2,$3)`, timelineID, stateJSON, hash); err != nil {
		internalErr(c, err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		internalErr(c, err)
		return
	}
	u, err := s.Store.UniverseByID(ctx, universeID)
	if err != nil {
		internalErr(c, err)
		return
	}
	u.Role = "owner"
	c.JSON(201, gin.H{"universe": u, "timeline_id": timelineID})
}

func (s *Server) getUniverse(c *gin.Context) {
	u, _, ok := s.universeForUser(c, c.Param("id"))
	if !ok {
		return
	}
	c.JSON(200, u)
}

func (s *Server) updateUniverse(c *gin.Context) {
	u, role, ok := s.universeForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	var req struct {
		Name        *string `json:"name"`
		Description *string `json:"description"`
		Seed        *int64  `json:"seed"`
		Archived    *bool   `json:"archived"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	name := u.Name
	if req.Name != nil {
		name = strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 200 {
			badRequest(c, "name must be 1..200 characters")
			return
		}
	}
	desc := u.Description
	if req.Description != nil {
		if len(*req.Description) > 5000 {
			badRequest(c, "description too long")
			return
		}
		desc = *req.Description
	}
	seed := u.Seed
	if req.Seed != nil {
		seed = *req.Seed
	}
	if err := s.Store.UpdateUniverse(c.Request.Context(), u.ID, name, desc, seed, req.Archived); err != nil {
		internalErr(c, err)
		return
	}
	updated, err := s.Store.UniverseByID(c.Request.Context(), u.ID)
	if err != nil {
		internalErr(c, err)
		return
	}
	updated.Role = role
	c.JSON(200, updated)
}

func (s *Server) deleteUniverse(c *gin.Context) {
	_, role, ok := s.universeForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	if c.Query("confirm") != "true" && c.GetHeader("X-Confirm-Delete") != "true" {
		badRequest(c, "deletion requires confirmation: ?confirm=true")
		return
	}
	if err := s.Store.DeleteUniverse(c.Request.Context(), c.Param("id")); err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(200, gin.H{"status": "deleted"})
}

// maybeRebuildRootTick0 refreshes the root timeline's tick-0 snapshot when it
// has not advanced, so definition edits before first simulation take effect.
func (s *Server) maybeRebuildRootTick0(c *gin.Context, universeID string) {
	ctx := c.Request.Context()
	timelines, err := s.Store.ListTimelines(ctx, universeID)
	if err != nil {
		return
	}
	for _, tl := range timelines {
		if tl.ParentID != nil {
			continue
		}
		if tl.CurrentTick != 0 {
			return
		}
		st, err := s.Store.InitialState(ctx, universeID)
		if err != nil {
			return
		}
		hash, _ := sim.Hash(st)
		stateJSON, _ := marshalJSON(st)
		_, _ = s.Store.Pool.Exec(ctx,
			`UPDATE snapshots SET state=$2,state_hash=$3 WHERE timeline_id=$1 AND tick=0`,
			tl.ID, stateJSON, hash)
		return
	}
}

// --- Factions ---

func (s *Server) listFactions(c *gin.Context) {
	_, _, ok := s.universeForUser(c, c.Param("id"))
	if !ok {
		return
	}
	list, err := s.Store.ListFactions(c.Request.Context(), c.Param("id"))
	if err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(200, gin.H{"factions": list})
}

func (s *Server) createFaction(c *gin.Context) {
	_, role, ok := s.universeForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	var fi factionInput
	if err := c.ShouldBindJSON(&fi); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	if fi.Name == "" || len(fi.Name) > 200 {
		badRequest(c, "faction name must be 1..200 characters")
		return
	}
	if err := validateFactionInput(fi); err != nil {
		badRequest(c, err.Error())
		return
	}
	f := fi.toFaction()
	f.UniverseID = c.Param("id")
	created, err := s.Store.CreateFaction(c.Request.Context(), f)
	if err != nil {
		internalErr(c, err)
		return
	}
	s.maybeRebuildRootTick0(c, c.Param("id"))
	c.JSON(201, created)
}

func (s *Server) updateFaction(c *gin.Context) {
	_, role, ok := s.universeForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	existing, err := s.Store.FactionByID(c.Request.Context(), c.Param("fid"))
	if err != nil || existing.UniverseID != c.Param("id") {
		notFound(c, "faction not found")
		return
	}
	var fi factionInput
	if err := c.ShouldBindJSON(&fi); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	if fi.Name == "" {
		fi.Name = existing.Name
	}
	f := fi.toFaction()
	f.ID = existing.ID
	f.UniverseID = existing.UniverseID
	if err := validateFactionInput(fi); err != nil {
		badRequest(c, err.Error())
		return
	}
	if err := s.Store.UpdateFaction(c.Request.Context(), f); err != nil {
		internalErr(c, err)
		return
	}
	s.maybeRebuildRootTick0(c, c.Param("id"))
	c.JSON(200, f)
}

func (s *Server) deleteFaction(c *gin.Context) {
	_, role, ok := s.universeForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	existing, err := s.Store.FactionByID(c.Request.Context(), c.Param("fid"))
	if err != nil || existing.UniverseID != c.Param("id") {
		notFound(c, "faction not found")
		return
	}
	if err := s.Store.DeleteFaction(c.Request.Context(), c.Param("fid")); err != nil {
		internalErr(c, err)
		return
	}
	s.maybeRebuildRootTick0(c, c.Param("id"))
	c.JSON(200, gin.H{"status": "deleted"})
}

// --- Relationships ---

func (s *Server) listRelationships(c *gin.Context) {
	_, _, ok := s.universeForUser(c, c.Param("id"))
	if !ok {
		return
	}
	list, err := s.Store.ListRelationships(c.Request.Context(), c.Param("id"))
	if err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(200, gin.H{"relationships": list})
}

func (s *Server) createRelationship(c *gin.Context) {
	_, role, ok := s.universeForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	var req relationshipInput
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	if req.Score < -100 || req.Score > 100 {
		badRequest(c, "score out of range [-100,100]")
		return
	}
	if req.SourceFactionID == req.TargetFactionID || req.SourceFactionID == "" {
		badRequest(c, "source and target factions must differ")
		return
	}
	for _, fid := range []string{req.SourceFactionID, req.TargetFactionID} {
		f, err := s.Store.FactionByID(c.Request.Context(), fid)
		if err != nil || f.UniverseID != c.Param("id") {
			badRequest(c, "relationship references unknown faction")
			return
		}
	}
	r, err := s.Store.CreateRelationship(c.Request.Context(), c.Param("id"), req.SourceFactionID, req.TargetFactionID, req.Score)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate key") {
			errResp(c, 409, "conflict", "relationship already exists")
			return
		}
		internalErr(c, err)
		return
	}
	s.maybeRebuildRootTick0(c, c.Param("id"))
	c.JSON(201, r)
}

func (s *Server) updateRelationship(c *gin.Context) {
	_, role, ok := s.universeForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	var req struct {
		Score int64 `json:"score"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	if req.Score < -100 || req.Score > 100 {
		badRequest(c, "score out of range [-100,100]")
		return
	}
	if err := s.Store.UpdateRelationship(c.Request.Context(), c.Param("rid"), req.Score); err != nil {
		internalErr(c, err)
		return
	}
	s.maybeRebuildRootTick0(c, c.Param("id"))
	c.JSON(200, gin.H{"status": "updated"})
}

func (s *Server) deleteRelationship(c *gin.Context) {
	_, role, ok := s.universeForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	if err := s.Store.DeleteRelationship(c.Request.Context(), c.Param("rid")); err != nil {
		internalErr(c, err)
		return
	}
	s.maybeRebuildRootTick0(c, c.Param("id"))
	c.JSON(200, gin.H{"status": "deleted"})
}

// --- Shares ---

func (s *Server) listShares(c *gin.Context) {
	_, role, ok := s.universeForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	list, err := s.Store.ListShares(c.Request.Context(), c.Param("id"))
	if err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(200, gin.H{"shares": list})
}

func (s *Server) addShare(c *gin.Context) {
	_, role, ok := s.universeForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	var req struct {
		Email      string `json:"email"`
		UserID     string `json:"user_id"`
		Permission string `json:"permission"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		badRequest(c, "invalid JSON body")
		return
	}
	if req.Permission != "" && req.Permission != "read" {
		badRequest(c, "only read permission is supported")
		return
	}
	var targetID string
	if req.UserID != "" {
		targetID = req.UserID
	} else if req.Email != "" {
		u, err := s.Store.UserByEmailOnly(c.Request.Context(), req.Email)
		if err != nil {
			notFound(c, "user not found")
			return
		}
		targetID = u.ID
	} else {
		badRequest(c, "email or user_id required")
		return
	}
	if err := s.Store.AddShare(c.Request.Context(), c.Param("id"), targetID); err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(201, gin.H{"status": "shared"})
}

func (s *Server) removeShare(c *gin.Context) {
	_, role, ok := s.universeForUser(c, c.Param("id"))
	if !ok || !s.requireOwner(c, role) {
		return
	}
	if err := s.Store.RemoveShare(c.Request.Context(), c.Param("id"), c.Param("uid")); err != nil {
		internalErr(c, err)
		return
	}
	c.JSON(200, gin.H{"status": "removed"})
}

func marshalJSON(v any) ([]byte, error) { return json.Marshal(v) }

func marshalRulesJSON(r sim.Rules) ([]byte, error) {
	if r.ConditionalRules == nil {
		r.ConditionalRules = []sim.ConditionalRule{}
	}
	return json.Marshal(r)
}
