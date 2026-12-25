package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"chronos/internal/sim"
	"chronos/internal/store"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

type timelineResponse struct {
	ID          string          `json:"id"`
	UniverseID  string          `json:"universe_id"`
	ParentID    *string         `json:"parent_id"`
	ForkTick    int64           `json:"fork_tick"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Seed        int64           `json:"seed"`
	Config      json.RawMessage `json:"config,omitempty"`
	CurrentTick int64           `json:"current_tick"`
	StateHash   *string         `json:"state_hash,omitempty"`
	Status      string          `json:"status"`
	Access      string          `json:"access,omitempty"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

func (s *Server) toTimelineResponse(c *gin.Context, t *store.Timeline, access string, includeConfig bool) timelineResponse {
	resp := timelineResponse{
		ID: t.ID, UniverseID: t.UniverseID, ParentID: t.ParentID, ForkTick: t.ForkTick,
		Name: t.Name, Description: t.Description, Seed: t.Seed, CurrentTick: t.CurrentTick,
		StateHash: t.StateHash, Status: t.Status, Access: access, CreatedAt: t.CreatedAt, UpdatedAt: t.UpdatedAt,
	}
	if includeConfig {
		resp.Config = t.Config
	}
	return resp
}

func (s *Server) registerTimelineRoutes(rg *gin.RouterGroup) {
	rg.GET("/universes/:id/timelines", s.listTimelines)
	rg.POST("/universes/:id/timelines", s.createTimeline)
	rg.GET("/timelines/:id", s.getTimeline)
	rg.PATCH("/timelines/:id", s.patchTimeline)
	rg.DELETE("/timelines/:id", s.deleteTimeline)
	rg.POST("/timelines/:id/fork", s.forkTimeline)
	rg.POST("/timelines/:id/simulate", s.simulateTimeline)
	rg.POST("/timelines/:id/replay", s.replayTimeline)
	rg.GET("/timelines/:id/snapshots", s.listSnapshots)
	rg.GET("/timelines/:id/snapshots/:tick", s.getSnapshot)
	rg.GET("/timelines/:id/events", s.listEvents)
	rg.POST("/timelines/:id/events", s.createEvent)
	rg.PATCH("/timelines/:id/events/:eventId", s.updateEvent)
	rg.DELETE("/timelines/:id/events/:eventId", s.deleteEvent)
	rg.GET("/timelines/:id/jobs", s.listJobs)
	rg.GET("/timelines/:id/stream", s.streamTimeline)
}

func (s *Server) listTimelines(c *gin.Context) {
	universeID := c.Param("id")
	access, ok := s.requireRead(c, universeID)
	if !ok {
		return
	}
	items, err := s.store.ListTimelines(c.Request.Context(), universeID)
	if err != nil {
		respondError(c, err)
		return
	}
	out := make([]timelineResponse, 0, len(items))
	for i := range items {
		out = append(out, s.toTimelineResponse(c, &items[i], access, false))
	}
	c.JSON(http.StatusOK, gin.H{"timelines": out})
}

type createTimelineRequest struct {
	SourceTimelineID *string `json:"source_timeline_id"`
	ForkTick         *int64  `json:"fork_tick"`
	Name             string  `json:"name"`
	Description      string  `json:"description"`
}

func (s *Server) createTimeline(c *gin.Context) {
	universeID := c.Param("id")
	if _, ok := s.requireOwner(c, universeID); !ok {
		return
	}
	var req createTimelineRequest
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	sourceID := req.SourceTimelineID
	if sourceID == nil || *sourceID == "" {
		root, err := s.store.RootTimelineID(c.Request.Context(), universeID)
		if err != nil {
			respondError(c, err)
			return
		}
		sourceID = &root
	}
	source, err := s.store.GetTimeline(c.Request.Context(), *sourceID)
	if err != nil {
		respondError(c, errNotFound("source timeline not found"))
		return
	}
	if source.UniverseID != universeID {
		respondError(c, errNotFound("source timeline not found"))
		return
	}
	forkTick := source.CurrentTick
	if req.ForkTick != nil {
		forkTick = *req.ForkTick
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = fmt.Sprintf("Fork of %s @ %d", source.Name, forkTick)
	}
	t, err := s.store.ForkTimeline(c.Request.Context(), source.ID, name, req.Description, forkTick)
	if err != nil {
		respondError(c, validation(err))
		return
	}
	c.JSON(http.StatusCreated, gin.H{"timeline": s.toTimelineResponse(c, t, "owner", true)})
}

func (s *Server) getTimeline(c *gin.Context) {
	t, access, ok := s.requireTimelineLoad(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, gin.H{"timeline": s.toTimelineResponse(c, t, access, true)})
}

type patchTimelineRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Status      *string `json:"status"`
}

func (s *Server) patchTimeline(c *gin.Context) {
	t, _, ok := s.requireTimelineLoad(c)
	if !ok {
		return
	}
	if _, ok := s.requireOwner(c, t.UniverseID); !ok {
		return
	}
	var req patchTimelineRequest
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	patch := store.TimelinePatch{Name: req.Name, Description: req.Description}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 200 {
			respondError(c, validation(errors.New("name must be 1..200 characters")))
			return
		}
		patch.Name = &name
	}
	if req.Status != nil {
		st := *req.Status
		if st != "active" && st != "archived" {
			respondError(c, validation(errors.New("status must be active or archived")))
			return
		}
		patch.Status = &st
	}
	updated, err := s.store.UpdateTimeline(c.Request.Context(), t.ID, patch)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"timeline": s.toTimelineResponse(c, updated, "owner", true)})
}

func (s *Server) deleteTimeline(c *gin.Context) {
	t, _, ok := s.requireTimelineLoad(c)
	if !ok {
		return
	}
	if _, ok := s.requireOwner(c, t.UniverseID); !ok {
		return
	}
	confirm := c.Query("confirm")
	if confirm != t.Name {
		respondError(c, errConflict("confirmation failed: pass ?confirm=<timeline name> to delete"))
		return
	}
	if err := s.store.DeleteTimeline(c.Request.Context(), t.ID); err != nil {
		if errors.Is(err, store.ErrTimelineDelete) {
			respondError(c, errConflict(err.Error()))
			return
		}
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type forkRequest struct {
	ForkTick    *int64 `json:"fork_tick"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (s *Server) forkTimeline(c *gin.Context) {
	parent, _, ok := s.requireTimelineLoad(c)
	if !ok {
		return
	}
	if _, ok := s.requireOwner(c, parent.UniverseID); !ok {
		return
	}
	var req forkRequest
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	forkTick := parent.CurrentTick
	if req.ForkTick != nil {
		forkTick = *req.ForkTick
	}
	if forkTick < 0 || forkTick > parent.CurrentTick {
		respondError(c, validation(fmt.Errorf("invalid fork tick %d (valid range 0..%d)", forkTick, parent.CurrentTick)))
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = fmt.Sprintf("Fork of %s @ %d", parent.Name, forkTick)
	}
	child, err := s.store.ForkTimeline(c.Request.Context(), parent.ID, name, req.Description, forkTick)
	if err != nil {
		respondError(c, validation(err))
		return
	}
	c.JSON(http.StatusCreated, gin.H{"timeline": s.toTimelineResponse(c, child, "owner", true)})
}

type simulateRequest struct {
	Ticks int64 `json:"ticks"`
}

func (s *Server) simulateTimeline(c *gin.Context) {
	t, _, ok := s.requireTimelineLoad(c)
	if !ok {
		return
	}
	u, ok := requireUser(c)
	if !ok {
		return
	}
	if access, _ := s.store.UniverseAccess(c.Request.Context(), t.UniverseID, u.ID); access != "owner" {
		respondError(c, errForbidden("only the universe owner can run simulations"))
		return
	}
	var req simulateRequest
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	if req.Ticks < 1 || req.Ticks > sim.MaxTicksPerJobLimit {
		respondError(c, validation(fmt.Errorf("ticks must be between 1 and %d", sim.MaxTicksPerJobLimit)))
		return
	}
	if t.Status != "active" {
		respondError(c, errConflict("cannot simulate an archived timeline"))
		return
	}
	job, err := s.store.CreateJob(c.Request.Context(), t.ID, req.Ticks, u.ID)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			respondError(c, errConflict(err.Error()))
			return
		}
		respondError(c, err)
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"job": jobResponse(job)})
}

type replayRequest struct {
	FromTick int64 `json:"from_tick"`
	ToTick   int64 `json:"to_tick"`
}

func (s *Server) replayTimeline(c *gin.Context) {
	t, access, ok := s.requireTimelineLoad(c)
	if !ok {
		return
	}
	var req replayRequest
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	if req.FromTick < 0 || req.ToTick < req.FromTick {
		respondError(c, validation(errors.New("require 0 <= from_tick <= to_tick")))
		return
	}
	maxWindow := t.CurrentTick + sim.MaxTicksPerJobLimit
	if req.ToTick > maxWindow {
		respondError(c, validation(fmt.Errorf("to_tick exceeds replay limit %d", maxWindow)))
		return
	}
	cfg, err := s.store.LoadTimelineConfig(c.Request.Context(), t.ID)
	if err != nil {
		respondError(c, err)
		return
	}
	state, execs, err := s.store.ReplayTimeline(c.Request.Context(), t.ID, req.FromTick, req.ToTick)
	if err != nil {
		respondError(c, err)
		return
	}
	history, err := s.store.ListExecutions(c.Request.Context(), t.ID, req.FromTick)
	if err != nil {
		respondError(c, err)
		return
	}
	combined := make([]sim.Execution, 0, len(history)+len(execs))
	for _, x := range history {
		combined = append(combined, sim.Execution{EventID: x.EventID, Tick: x.Tick})
	}
	combined = append(combined, execs...)
	hash, err := sim.HashCanonicalState(cfg, state, combined)
	if err != nil {
		respondError(c, err)
		return
	}
	_ = access
	c.JSON(http.StatusOK, gin.H{
		"timeline_id": t.ID,
		"from_tick":   req.FromTick,
		"to_tick":     req.ToTick,
		"state":       state,
		"executions":  execs,
		"state_hash":  hash,
	})
}

func (s *Server) listSnapshots(c *gin.Context) {
	t, _, ok := s.requireTimelineLoad(c)
	if !ok {
		return
	}
	items, err := s.store.ListSnapshots(c.Request.Context(), t.ID)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"snapshots": items})
}

func (s *Server) getSnapshot(c *gin.Context) {
	t, _, ok := s.requireTimelineLoad(c)
	if !ok {
		return
	}
	var tick int64
	if _, err := fmt.Sscanf(c.Param("tick"), "%d", &tick); err != nil || tick < 0 {
		respondError(c, errBadRequest("tick must be a non-negative integer"))
		return
	}
	sn, err := s.store.GetSnapshot(c.Request.Context(), t.ID, tick)
	if err != nil {
		respondError(c, errNotFound("snapshot not found"))
		return
	}
	if err := s.store.VerifySnapshot(c.Request.Context(), t.ID, tick); err != nil {
		respondError(c, newAPIError(http.StatusInternalServerError, CodeInternal, "snapshot integrity check failed: "+err.Error()))
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"timeline_id": t.ID,
		"tick":        sn.Tick,
		"state":       json.RawMessage(sn.State),
		"state_hash":  sn.StateHash,
		"verified":    true,
	})
}

type eventRequest struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	Trigger     sim.Trigger  `json:"trigger"`
	Effects     []sim.Effect `json:"effects"`
	Enabled     *bool        `json:"enabled"`
}

func toEventDefinition(req eventRequest) sim.EventDefinition {
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	id := strings.TrimSpace(req.ID)
	if id == "" {
		raw := strings.ReplaceAll(uuid.NewString(), "-", "")
		id = "evt_" + raw[:12]
	}
	return sim.EventDefinition{ID: id, Name: req.Name, Description: req.Description, Trigger: req.Trigger, Effects: req.Effects, Enabled: enabled}
}

func eventResponse(r *store.EventRecord) gin.H {
	return gin.H{
		"id": r.EventID, "name": r.Name, "description": r.Description,
		"trigger": json.RawMessage(r.Trigger), "effects": json.RawMessage(r.Effects),
		"enabled": r.Enabled, "status": r.Status, "execution_tick": r.ExecutionTick,
	}
}

func (s *Server) listEvents(c *gin.Context) {
	t, _, ok := s.requireTimelineLoad(c)
	if !ok {
		return
	}
	items, err := s.store.ListEvents(c.Request.Context(), t.ID)
	if err != nil {
		respondError(c, err)
		return
	}
	out := make([]gin.H, 0, len(items))
	for i := range items {
		out = append(out, eventResponse(&items[i]))
	}
	c.JSON(http.StatusOK, gin.H{"events": out})
}

func (s *Server) createEvent(c *gin.Context) {
	t, _, ok := s.requireTimelineLoad(c)
	if !ok {
		return
	}
	if _, ok := s.requireOwner(c, t.UniverseID); !ok {
		return
	}
	var req eventRequest
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	rec, err := s.store.CreateEvent(c.Request.Context(), t.ID, func() *sim.EventDefinition { d := toEventDefinition(req); return &d }())
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			respondError(c, errConflict("an event with this identifier already exists"))
			return
		}
		respondError(c, validation(err))
		return
	}
	c.JSON(http.StatusCreated, gin.H{"event": eventResponse(rec)})
}

func (s *Server) updateEvent(c *gin.Context) {
	t, _, ok := s.requireTimelineLoad(c)
	if !ok {
		return
	}
	if _, ok := s.requireOwner(c, t.UniverseID); !ok {
		return
	}
	var req eventRequest
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	req.ID = c.Param("eventId")
	def := toEventDefinition(req)
	rec, err := s.store.UpdateEvent(c.Request.Context(), t.ID, c.Param("eventId"), &def)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			respondError(c, errNotFound("event not found"))
			return
		}
		respondError(c, validation(err))
		return
	}
	c.JSON(http.StatusOK, gin.H{"event": eventResponse(rec)})
}

func (s *Server) deleteEvent(c *gin.Context) {
	t, _, ok := s.requireTimelineLoad(c)
	if !ok {
		return
	}
	if _, ok := s.requireOwner(c, t.UniverseID); !ok {
		return
	}
	if err := s.store.DeleteEvent(c.Request.Context(), t.ID, c.Param("eventId")); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			respondError(c, errNotFound("event not found"))
			return
		}
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func jobResponse(j *store.Job) gin.H {
	errMsg := ""
	if j.Error != nil {
		errMsg = *j.Error
	}
	return gin.H{
		"id": j.ID, "timeline_id": j.TimelineID, "requested_ticks": j.RequestedTicks,
		"status": j.Status, "current_tick": j.CurrentTick, "error": errMsg,
		"cancel_requested": j.CancelRequested, "created_at": j.CreatedAt,
		"started_at": j.StartedAt, "finished_at": j.FinishedAt,
	}
}

func (s *Server) listJobs(c *gin.Context) {
	t, _, ok := s.requireTimelineLoad(c)
	if !ok {
		return
	}
	jobs, err := s.store.ListJobsForTimeline(c.Request.Context(), t.ID)
	if err != nil {
		respondError(c, err)
		return
	}
	out := make([]gin.H, 0, len(jobs))
	for i := range jobs {
		out = append(out, jobResponse(&jobs[i]))
	}
	c.JSON(http.StatusOK, gin.H{"jobs": out})
}
