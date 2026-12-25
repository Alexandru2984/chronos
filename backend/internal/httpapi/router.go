package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"chronos/internal/auth"
	"chronos/internal/service"
	"chronos/internal/simulation"
	"chronos/internal/store"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type Server struct {
	svc *service.Service
}

func New(svc *service.Service) *Server { return &Server{svc: svc} }

func (s *Server) Router() *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("X-Content-Type-Options", "nosniff")
		c.Writer.Header().Set("X-Frame-Options", "DENY")
		c.Writer.Header().Set("Referrer-Policy", "no-referrer")
		c.Next()
	})
	r.GET("/healthz", func(c *gin.Context) { c.JSON(200, gin.H{"status":"ok"}) })
	r.GET("/readyz", func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := s.svc.Store().Pool().Ping(ctx); err != nil {
			c.JSON(503, gin.H{"status":"not_ready","error":"db unavailable"})
			return
		}
		c.JSON(200, gin.H{"status":"ready"})
	})

	api := r.Group("/api/v1")
	{
		api.POST("/auth/register", s.register)
		api.POST("/auth/login", s.login)
		api.POST("/auth/logout", s.logout)
		api.GET("/auth/me", s.requireAuth, s.me)

		api.GET("/universes", s.requireAuth, s.listUniverses)
		api.POST("/universes", s.requireAuth, s.createUniverse)
		api.GET("/universes/:id", s.requireAuth, s.getUniverse)
		api.PATCH("/universes/:id", s.requireAuth, s.patchUniverse)
		api.DELETE("/universes/:id", s.requireAuth, s.deleteUniverse)
		api.GET("/universes/:id/timelines", s.requireAuth, s.listTimelines)
		api.POST("/universes/:id/timelines", s.requireAuth, s.createTimeline)
		api.GET("/universes/:id/export", s.requireAuth, s.exportUniverse)
		api.POST("/universes/import", s.requireAuth, s.importUniverse)

		api.GET("/timelines/:id", s.requireAuth, s.getTimeline)
		api.PATCH("/timelines/:id", s.requireAuth, s.patchTimeline)
		api.DELETE("/timelines/:id", s.requireAuth, s.deleteTimeline)
		api.POST("/timelines/:id/fork", s.requireAuth, s.forkTimeline)
		api.POST("/timelines/:id/simulate", s.requireAuth, s.simulate)
		api.GET("/timelines/:id/snapshots", s.requireAuth, s.listSnapshots)
		api.GET("/timelines/:id/snapshots/:tick", s.requireAuth, s.getSnapshot)
		api.GET("/timelines/:id/events", s.requireAuth, s.listEvents)
		api.POST("/timelines/:id/events", s.requireAuth, s.createEvent)
		api.GET("/timelines/:id/factions", s.requireAuth, s.listFactions)

		api.GET("/jobs/:id", s.requireAuth, s.getJob)
		api.POST("/jobs/:id/cancel", s.requireAuth, s.cancelJob)
		api.GET("/jobs/:id/stream", s.requireAuth, s.streamJob)
		api.POST("/compare", s.requireAuth, s.compare)
	}
	return r
}

type authRequest struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
}

func (s *Server) register(c *gin.Context) {
	var req authRequest
	if err := c.ShouldBindJSON(&req); err != nil { writeErr(c, 400, "invalid request body"); return }
	email := auth.NormalizeEmail(req.Email)
	if !auth.ValidateEmail(email) { writeErr(c, 400, "invalid email"); return }
	if err := auth.ValidatePassword(req.Password); err != nil { writeErr(c, 400, err.Error()); return }
	name := strings.TrimSpace(req.DisplayName)
	if name == "" { name = strings.Split(email, "@")[0] }
	hash, err := auth.HashPassword(req.Password)
	if err != nil { writeErr(c, 500, "failed to hash password"); return }
	u, err := s.svc.Store().CreateUser(c.Request.Context(), email, name, hash)
	if err != nil {
		if strings.Contains(err.Error(), "duplicate") { writeErr(c, 409, "email already registered"); return }
		writeErr(c, 500, "failed to create user"); return
	}
	token, err := auth.NewToken()
	if err != nil { writeErr(c, 500, "failed to create session"); return }
	ttl := time.Duration(s.svc.Config().SessionTTLHours) * time.Hour
	if _, err := s.svc.Store().CreateSession(c.Request.Context(), u.ID, token, ttl); err != nil { writeErr(c, 500, "failed to create session"); return }
	http.SetCookie(c.Writer, auth.SessionCookie(s.svc.Config().CookieName, token, ttl, s.svc.Config().CookieSecure))
	c.JSON(201, gin.H{"user": gin.H{"id":u.ID,"email":u.Email,"displayName":u.DisplayName}})
}

func (s *Server) login(c *gin.Context) {
	var req authRequest
	if err := c.ShouldBindJSON(&req); err != nil { writeErr(c, 400, "invalid request body"); return }
	email := auth.NormalizeEmail(req.Email)
	u, err := s.svc.Store().GetUserByEmail(c.Request.Context(), email)
	if err != nil || !auth.CheckPassword(u.PasswordHash, req.Password) { writeErr(c, 401, "invalid credentials"); return }
	token, err := auth.NewToken()
	if err != nil { writeErr(c, 500, "failed to create session"); return }
	ttl := time.Duration(s.svc.Config().SessionTTLHours) * time.Hour
	if _, err := s.svc.Store().CreateSession(c.Request.Context(), u.ID, token, ttl); err != nil { writeErr(c, 500, "failed to create session"); return }
	http.SetCookie(c.Writer, auth.SessionCookie(s.svc.Config().CookieName, token, ttl, s.svc.Config().CookieSecure))
	c.JSON(200, gin.H{"user": gin.H{"id":u.ID,"email":u.Email,"displayName":u.DisplayName}})
}

func (s *Server) logout(c *gin.Context) {
	cookie, err := c.Request.Cookie(s.svc.Config().CookieName)
	if err == nil && cookie.Value != "" { _ = s.svc.Store().RevokeSessionByToken(c.Request.Context(), cookie.Value) }
	http.SetCookie(c.Writer, auth.ClearSessionCookie(s.svc.Config().CookieName, s.svc.Config().CookieSecure))
	c.Status(204)
}

func (s *Server) me(c *gin.Context) {
	u := c.MustGet("user").(store.User)
	c.JSON(200, gin.H{"user": gin.H{"id":u.ID,"email":u.Email,"displayName":u.DisplayName}})
}

func (s *Server) requireAuth(c *gin.Context) {
	cookie, err := c.Request.Cookie(s.svc.Config().CookieName)
	if err != nil || cookie.Value == "" { writeErr(c, 401, "authentication required"); c.Abort(); return }
	sess, err := s.svc.Store().GetSessionByToken(c.Request.Context(), cookie.Value)
	if err != nil { writeErr(c, 401, "authentication required"); c.Abort(); return }
	u, err := s.svc.Store().GetUserByID(c.Request.Context(), sess.UserID)
	if err != nil { writeErr(c, 401, "authentication required"); c.Abort(); return }
	c.Set("user", u)
	c.Set("session", sess)
	c.Next()
}

func (s *Server) listUniverses(c *gin.Context) {
	u := c.MustGet("user").(store.User)
	items, err := s.svc.Store().ListUniverses(c.Request.Context(), u.ID)
	if err != nil { writeErr(c, 500, "failed to list universes"); return }
	c.JSON(200, gin.H{"universes": items})
}

func (s *Server) createUniverse(c *gin.Context) {
	u := c.MustGet("user").(store.User)
	var in service.CreateUniverseInput
	if err := c.ShouldBindJSON(&in); err != nil { writeErr(c, 400, "invalid request body"); return }
	uni, tl, err := s.svc.CreateUniverse(c.Request.Context(), u.ID, in)
	if err != nil { writeServiceErr(c, err); return }
	c.JSON(201, gin.H{"universe": uni, "rootTimeline": tl})
}

func (s *Server) getUniverse(c *gin.Context) {
	uid, ok := parseUUID(c, "id"); if !ok { return }
	user := c.MustGet("user").(store.User)
	allowed, err := s.svc.Store().CanReadUniverse(c.Request.Context(), uid, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !allowed { writeErr(c, 403, "forbidden"); return }
	uni, err := s.svc.Store().GetUniverse(c.Request.Context(), uid)
	if err != nil { writeServiceErr(c, err); return }
	factions, _ := s.svc.Store().ListFactions(c.Request.Context(), uid)
	c.JSON(200, gin.H{"universe": uni, "factions": factions})
}

func (s *Server) patchUniverse(c *gin.Context) {
	uid, ok := parseUUID(c, "id"); if !ok { return }
	user := c.MustGet("user").(store.User)
	owner, err := s.svc.Store().IsUniverseOwner(c.Request.Context(), uid, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !owner { writeErr(c, 403, "forbidden"); return }
	uni, err := s.svc.Store().GetUniverse(c.Request.Context(), uid)
	if err != nil { writeServiceErr(c, err); return }
	var req struct { Name *string `json:"name"`; Description *string `json:"description"`; Seed *int64 `json:"seed"`; IsArchived *bool `json:"isArchived"`; Config json.RawMessage `json:"config"` }
	if err := c.ShouldBindJSON(&req); err != nil { writeErr(c, 400, "invalid request body"); return }
	if req.Name != nil { uni.Name = strings.TrimSpace(*req.Name) }
	if req.Description != nil { uni.Description = *req.Description }
	if req.Seed != nil { uni.Seed = *req.Seed }
	if req.IsArchived != nil { uni.IsArchived = *req.IsArchived }
	if len(req.Config) > 0 { uni.Config = req.Config }
	if uni.Name == "" { writeErr(c, 400, "name is required"); return }
	uni, err = s.svc.Store().UpdateUniverse(c.Request.Context(), uni)
	if err != nil { writeServiceErr(c, err); return }
	c.JSON(200, gin.H{"universe": uni})
}

func (s *Server) deleteUniverse(c *gin.Context) {
	uid, ok := parseUUID(c, "id"); if !ok { return }
	user := c.MustGet("user").(store.User)
	owner, err := s.svc.Store().IsUniverseOwner(c.Request.Context(), uid, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !owner { writeErr(c, 403, "forbidden"); return }
	if err := s.svc.Store().DeleteUniverse(c.Request.Context(), uid); err != nil { writeServiceErr(c, err); return }
	c.Status(204)
}

func (s *Server) listTimelines(c *gin.Context) {
	uid, ok := parseUUID(c, "id"); if !ok { return }
	user := c.MustGet("user").(store.User)
	allowed, err := s.svc.Store().CanReadUniverse(c.Request.Context(), uid, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !allowed { writeErr(c, 403, "forbidden"); return }
	items, err := s.svc.Store().ListTimelinesByUniverse(c.Request.Context(), uid)
	if err != nil { writeServiceErr(c, err); return }
	c.JSON(200, gin.H{"timelines": items})
}

func (s *Server) createTimeline(c *gin.Context) {
	uid, ok := parseUUID(c, "id"); if !ok { return }
	user := c.MustGet("user").(store.User)
	owner, err := s.svc.Store().IsUniverseOwner(c.Request.Context(), uid, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !owner { writeErr(c, 403, "forbidden"); return }
	var req struct { Name string `json:"name"`; Description string `json:"description"` }
	if err := c.ShouldBindJSON(&req); err != nil { writeErr(c, 400, "invalid request body"); return }
	if strings.TrimSpace(req.Name) == "" { writeErr(c, 400, "name is required"); return }
	// create root-like timeline at tick 0 using universe factions as initial state
	factions, err := s.svc.Store().ListFactions(c.Request.Context(), uid)
	if err != nil { writeServiceErr(c, err); return }
	tl, err := s.svc.Store().CreateTimeline(c.Request.Context(), store.Timeline{UniverseID: uid, Name: strings.TrimSpace(req.Name), Description: req.Description, CurrentTick:0, Status:"active", Config: json.RawMessage(`{"rules":{}}`)})
	if err != nil { writeServiceErr(c, err); return }
	state := simulation.State{Tick:0}
	for _, f := range factions { state.Factions = append(state.Factions, simulation.Faction{Key:f.Key,Name:f.Name,Population:f.Population,Food:f.Food,Energy:f.Energy,Materials:f.Materials,Technology:int64(f.Technology),Stability:int64(f.Stability)}) }
	if _, err := s.svc.Store().CreateSnapshot(c.Request.Context(), tl.ID, state); err != nil { writeServiceErr(c, err); return }
	c.JSON(201, gin.H{"timeline": tl})
}

func (s *Server) getTimeline(c *gin.Context) {
	id, ok := parseUUID(c, "id"); if !ok { return }
	tl, err := s.svc.Store().GetTimeline(c.Request.Context(), id)
	if err != nil { writeServiceErr(c, err); return }
	user := c.MustGet("user").(store.User)
	allowed, err := s.svc.Store().CanReadUniverse(c.Request.Context(), tl.UniverseID, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !allowed { writeErr(c, 403, "forbidden"); return }
	c.JSON(200, gin.H{"timeline": tl})
}

func (s *Server) patchTimeline(c *gin.Context) {
	id, ok := parseUUID(c, "id"); if !ok { return }
	tl, err := s.svc.Store().GetTimeline(c.Request.Context(), id)
	if err != nil { writeServiceErr(c, err); return }
	user := c.MustGet("user").(store.User)
	owner, err := s.svc.Store().IsUniverseOwner(c.Request.Context(), tl.UniverseID, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !owner { writeErr(c, 403, "forbidden"); return }
	var req struct { Name *string `json:"name"`; Description *string `json:"description"`; Status *string `json:"status"` }
	if err := c.ShouldBindJSON(&req); err != nil { writeErr(c, 400, "invalid request body"); return }
	if req.Name != nil { tl.Name = strings.TrimSpace(*req.Name) }
	if req.Description != nil { tl.Description = *req.Description }
	if req.Status != nil { tl.Status = *req.Status }
	if tl.Name == "" { writeErr(c, 400, "name required"); return }
	tl, err = s.svc.Store().UpdateTimeline(c.Request.Context(), tl)
	if err != nil { writeServiceErr(c, err); return }
	c.JSON(200, gin.H{"timeline": tl})
}

func (s *Server) deleteTimeline(c *gin.Context) {
	id, ok := parseUUID(c, "id"); if !ok { return }
	tl, err := s.svc.Store().GetTimeline(c.Request.Context(), id)
	if err != nil { writeServiceErr(c, err); return }
	user := c.MustGet("user").(store.User)
	owner, err := s.svc.Store().IsUniverseOwner(c.Request.Context(), tl.UniverseID, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !owner { writeErr(c, 403, "forbidden"); return }
	if err := s.svc.Store().DeleteTimeline(c.Request.Context(), id); err != nil { writeServiceErr(c, err); return }
	c.Status(204)
}

func (s *Server) forkTimeline(c *gin.Context) {
	id, ok := parseUUID(c, "id"); if !ok { return }
	tl, err := s.svc.Store().GetTimeline(c.Request.Context(), id)
	if err != nil { writeServiceErr(c, err); return }
	user := c.MustGet("user").(store.User)
	owner, err := s.svc.Store().IsUniverseOwner(c.Request.Context(), tl.UniverseID, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !owner { writeErr(c, 403, "forbidden"); return }
	var req service.ForkInput
	if err := c.ShouldBindJSON(&req); err != nil { writeErr(c, 400, "invalid request body"); return }
	newTL, err := s.svc.ForkTimeline(c.Request.Context(), id, req)
	if err != nil { writeServiceErr(c, err); return }
	c.JSON(201, gin.H{"timeline": newTL})
}

func (s *Server) simulate(c *gin.Context) {
	id, ok := parseUUID(c, "id"); if !ok { return }
	tl, err := s.svc.Store().GetTimeline(c.Request.Context(), id)
	if err != nil { writeServiceErr(c, err); return }
	user := c.MustGet("user").(store.User)
	owner, err := s.svc.Store().IsUniverseOwner(c.Request.Context(), tl.UniverseID, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !owner { writeErr(c, 403, "forbidden"); return }
	var req service.SimulateRequest
	if err := c.ShouldBindJSON(&req); err != nil { writeErr(c, 400, "invalid request body"); return }
	job, err := s.svc.Simulate(c.Request.Context(), id, user.ID, req.Ticks)
	if err != nil { writeServiceErr(c, err); return }
	c.JSON(202, gin.H{"job": job})
}

func (s *Server) listSnapshots(c *gin.Context) {
	id, ok := parseUUID(c, "id"); if !ok { return }
	if !s.canReadTimeline(c, id) { return }
	var fromPtr, toPtr *int64
	if v := c.Query("from"); v != "" { n, err := strconv.ParseInt(v,10,64); if err==nil { fromPtr=&n } }
	if v := c.Query("to"); v != "" { n, err := strconv.ParseInt(v,10,64); if err==nil { toPtr=&n } }
	items, err := s.svc.Store().ListSnapshots(c.Request.Context(), id, fromPtr, toPtr, 2000)
	if err != nil { writeServiceErr(c, err); return }
	c.JSON(200, gin.H{"snapshots": items})
}

func (s *Server) getSnapshot(c *gin.Context) {
	id, ok := parseUUID(c, "id"); if !ok { return }
	if !s.canReadTimeline(c, id) { return }
	tickStr := c.Param("tick")
	tick, err := strconv.ParseInt(tickStr,10,64)
	if err != nil { writeErr(c,400,"invalid tick"); return }
	snap, err := s.svc.Store().GetSnapshot(c.Request.Context(), id, tick)
	if err != nil { writeServiceErr(c, err); return }
	c.JSON(200, gin.H{"snapshot": snap})
}

func (s *Server) listEvents(c *gin.Context) {
	id, ok := parseUUID(c, "id"); if !ok { return }
	if !s.canReadTimeline(c, id) { return }
	items, err := s.svc.Store().ListEvents(c.Request.Context(), id)
	if err != nil { writeServiceErr(c, err); return }
	c.JSON(200, gin.H{"events": items})
}

func (s *Server) createEvent(c *gin.Context) {
	id, ok := parseUUID(c, "id"); if !ok { return }
	tl, err := s.svc.Store().GetTimeline(c.Request.Context(), id)
	if err != nil { writeServiceErr(c, err); return }
	user := c.MustGet("user").(store.User)
	owner, err := s.svc.Store().IsUniverseOwner(c.Request.Context(), tl.UniverseID, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !owner { writeErr(c, 403, "forbidden"); return }
	var req struct { Key string `json:"key"`; Name string `json:"name"`; Description string `json:"description"`; Kind string `json:"kind"`; Trigger json.RawMessage `json:"trigger"`; Effect json.RawMessage `json:"effect"`; ScheduledTick *int64 `json:"scheduledTick"` }
	if err := c.ShouldBindJSON(&req); err != nil { writeErr(c, 400, "invalid request body"); return }
	if strings.TrimSpace(req.Key) == "" || strings.TrimSpace(req.Name) == "" { writeErr(c, 400, "key and name required"); return }
	if req.Kind != "scheduled" && req.Kind != "conditional" { writeErr(c,400,"kind must be scheduled or conditional"); return }
	e := store.Event{TimelineID:id, Key:strings.TrimSpace(req.Key), Name:strings.TrimSpace(req.Name), Description:req.Description, Kind:req.Kind, Trigger:req.Trigger, Effect:req.Effect, Status:"pending", ScheduledTick:req.ScheduledTick}
	if len(e.Trigger) == 0 { e.Trigger = json.RawMessage(`{}`) }
	if len(e.Effect) == 0 { writeErr(c,400,"effect required"); return }
	ev, err := s.svc.Store().CreateEvent(c.Request.Context(), e)
	if err != nil { writeServiceErr(c, err); return }
	c.JSON(201, gin.H{"event": ev})
}

func (s *Server) listFactions(c *gin.Context) {
	id, ok := parseUUID(c, "id"); if !ok { return }
	tl, err := s.svc.Store().GetTimeline(c.Request.Context(), id)
	if err != nil { writeServiceErr(c, err); return }
	user := c.MustGet("user").(store.User)
	allowed, err := s.svc.Store().CanReadUniverse(c.Request.Context(), tl.UniverseID, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !allowed { writeErr(c, 403, "forbidden"); return }
	factions, err := s.svc.Store().ListFactions(c.Request.Context(), tl.UniverseID)
	if err != nil { writeServiceErr(c, err); return }
	c.JSON(200, gin.H{"factions": factions})
}

func (s *Server) getJob(c *gin.Context) {
	id, ok := parseUUID(c, "id"); if !ok { return }
	job, err := s.svc.Store().GetJob(c.Request.Context(), id)
	if err != nil { writeServiceErr(c, err); return }
	tl, err := s.svc.Store().GetTimeline(c.Request.Context(), job.TimelineID)
	if err != nil { writeServiceErr(c, err); return }
	user := c.MustGet("user").(store.User)
	allowed, err := s.svc.Store().CanReadUniverse(c.Request.Context(), tl.UniverseID, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !allowed { writeErr(c, 403, "forbidden"); return }
	c.JSON(200, gin.H{"job": job})
}

func (s *Server) cancelJob(c *gin.Context) {
	id, ok := parseUUID(c, "id"); if !ok { return }
	job, err := s.svc.Store().GetJob(c.Request.Context(), id)
	if err != nil { writeServiceErr(c, err); return }
	tl, err := s.svc.Store().GetTimeline(c.Request.Context(), job.TimelineID)
	if err != nil { writeServiceErr(c, err); return }
	user := c.MustGet("user").(store.User)
	owner, err := s.svc.Store().IsUniverseOwner(c.Request.Context(), tl.UniverseID, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !owner { writeErr(c, 403, "forbidden"); return }
	if err := s.svc.CancelJob(c.Request.Context(), id); err != nil { writeServiceErr(c, err); return }
	c.JSON(200, gin.H{"status":"cancelled"})
}

func (s *Server) streamJob(c *gin.Context) {
	id, ok := parseUUID(c, "id"); if !ok { return }
	job, err := s.svc.Store().GetJob(c.Request.Context(), id)
	if err != nil { writeServiceErr(c, err); return }
	tl, err := s.svc.Store().GetTimeline(c.Request.Context(), job.TimelineID)
	if err != nil { writeServiceErr(c, err); return }
	user := c.MustGet("user").(store.User)
	allowed, err := s.svc.Store().CanReadUniverse(c.Request.Context(), tl.UniverseID, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !allowed { writeErr(c, 403, "forbidden"); return }
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")
	flusher, okf := c.Writer.(http.Flusher)
	if !okf { writeErr(c,500,"streaming unsupported"); return }
	ctx := c.Request.Context()
	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()
	for {
		j, err := s.svc.Store().GetJob(ctx, id)
		if err != nil { return }
		b, _ := json.Marshal(j)
		_, _ = c.Writer.Write([]byte("event: job\n"))
		_, _ = c.Writer.Write([]byte("data: "))
		_, _ = c.Writer.Write(b)
		_, _ = c.Writer.Write([]byte("\n\n"))
		flusher.Flush()
		if j.Status == "completed" || j.Status == "failed" || j.Status == "cancelled" { return }
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s *Server) compare(c *gin.Context) {
	var req struct { Left string `json:"leftTimelineId"`; Right string `json:"rightTimelineId"`; Tick int64 `json:"tick"` }
	if err := c.ShouldBindJSON(&req); err != nil { writeErr(c, 400, "invalid request body"); return }
	left, err := uuid.Parse(req.Left); if err != nil { writeErr(c,400,"invalid leftTimelineId"); return }
	right, err := uuid.Parse(req.Right); if err != nil { writeErr(c,400,"invalid rightTimelineId"); return }
	if !s.canReadTimeline(c, left) || !s.canReadTimeline(c, right) { return }
	res, err := s.svc.Compare(c.Request.Context(), left, right, req.Tick)
	if err != nil { writeServiceErr(c, err); return }
	c.JSON(200, res)
}

func (s *Server) listFactionsForTimeline(c *gin.Context, timelineID uuid.UUID) {}
func (s *Server) canReadTimeline(c *gin.Context, timelineID uuid.UUID) bool {
	tl, err := s.svc.Store().GetTimeline(c.Request.Context(), timelineID)
	if err != nil { writeServiceErr(c, err); return false }
	user := c.MustGet("user").(store.User)
	allowed, err := s.svc.Store().CanReadUniverse(c.Request.Context(), tl.UniverseID, user.ID)
	if err != nil { writeServiceErr(c, err); return false }
	if !allowed { writeErr(c, 403, "forbidden"); return false }
	return true
}

func (s *Server) exportUniverse(c *gin.Context) {
	uid, ok := parseUUID(c, "id"); if !ok { return }
	user := c.MustGet("user").(store.User)
	allowed, err := s.svc.Store().CanReadUniverse(c.Request.Context(), uid, user.ID)
	if err != nil { writeServiceErr(c, err); return }
	if !allowed { writeErr(c, 403, "forbidden"); return }
	uni, err := s.svc.Store().GetUniverse(c.Request.Context(), uid)
	if err != nil { writeServiceErr(c, err); return }
	factions, _ := s.svc.Store().ListFactions(c.Request.Context(), uid)
	timelines, _ := s.svc.Store().ListTimelinesByUniverse(c.Request.Context(), uid)
	// export snapshots/events per timeline (bounded)
	type TLExport struct { Timeline store.Timeline `json:"timeline"`; Snapshots []store.Snapshot `json:"snapshots"`; Events []store.Event `json:"events"` }
	var tls []TLExport
	for _, tl := range timelines {
		snaps, _ := s.svc.Store().ListSnapshots(c.Request.Context(), tl.ID, nil, nil, 5000)
		evs, _ := s.svc.Store().ListEvents(c.Request.Context(), tl.ID)
		tls = append(tls, TLExport{Timeline: tl, Snapshots: snaps, Events: evs})
	}
	c.JSON(200, gin.H{"version":1,"universe":uni,"factions":factions,"timelines":tls})
}

func (s *Server) importUniverse(c *gin.Context) {
	user := c.MustGet("user").(store.User)
	var req struct {
		Version int `json:"version"`
		Universe struct { Name string `json:"name"`; Description string `json:"description"`; Seed int64 `json:"seed"`; Config json.RawMessage `json:"config"` } `json:"universe"`
		Factions []store.FactionInput `json:"factions"`
	}
	if err := c.ShouldBindJSON(&req); err != nil { writeErr(c,400,"invalid import document"); return }
	if req.Version != 1 { writeErr(c,400,"unsupported import version"); return }
	uni, tl, err := s.svc.CreateUniverse(c.Request.Context(), user.ID, service.CreateUniverseInput{Name:req.Universe.Name, Description:req.Universe.Description, Seed:req.Universe.Seed, Config:req.Universe.Config, Factions:req.Factions})
	if err != nil { writeServiceErr(c, err); return }
	c.JSON(201, gin.H{"universe": uni, "rootTimeline": tl})
}

func parseUUID(c *gin.Context, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(c.Param(name))
	if err != nil { writeErr(c, 400, "invalid id"); return uuid.Nil, false }
	return id, true
}

func writeErr(c *gin.Context, status int, msg string) {
	c.JSON(status, gin.H{"error": gin.H{"message": msg}})
}

func writeServiceErr(c *gin.Context, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeErr(c, 404, "not found")
	case errors.Is(err, store.ErrUnauthorized):
		writeErr(c, 401, "unauthorized")
	case errors.Is(err, store.ErrForbidden):
		writeErr(c, 403, "forbidden")
	case errors.Is(err, store.ErrConflict):
		writeErr(c, 409, err.Error())
	case errors.Is(err, store.ErrInvalidInput):
		writeErr(c, 400, strings.TrimPrefix(err.Error(), "invalid input: "))
	case strings.Contains(strings.ToLower(err.Error()), "invalid"):
		writeErr(c, 400, err.Error())
	case strings.Contains(strings.ToLower(err.Error()), "conflict"):
		writeErr(c, 409, err.Error())
	default:
		writeErr(c, 500, "internal server error")
	}
}
