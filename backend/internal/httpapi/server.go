package httpapi

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/chronos/chronos/internal/auth"
	"github.com/chronos/chronos/internal/jobs"
	"github.com/chronos/chronos/internal/models"
	"github.com/chronos/chronos/internal/service"
	"github.com/chronos/chronos/internal/simulation"
	"github.com/chronos/chronos/internal/store"
)

type Server struct {
	Store    *store.Store
	Sim      *service.SimService
	JobMgr   *jobs.Manager
	MaxTicks int
}

func NewServer(st *store.Store, sim *service.SimService, jm *jobs.Manager, maxTicks int) *Server {
	return &Server{Store: st, Sim: sim, JobMgr: jm, MaxTicks: maxTicks}
}

func (s *Server) Router() *gin.Engine {
	r := gin.Default()
	r.Use(SecurityHeaders())
	r.Use(CORSMiddleware("*"))
	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status": "ok"}) })
	r.GET("/readyz", func(c *gin.Context) {
		if err := s.Store.DB().Ping(c.Request.Context()); err != nil {
			c.JSON(503, gin.H{"status": "not ready"})
			return
		}
		c.JSON(200, gin.H{"status": "ready"})
	})

	v1 := r.Group("/api/v1")
	// auth
	v1.POST("/auth/register", s.Register)
	v1.POST("/auth/login", s.Login)
	v1.POST("/auth/logout", AuthMiddleware(s.Store), s.Logout)
	v1.GET("/auth/me", AuthMiddleware(s.Store), s.Me)

	// universes
	u := v1.Group("/universes", AuthMiddleware(s.Store))
	u.GET("", s.ListUniverses)
	u.POST("", s.CreateUniverse)
	u.GET("/:id", s.GetUniverse)
	u.PATCH("/:id", s.UpdateUniverse)
	u.DELETE("/:id", s.DeleteUniverse)
	u.GET("/:id/timelines", s.ListTimelines)
	u.POST("/:id/timelines", s.CreateTimelineRoot) // create root? usually timelines created via universe; but endpoint
	u.GET("/:id/export", s.ExportUniverse)
	u.POST("/:id/duplicate", s.DuplicateUniverse)
	u.POST("/:id/archive", s.ArchiveUniverse)
	u.POST("/:id/restore", s.RestoreUniverse)

	v1.POST("/universes/import", AuthMiddleware(s.Store), s.ImportUniverse)

	// timelines
	tl := v1.Group("/timelines", AuthMiddleware(s.Store))
	tl.GET("/:id", s.GetTimeline)
	tl.PATCH("/:id", s.UpdateTimeline)
	tl.DELETE("/:id", s.DeleteTimeline)
	tl.POST("/:id/fork", s.ForkTimeline)
	tl.POST("/:id/simulate", s.SimulateTimeline)
	tl.GET("/:id/snapshots", s.ListSnapshots)
	tl.GET("/:id/snapshots/:tick", s.GetSnapshot)
	tl.GET("/:id/events", s.ListEvents)
	tl.POST("/:id/events", s.CreateEvent)

	// jobs
	jb := v1.Group("/jobs", AuthMiddleware(s.Store))
	jb.GET("/:id", s.GetJob)
	jb.POST("/:id/cancel", s.CancelJob)
	jb.GET("/:id/stream", s.StreamJob)

	// compare
	v1.POST("/compare", AuthMiddleware(s.Store), s.Compare)

	// factions/relationships under universe
	u.GET("/:id/factions", s.ListFactions)
	u.POST("/:id/factions", s.CreateFaction)
	u.PATCH("/:id/factions/:fid", s.UpdateFaction)
	u.DELETE("/:id/factions/:fid", s.DeleteFaction)
	u.GET("/:id/relationships", s.ListRelationships)
	u.POST("/:id/relationships", s.CreateRelationship)
	u.PATCH("/:id/relationships/:rid", s.UpdateRelationship)
	u.DELETE("/:id/relationships/:rid", s.DeleteRelationship)

	// rules via universe? store in universe initial_rules; also timeline rules update via PATCH timeline
	// shares
	u.GET("/:id/shares", s.ListShares)
	u.POST("/:id/shares", s.CreateShare)

	return r
}

// --- Auth handlers ---
func (s *Server) Register(c *gin.Context) {
	var body struct {
		Email       string `json:"email"`
		Password    string `json:"password"`
		DisplayName string `json:"display_name"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	if !auth.ValidateEmail(body.Email) {
		c.JSON(400, gin.H{"error": "invalid email"})
		return
	}
	if err := auth.ValidatePassword(body.Password); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if body.DisplayName == "" {
		body.DisplayName = body.Email
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		c.JSON(500, gin.H{"error": "hash error"})
		return
	}
	u, err := s.Store.CreateUser(c.Request.Context(), body.Email, hash, body.DisplayName)
	if err != nil {
		c.JSON(409, gin.H{"error": "user exists or db error"})
		return
	}
	// auto login
	token, tokenHash, _ := auth.NewSessionToken()
	s.Store.CreateSession(c.Request.Context(), u.ID, tokenHash, auth.SessionExpiry(24*3600))
	c.SetCookie(SessionCookie, token, 24*3600, "/", "", false, true)
	c.JSON(201, gin.H{"user": u, "token": token})
}

func (s *Server) Login(c *gin.Context) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	u, err := s.Store.GetUserByEmail(c.Request.Context(), body.Email)
	if err != nil {
		c.JSON(401, gin.H{"error": "invalid credentials"})
		return
	}
	if !auth.CheckPassword(u.PasswordHash, body.Password) {
		c.JSON(401, gin.H{"error": "invalid credentials"})
		return
	}
	token, tokenHash, _ := auth.NewSessionToken()
	s.Store.CreateSession(c.Request.Context(), u.ID, tokenHash, auth.SessionExpiry(24*3600))
	c.SetCookie(SessionCookie, token, 24*3600, "/", "", false, true)
	c.JSON(200, gin.H{"user": u, "token": token})
}

func (s *Server) Logout(c *gin.Context) {
	sid, _ := c.Get("sessionID")
	if id, ok := sid.(string); ok {
		s.Store.DeleteSession(c.Request.Context(), id)
	}
	c.SetCookie(SessionCookie, "", -1, "/", "", false, true)
	c.JSON(200, gin.H{"status": "logged out"})
}

func (s *Server) Me(c *gin.Context) {
	uid := CurrentUserID(c)
	u, err := s.Store.GetUserByID(c.Request.Context(), uid)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	c.JSON(200, gin.H{"user": u})
}

// --- Universe handlers ---
func (s *Server) ListUniverses(c *gin.Context) {
	uid := CurrentUserID(c)
	owned, _ := s.Store.ListUniversesByOwner(c.Request.Context(), uid)
	shared, _ := s.Store.ListSharedUniverses(c.Request.Context(), uid)
	all := append(owned, shared...)
	c.JSON(200, gin.H{"universes": all})
}

func (s *Server) CreateUniverse(c *gin.Context) {
	uid := CurrentUserID(c)
	var body struct {
		Name          string           `json:"name"`
		Description   string           `json:"description"`
		Seed          int64            `json:"seed"`
		InitialRules  map[string]any   `json:"initial_rules"`
		Factions      []map[string]any `json:"factions"`
		Relationships []map[string]any `json:"relationships"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	if body.Name == "" {
		c.JSON(400, gin.H{"error": "name required"})
		return
	}
	u := &models.Universe{OwnerID: uid, Name: body.Name, Description: body.Description, Seed: body.Seed, InitialRules: body.InitialRules}
	if err := s.Store.CreateUniverse(c.Request.Context(), u); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	// factions
	for i, fm := range body.Factions {
		f := mapToFaction(u.ID, fm, i)
		if err := simulation.ValidateFactionValues(f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability); err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		if err := s.Store.CreateFaction(c.Request.Context(), f); err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}
	}
	// relationships
	for _, rm := range body.Relationships {
		r := mapToRelationship(u.ID, rm)
		if err := s.Store.CreateRelationship(c.Request.Context(), r); err != nil {
			c.JSON(500, gin.H{"error": err.Error()})
			return
		}
	}
	// ensure root timeline
	s.Sim.EnsureRootTimeline(c.Request.Context(), u.ID)
	c.JSON(201, gin.H{"universe": u})
}

func mapToFaction(universeID string, m map[string]any, order int) *models.Faction {
	f := &models.Faction{UniverseID: universeID, SortOrder: order}
	if v, ok := m["name"].(string); ok {
		f.Name = v
	}
	if v, ok := m["description"].(string); ok {
		f.Description = v
	}
	f.Population = int64(toFloatI(m["population"]))
	f.Food = int64(toFloatI(m["food"]))
	f.Energy = int64(toFloatI(m["energy"]))
	f.Materials = int64(toFloatI(m["materials"]))
	f.Technology = int(toFloatI(m["technology"]))
	f.Stability = int(toFloatI(m["stability"]))
	if pm, ok := m["prod_modifiers"].(map[string]any); ok {
		f.ProdModifiers = pm
	} else {
		f.ProdModifiers = map[string]any{}
	}
	if cm, ok := m["cons_modifiers"].(map[string]any); ok {
		f.ConsModifiers = cm
	} else {
		f.ConsModifiers = map[string]any{}
	}
	if id, ok := m["id"].(string); ok && id != "" {
		f.ID = id
	}
	return f
}

func mapToRelationship(universeID string, m map[string]any) *models.Relationship {
	r := &models.Relationship{UniverseID: universeID}
	r.SourceFactionID, _ = m["source_faction_id"].(string)
	if r.SourceFactionID == "" {
		r.SourceFactionID, _ = m["source"].(string)
	}
	r.TargetFactionID, _ = m["target_faction_id"].(string)
	if r.TargetFactionID == "" {
		r.TargetFactionID, _ = m["target"].(string)
	}
	r.Score = int(toFloatI(m["score"]))
	r.Status, _ = m["status"].(string)
	if r.Status == "" {
		r.Status = "neutral"
	}
	if id, ok := m["id"].(string); ok && id != "" {
		r.ID = id
	}
	return r
}

func toFloatI(v any) float64 {
	switch t := v.(type) {
	case float64:
		return t
	case float32:
		return float64(t)
	case int:
		return float64(t)
	case int64:
		return float64(t)
	case json.Number:
		f, _ := t.Float64()
		return f
	}
	return 0
}

func (s *Server) GetUniverse(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	ok, perm, err := s.Store.CanAccessUniverse(c.Request.Context(), uid, id)
	if err != nil || !ok {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	u, err := s.Store.GetUniverse(c.Request.Context(), id)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	factions, _ := s.Store.ListFactions(c.Request.Context(), id)
	rels, _ := s.Store.ListRelationships(c.Request.Context(), id)
	tls, _ := s.Store.ListTimelines(c.Request.Context(), id)
	c.JSON(200, gin.H{"universe": u, "factions": factions, "relationships": rels, "timelines": tls, "permission": perm})
}

func (s *Server) UpdateUniverse(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), id)
	if err != nil || u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	if v, ok := body["name"].(string); ok {
		u.Name = v
	}
	if v, ok := body["description"].(string); ok {
		u.Description = v
	}
	if body["seed"] != nil {
		u.Seed = int64(toFloatI(body["seed"]))
	}
	if v, ok := body["initial_rules"].(map[string]any); ok {
		u.InitialRules = v
	}
	if v, ok := body["archived"].(bool); ok {
		u.Archived = v
	}
	if err := s.Store.UpdateUniverse(c.Request.Context(), u); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"universe": u})
}

func (s *Server) DeleteUniverse(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), id)
	if err != nil || u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	if err := s.Store.DeleteUniverse(c.Request.Context(), id); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"status": "deleted"})
}

func (s *Server) DuplicateUniverse(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), id)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	// allow owner or read share? duplicate requires access
	ok, _, _ := s.Store.CanAccessUniverse(c.Request.Context(), uid, id)
	if !ok {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	_ = u
	newU, err := s.Store.DuplicateUniverse(c.Request.Context(), id, uid)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	s.Sim.EnsureRootTimeline(c.Request.Context(), newU.ID)
	c.JSON(201, gin.H{"universe": newU})
}

func (s *Server) ArchiveUniverse(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), id)
	if err != nil || u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	u.Archived = true
	s.Store.UpdateUniverse(c.Request.Context(), u)
	c.JSON(200, gin.H{"universe": u})
}

func (s *Server) RestoreUniverse(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), id)
	if err != nil || u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	u.Archived = false
	s.Store.UpdateUniverse(c.Request.Context(), u)
	c.JSON(200, gin.H{"universe": u})
}

// --- Faction handlers ---
func (s *Server) ListFactions(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	ok, _, _ := s.Store.CanAccessUniverse(c.Request.Context(), uid, id)
	if !ok {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	fs, _ := s.Store.ListFactions(c.Request.Context(), id)
	c.JSON(200, gin.H{"factions": fs})
}

func (s *Server) CreateFaction(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), id)
	if err != nil || u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	f := mapToFaction(id, body, 0)
	if err := simulation.ValidateFactionValues(f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if err := s.Store.CreateFaction(c.Request.Context(), f); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, gin.H{"faction": f})
}

func (s *Server) UpdateFaction(c *gin.Context) {
	uid := CurrentUserID(c)
	uid2 := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), uid2)
	if err != nil || u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	fid := c.Param("fid")
	f, err := s.Store.GetFaction(c.Request.Context(), fid)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	if v, ok := body["name"].(string); ok {
		f.Name = v
	}
	if v, ok := body["description"].(string); ok {
		f.Description = v
	}
	if _, ok := body["population"]; ok {
		f.Population = int64(toFloatI(body["population"]))
	}
	if _, ok := body["food"]; ok {
		f.Food = int64(toFloatI(body["food"]))
	}
	if _, ok := body["energy"]; ok {
		f.Energy = int64(toFloatI(body["energy"]))
	}
	if _, ok := body["materials"]; ok {
		f.Materials = int64(toFloatI(body["materials"]))
	}
	if _, ok := body["technology"]; ok {
		f.Technology = int(toFloatI(body["technology"]))
	}
	if _, ok := body["stability"]; ok {
		f.Stability = int(toFloatI(body["stability"]))
	}
	if pm, ok := body["prod_modifiers"].(map[string]any); ok {
		f.ProdModifiers = pm
	}
	if cm, ok := body["cons_modifiers"].(map[string]any); ok {
		f.ConsModifiers = cm
	}
	if err := simulation.ValidateFactionValues(f.Population, f.Food, f.Energy, f.Materials, f.Technology, f.Stability); err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	if err := s.Store.UpdateFaction(c.Request.Context(), f); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"faction": f})
}

func (s *Server) DeleteFaction(c *gin.Context) {
	uid := CurrentUserID(c)
	uid2 := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), uid2)
	if err != nil || u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	fid := c.Param("fid")
	if err := s.Store.DeleteFaction(c.Request.Context(), fid); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"status": "deleted"})
}

// --- Relationships ---
func (s *Server) ListRelationships(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	ok, _, _ := s.Store.CanAccessUniverse(c.Request.Context(), uid, id)
	if !ok {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	rs, _ := s.Store.ListRelationships(c.Request.Context(), id)
	c.JSON(200, gin.H{"relationships": rs})
}

func (s *Server) CreateRelationship(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), id)
	if err != nil || u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	r := mapToRelationship(id, body)
	if err := s.Store.CreateRelationship(c.Request.Context(), r); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, gin.H{"relationship": r})
}

func (s *Server) UpdateRelationship(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), id)
	if err != nil || u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	rid := c.Param("rid")
	// find
	rels, _ := s.Store.ListRelationships(c.Request.Context(), id)
	var target *models.Relationship
	for _, r := range rels {
		if r.ID == rid {
			target = r
		}
	}
	if target == nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	if body["score"] != nil {
		target.Score = int(toFloatI(body["score"]))
	}
	if v, ok := body["status"].(string); ok {
		target.Status = v
	}
	s.Store.UpdateRelationship(c.Request.Context(), target)
	c.JSON(200, gin.H{"relationship": target})
}

func (s *Server) DeleteRelationship(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), id)
	if err != nil || u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	rid := c.Param("rid")
	if err := s.Store.DeleteRelationship(c.Request.Context(), rid); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"status": "deleted"})
}

// --- Timeline handlers ---
func (s *Server) ListTimelines(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	ok, _, _ := s.Store.CanAccessUniverse(c.Request.Context(), uid, id)
	if !ok {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	tls, _ := s.Store.ListTimelines(c.Request.Context(), id)
	c.JSON(200, gin.H{"timelines": tls})
}

func (s *Server) CreateTimelineRoot(c *gin.Context) {
	// create a new root? Usually fork; but support creating timeline under universe (root)
	uid := CurrentUserID(c)
	id := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), id)
	if err != nil || u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	tl, err := s.Sim.EnsureRootTimeline(c.Request.Context(), id)
	if err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, gin.H{"timeline": tl})
}

func (s *Server) GetTimeline(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	tl, err := s.Store.GetTimeline(c.Request.Context(), id)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	ok, perm, _ := s.Store.CanAccessUniverse(c.Request.Context(), uid, tl.UniverseID)
	if !ok {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	c.JSON(200, gin.H{"timeline": tl, "permission": perm})
}

func (s *Server) UpdateTimeline(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	tl, err := s.Store.GetTimeline(c.Request.Context(), id)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	u, _ := s.Store.GetUniverse(c.Request.Context(), tl.UniverseID)
	if u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	if v, ok := body["name"].(string); ok {
		tl.Name = v
	}
	if v, ok := body["description"].(string); ok {
		tl.Description = v
	}
	if v, ok := body["status"].(string); ok {
		tl.Status = v
	}
	if v, ok := body["rules"].(map[string]any); ok {
		// validate
		r := simulation.RulesFromMap(v)
		if err := r.Validate(); err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
		tl.Rules = simulation.RulesToMap(r)
	}
	s.Store.UpdateTimeline(c.Request.Context(), tl)
	c.JSON(200, gin.H{"timeline": tl})
}

func (s *Server) DeleteTimeline(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	tl, err := s.Store.GetTimeline(c.Request.Context(), id)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	u, _ := s.Store.GetUniverse(c.Request.Context(), tl.UniverseID)
	if u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	// prevent deleting root if has children? allow but check children
	children, _ := s.Store.ListTimelines(c.Request.Context(), tl.UniverseID)
	for _, ch := range children {
		if ch.ParentID != nil && *ch.ParentID == id {
			c.JSON(400, gin.H{"error": "timeline has children"})
			return
		}
	}
	if tl.ParentID == nil {
		// root: allow only if no other timelines? allow
	}
	if err := s.Store.DeleteTimeline(c.Request.Context(), id); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(200, gin.H{"status": "deleted"})
}

func (s *Server) ForkTimeline(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	tl, err := s.Store.GetTimeline(c.Request.Context(), id)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	u, _ := s.Store.GetUniverse(c.Request.Context(), tl.UniverseID)
	if u.OwnerID != uid {
		// allow read access? fork requires write; check owner
		ok, perm, _ := s.Store.CanAccessUniverse(c.Request.Context(), uid, tl.UniverseID)
		if !ok || perm != "owner" {
			c.JSON(403, gin.H{"error": "forbidden"})
			return
		}
	}
	var body struct {
		ForkTick int    `json:"fork_tick"`
		Name     string `json:"name"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		// allow empty
		body.ForkTick = tl.CurrentTick
	}
	if body.Name == "" {
		body.Name = "Branch"
	}
	// validate fork tick
	if body.ForkTick < 0 || body.ForkTick > tl.CurrentTick {
		c.JSON(400, gin.H{"error": "invalid fork tick"})
		return
	}
	// prevent cycles: child parent chain; since new, no cycle
	child, err := s.Sim.ForkTimeline(c.Request.Context(), id, body.ForkTick, body.Name)
	if err != nil {
		c.JSON(400, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, gin.H{"timeline": child})
}

func (s *Server) SimulateTimeline(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	tl, err := s.Store.GetTimeline(c.Request.Context(), id)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	u, _ := s.Store.GetUniverse(c.Request.Context(), tl.UniverseID)
	if u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	var body struct {
		Ticks int  `json:"ticks"`
		Async bool `json:"async"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		body.Ticks = 1
	}
	if body.Ticks <= 0 {
		body.Ticks = 1
	}
	if body.Ticks > s.MaxTicks {
		c.JSON(400, gin.H{"error": "ticks exceed max"})
		return
	}
	// concurrent job rejection
	has, _ := s.Store.HasActiveJob(c.Request.Context(), id)
	if has {
		c.JSON(409, gin.H{"error": "active job exists"})
		return
	}
	if !body.Async && body.Ticks <= 100 {
		// synchronous single/multi
		for i := 0; i < body.Ticks; i++ {
			if _, err := s.Sim.AdvanceOneTick(c.Request.Context(), id, ""); err != nil {
				c.JSON(500, gin.H{"error": err.Error()})
				return
			}
		}
		tl2, _ := s.Store.GetTimeline(c.Request.Context(), id)
		c.JSON(200, gin.H{"timeline": tl2, "ticks": body.Ticks})
		return
	}
	// async job
	job := &models.Job{TimelineID: id, Status: "pending", StartTick: tl.CurrentTick, TargetTicks: body.Ticks, CurrentTick: tl.CurrentTick}
	if err := s.Store.CreateJob(c.Request.Context(), job); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	maxT := s.MaxTicks
	s.JobMgr.Start(context.Background(), job.ID, func(ctx context.Context, jobID string) error {
		return s.Sim.RunJob(ctx, jobID, maxT)
	})
	c.JSON(202, gin.H{"job": job})
}

func (s *Server) ListSnapshots(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	tl, err := s.Store.GetTimeline(c.Request.Context(), id)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	ok, _, _ := s.Store.CanAccessUniverse(c.Request.Context(), uid, tl.UniverseID)
	if !ok {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	snaps, _ := s.Store.ListSnapshots(c.Request.Context(), id)
	c.JSON(200, gin.H{"snapshots": snaps})
}

func (s *Server) GetSnapshot(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	tickStr := c.Param("tick")
	tick, err := strconv.Atoi(tickStr)
	if err != nil {
		c.JSON(400, gin.H{"error": "invalid tick"})
		return
	}
	tl, err := s.Store.GetTimeline(c.Request.Context(), id)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	ok, _, _ := s.Store.CanAccessUniverse(c.Request.Context(), uid, tl.UniverseID)
	if !ok {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	snap, err := s.Store.GetSnapshot(c.Request.Context(), id, tick)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	c.JSON(200, gin.H{"snapshot": snap})
}

// --- Events ---
func (s *Server) ListEvents(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	tl, err := s.Store.GetTimeline(c.Request.Context(), id)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	ok, _, _ := s.Store.CanAccessUniverse(c.Request.Context(), uid, tl.UniverseID)
	if !ok {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	evs, _ := s.Store.ListEvents(c.Request.Context(), id)
	c.JSON(200, gin.H{"events": evs})
}

func (s *Server) CreateEvent(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	tl, err := s.Store.GetTimeline(c.Request.Context(), id)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	u, _ := s.Store.GetUniverse(c.Request.Context(), tl.UniverseID)
	if u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	var body map[string]any
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	name, _ := body["name"].(string)
	if name == "" {
		name = "Event"
	}
	desc, _ := body["description"].(string)
	triggerType, _ := body["trigger_type"].(string)
	if triggerType == "" {
		triggerType, _ = body["trigger"].(map[string]any)["type"].(string)
	}
	if triggerType == "" {
		triggerType = "scheduled"
	}
	triggerConfig, _ := body["trigger_config"].(map[string]any)
	if triggerConfig == nil {
		if tc, ok := body["trigger"].(map[string]any); ok {
			triggerConfig = tc
		} else {
			triggerConfig = map[string]any{}
		}
	}
	effectConfig, _ := body["effect_config"].(map[string]any)
	if effectConfig == nil {
		if ec, ok := body["effect"].(map[string]any); ok {
			effectConfig = ec
		} else {
			effectConfig = map[string]any{}
		}
	}
	oneTime := true
	if v, ok := body["one_time"].(bool); ok {
		oneTime = v
	}
	// validate conditional trigger predicate if conditional
	if triggerType == "conditional" {
		var pred any
		if v, ok := triggerConfig["predicate"]; ok {
			pred = v
		} else {
			pred = triggerConfig
		}
		if err := simulation.ValidatePredicateWrapper(pred); err != nil {
			c.JSON(400, gin.H{"error": err.Error()})
			return
		}
	}
	e := &models.Event{TimelineID: id, Name: name, Description: desc, TriggerType: triggerType, TriggerConfig: triggerConfig, EffectConfig: effectConfig, OneTime: oneTime}
	if err := s.Store.CreateEvent(c.Request.Context(), e); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, gin.H{"event": e})
}

// --- Jobs ---
func (s *Server) GetJob(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	job, err := s.Store.GetJob(c.Request.Context(), id)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	tl, _ := s.Store.GetTimeline(c.Request.Context(), job.TimelineID)
	ok, _, _ := s.Store.CanAccessUniverse(c.Request.Context(), uid, tl.UniverseID)
	if !ok {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	c.JSON(200, gin.H{"job": job})
}

func (s *Server) CancelJob(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	job, err := s.Store.GetJob(c.Request.Context(), id)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	tl, _ := s.Store.GetTimeline(c.Request.Context(), job.TimelineID)
	u, _ := s.Store.GetUniverse(c.Request.Context(), tl.UniverseID)
	if u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	job.Cancelled = true
	s.Store.UpdateJob(c.Request.Context(), job)
	s.JobMgr.Cancel(id)
	c.JSON(200, gin.H{"job": job})
}

func (s *Server) StreamJob(c *gin.Context) {
	id := c.Param("id")
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	// poll job status
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-c.Request.Context().Done():
			return
		case <-ticker.C:
			job, err := s.Store.GetJob(c.Request.Context(), id)
			if err != nil {
				return
			}
			data, _ := json.Marshal(job)
			c.SSEvent("progress", string(data))
			c.Writer.Flush()
			if job.Status == "completed" || job.Status == "failed" || job.Status == "cancelled" {
				return
			}
		}
	}
}

// --- Compare ---
func (s *Server) Compare(c *gin.Context) {
	uid := CurrentUserID(c)
	var body struct {
		TimelineIDs []string `json:"timeline_ids"`
		Tick        *int     `json:"tick"`
	}
	if err := c.ShouldBindJSON(&body); err != nil || len(body.TimelineIDs) < 2 {
		c.JSON(400, gin.H{"error": "need at least two timelines"})
		return
	}
	type tlInfo struct {
		TimelineID string         `json:"timeline_id"`
		Name       string         `json:"name"`
		Tick       int            `json:"tick"`
		State      map[string]any `json:"state"`
	}

	infos := []tlInfo{}
	infoMaps := []map[string]any{}
	for _, id := range body.TimelineIDs {
		tl, err := s.Store.GetTimeline(c.Request.Context(), id)
		if err != nil {
			c.JSON(404, gin.H{"error": "timeline not found"})
			return
		}
		ok, _, _ := s.Store.CanAccessUniverse(c.Request.Context(), uid, tl.UniverseID)
		if !ok {
			c.JSON(403, gin.H{"error": "forbidden"})
			return
		}
		tick := tl.CurrentTick
		if body.Tick != nil && *body.Tick <= tl.CurrentTick {
			tick = *body.Tick
		}
		snap, err := s.Store.GetSnapshot(c.Request.Context(), id, tick)
		if err != nil {
			c.JSON(404, gin.H{"error": "snapshot not found"})
			return
		}
		ti := tlInfo{TimelineID: id, Name: tl.Name, Tick: tick, State: snap.State}
		infos = append(infos, ti)
		infoMaps = append(infoMaps, map[string]any{"timeline_id": id, "name": tl.Name, "tick": tick, "state": snap.State})
	}
	diffs := ComputeDiffs(infoMaps)
	c.JSON(200, gin.H{"timelines": infos, "diffs": diffs})
}

// --- Export/Import ---
func (s *Server) ExportUniverse(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), id)
	if err != nil {
		c.JSON(404, gin.H{"error": "not found"})
		return
	}
	ok, _, _ := s.Store.CanAccessUniverse(c.Request.Context(), uid, id)
	if !ok {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	factions, _ := s.Store.ListFactions(c.Request.Context(), id)
	rels, _ := s.Store.ListRelationships(c.Request.Context(), id)
	tls, _ := s.Store.ListTimelines(c.Request.Context(), id)
	// snapshots per timeline
	tlData := []map[string]any{}
	for _, t := range tls {
		snaps, _ := s.Store.ListSnapshots(c.Request.Context(), t.ID)
		evs, _ := s.Store.ListEvents(c.Request.Context(), t.ID)
		tlData = append(tlData, map[string]any{
			"timeline":  t,
			"snapshots": snaps,
			"events":    evs,
		})
	}
	doc := map[string]any{
		"schema_version": u.SchemaVersion,
		"universe":       u,
		"factions":       factions,
		"relationships":  rels,
		"timelines":      tlData,
		"exported_at":    time.Now().UTC().Format(time.RFC3339),
	}
	c.JSON(200, doc)
}

func (s *Server) ImportUniverse(c *gin.Context) {
	uid := CurrentUserID(c)
	var doc map[string]any
	if err := c.ShouldBindJSON(&doc); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	// validate
	uRaw, ok := doc["universe"].(map[string]any)
	if !ok {
		c.JSON(400, gin.H{"error": "missing universe"})
		return
	}
	name, _ := uRaw["name"].(string)
	if name == "" {
		c.JSON(400, gin.H{"error": "name required"})
		return
	}
	// create universe
	u := &models.Universe{OwnerID: uid, Name: name, Description: strFromAnyI(uRaw["description"]), Seed: int64(toFloatI(uRaw["seed"])), SchemaVersion: 1}
	if uRaw["schema_version"] != nil {
		u.SchemaVersion = int(toFloatI(uRaw["schema_version"]))
	}
	if ir, ok := uRaw["initial_rules"].(map[string]any); ok {
		u.InitialRules = ir
	}
	if err := s.Store.CreateUniverse(c.Request.Context(), u); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	// factions
	if farr, ok := doc["factions"].([]any); ok {
		for i, fx := range farr {
			fm, _ := fx.(map[string]any)
			f := mapToFaction(u.ID, fm, i)
			s.Store.CreateFaction(c.Request.Context(), f)
		}
	}
	if rarr, ok := doc["relationships"].([]any); ok {
		for _, rx := range rarr {
			rm, _ := rx.(map[string]any)
			r := mapToRelationship(u.ID, rm)
			s.Store.CreateRelationship(c.Request.Context(), r)
		}
	}
	s.Sim.EnsureRootTimeline(c.Request.Context(), u.ID)
	c.JSON(201, gin.H{"universe": u})
}

func strFromAnyI(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

// --- Shares ---
func (s *Server) ListShares(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), id)
	if err != nil || u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	shares, _ := s.Store.ListShares(c.Request.Context(), id)
	c.JSON(200, gin.H{"shares": shares})
}

func (s *Server) CreateShare(c *gin.Context) {
	uid := CurrentUserID(c)
	id := c.Param("id")
	u, err := s.Store.GetUniverse(c.Request.Context(), id)
	if err != nil || u.OwnerID != uid {
		c.JSON(403, gin.H{"error": "forbidden"})
		return
	}
	var body struct {
		UserID string `json:"user_id"`
		Email  string `json:"email"`
		Perm   string `json:"permission"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(400, gin.H{"error": "invalid body"})
		return
	}
	if body.UserID == "" && body.Email != "" {
		// lookup user by email
		uu, err := s.Store.GetUserByEmail(c.Request.Context(), body.Email)
		if err != nil {
			c.JSON(404, gin.H{"error": "user not found"})
			return
		}
		body.UserID = uu.ID
	}
	if body.Perm == "" {
		body.Perm = "read"
	}
	sh := &models.Share{UniverseID: id, UserID: body.UserID, Permission: body.Perm}
	if err := s.Store.CreateShare(c.Request.Context(), sh); err != nil {
		c.JSON(500, gin.H{"error": err.Error()})
		return
	}
	c.JSON(201, gin.H{"share": sh})
}

// ValidatePredicateWrapper exposed for httpapi
// placeholder function in simulation package needed

func computeDiffsGeneric(infos []struct {
	TimelineID string
	Name       string
	Tick       int
	State      map[string]any
}) map[string]any {
	// Re-declare type alias via interface? infos is anonymous struct slice; handle generically via any
	return map[string]any{}
}

// CompareDiffs computes differences; called with typed slice
func ComputeDiffs(infos []map[string]any) map[string]any {
	result := map[string]any{}
	// gather faction ids
	factionIDs := map[string]bool{}
	for _, info := range infos {
		st, _ := info["state"].(map[string]any)
		if arr, ok := st["factions"].([]any); ok {
			for _, f := range arr {
				fm, _ := f.(map[string]any)
				if id, ok := fm["id"].(string); ok {
					factionIDs[id] = true
				}
			}
		}
	}
	metrics := []string{"population", "food", "energy", "materials", "technology", "stability"}
	factionDiffs := map[string]any{}
	for fid := range factionIDs {
		md := map[string]any{}
		for _, m := range metrics {
			vals := []float64{}
			for _, info := range infos {
				st, _ := info["state"].(map[string]any)
				v := 0.0
				if arr, ok := st["factions"].([]any); ok {
					for _, f := range arr {
						fm, _ := f.(map[string]any)
						if fm["id"] == fid {
							v = toFloatI(fm[m])
						}
					}
				}
				vals = append(vals, v)
			}
			// absolute diffs vs first
			absDiffs := []float64{}
			pctDiffs := []float64{}
			for i := 1; i < len(vals); i++ {
				absDiffs = append(absDiffs, vals[i]-vals[0])
				if vals[0] != 0 {
					pctDiffs = append(pctDiffs, (vals[i]-vals[0])/vals[0]*100)
				} else {
					pctDiffs = append(pctDiffs, 0)
				}
			}
			md[m] = map[string]any{"values": vals, "abs_diff": absDiffs, "pct_diff": pctDiffs}
		}
		factionDiffs[fid] = md
	}
	result["factions"] = factionDiffs
	// tick diff
	ticks := []int{}
	for _, info := range infos {
		ticks = append(ticks, int(toFloatI(info["tick"])))
	}
	result["ticks"] = ticks
	return result
}
