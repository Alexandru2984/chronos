package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"chronos/internal/service"
	"chronos/internal/sim"
)

type sessionResponse struct {
	User      service.User `json:"user"`
	CSRFToken string       `json:"csrfToken"`
}

type credentials struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"displayName"`
}

func (s *Server) register(c *gin.Context) {
	var in credentials
	if !decode(c, &in, 8<<10) {
		return
	}
	if !s.byIP.allow(c.ClientIP()) {
		tooManyAttempts(c)
		return
	}
	user, session, err := s.svc.Register(c.Request.Context(), in.Email, in.Password, in.DisplayName)
	if err != nil {
		fail(c, err)
		return
	}
	s.setSession(c, session)
	c.JSON(http.StatusCreated, sessionResponse{User: user, CSRFToken: csrfToken(session.Token)})
}

func (s *Server) login(c *gin.Context) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(c, &in, 8<<10) {
		return
	}
	if !s.byIP.allow(c.ClientIP()) || !s.byEmail.allow(normalizedEmail(in.Email)) {
		tooManyAttempts(c)
		return
	}
	user, session, err := s.svc.Login(c.Request.Context(), in.Email, in.Password)
	if err != nil {
		fail(c, err)
		return
	}
	s.setSession(c, session)
	c.JSON(http.StatusOK, sessionResponse{User: user, CSRFToken: csrfToken(session.Token)})
}

func (s *Server) logout(c *gin.Context) {
	if err := s.svc.Logout(c.Request.Context(), c.GetString(tokenKey)); err != nil {
		fail(c, err)
		return
	}
	s.clearSession(c)
	c.Status(http.StatusNoContent)
}

func (s *Server) me(c *gin.Context) {
	c.JSON(http.StatusOK, sessionResponse{User: currentUser(c), CSRFToken: csrfToken(c.GetString(tokenKey))})
}

func (s *Server) updateProfile(c *gin.Context) {
	var in struct {
		DisplayName string `json:"displayName"`
	}
	if !decode(c, &in, 8<<10) {
		return
	}
	user, err := s.svc.UpdateProfile(c.Request.Context(), currentUser(c).ID, in.DisplayName)
	respond(c, http.StatusOK, user, err)
}

func (s *Server) changePassword(c *gin.Context) {
	var in struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if !decode(c, &in, 8<<10) {
		return
	}
	user := currentUser(c)
	if !s.byEmail.allow(user.Email) {
		tooManyAttempts(c)
		return
	}
	respondEmpty(c, s.svc.ChangePassword(c.Request.Context(), user.ID, c.GetString(tokenKey), in.CurrentPassword, in.NewPassword))
}

func respond(c *gin.Context, status int, body any, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	c.JSON(status, body)
}

func respondEmpty(c *gin.Context, err error) {
	if err != nil {
		fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// Universes.

func (s *Server) listUniverses(c *gin.Context) {
	list, err := s.svc.ListUniverses(c.Request.Context(), currentUser(c).ID, c.Query("archived") == "true")
	respond(c, http.StatusOK, gin.H{"universes": list}, err)
}

func (s *Server) createUniverse(c *gin.Context) {
	var in service.UniverseInput
	if !decode(c, &in, bodyLimit) {
		return
	}
	u, err := s.svc.CreateUniverse(c.Request.Context(), currentUser(c).ID, in)
	if err == nil {
		c.Header("Location", "/api/v1/universes/"+u.ID.String())
	}
	respond(c, http.StatusCreated, u, err)
}

func (s *Server) getUniverse(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		u, err := s.svc.GetUniverse(c.Request.Context(), currentUser(c).ID, id)
		respond(c, http.StatusOK, u, err)
	}
}

func (s *Server) updateUniverse(c *gin.Context) {
	id, ok := pathID(c, "id")
	var in service.UniversePatch
	if !ok || !decode(c, &in, bodyLimit) {
		return
	}
	u, err := s.svc.UpdateUniverse(c.Request.Context(), currentUser(c).ID, id, in)
	respond(c, http.StatusOK, u, err)
}

func (s *Server) deleteUniverse(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		respondEmpty(c, s.svc.DeleteUniverse(c.Request.Context(), currentUser(c).ID, id))
	}
}

func (s *Server) duplicateUniverse(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		u, err := s.svc.Duplicate(c.Request.Context(), currentUser(c).ID, id)
		respond(c, http.StatusCreated, u, err)
	}
}

func (s *Server) setArchived(archived bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		if id, ok := pathID(c, "id"); ok {
			u, err := s.svc.SetArchived(c.Request.Context(), currentUser(c).ID, id, archived)
			respond(c, http.StatusOK, u, err)
		}
	}
}

func (s *Server) exportUniverse(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	doc, err := s.svc.Export(c.Request.Context(), currentUser(c).ID, id)
	if err != nil {
		fail(c, err)
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="chronos-universe-%s.json"`, id))
	c.JSON(http.StatusOK, doc)
}

func (s *Server) importUniverse(c *gin.Context) {
	var doc service.Document
	if !decode(c, &doc, importBodyLimit) {
		return
	}
	u, err := s.svc.Import(c.Request.Context(), currentUser(c).ID, doc)
	respond(c, http.StatusCreated, u, err)
}

func (s *Server) listShares(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		shares, err := s.svc.ListShares(c.Request.Context(), currentUser(c).ID, id)
		respond(c, http.StatusOK, gin.H{"shares": shares}, err)
	}
}

func (s *Server) addShare(c *gin.Context) {
	id, ok := pathID(c, "id")
	var in struct {
		Email string `json:"email"`
	}
	if !ok || !decode(c, &in, 8<<10) {
		return
	}
	user := currentUser(c)
	// Sharing reveals whether an address is registered, so it is rate limited.
	if !s.byEmail.allow("share:" + user.ID.String()) {
		tooManyAttempts(c)
		return
	}
	respondEmpty(c, s.svc.AddShare(c.Request.Context(), user.ID, id, in.Email))
}

func (s *Server) removeShare(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	if target, ok := pathID(c, "userId"); ok {
		respondEmpty(c, s.svc.RemoveShare(c.Request.Context(), currentUser(c).ID, id, target))
	}
}

// Timelines.

func (s *Server) listTimelines(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		list, err := s.svc.ListTimelines(c.Request.Context(), currentUser(c).ID, id)
		respond(c, http.StatusOK, gin.H{"timelines": list}, err)
	}
}

func (s *Server) createTimeline(c *gin.Context) {
	id, ok := pathID(c, "id")
	var in struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if !ok || !decode(c, &in, bodyLimit) {
		return
	}
	t, err := s.svc.CreateRootTimeline(c.Request.Context(), currentUser(c).ID, id, in.Name, in.Description)
	respond(c, http.StatusCreated, t, err)
}

func (s *Server) getTimeline(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		t, err := s.svc.GetTimeline(c.Request.Context(), currentUser(c).ID, id)
		respond(c, http.StatusOK, t, err)
	}
}

func (s *Server) updateTimeline(c *gin.Context) {
	id, ok := pathID(c, "id")
	var in service.TimelinePatch
	if !ok || !decode(c, &in, bodyLimit) {
		return
	}
	t, err := s.svc.UpdateTimeline(c.Request.Context(), currentUser(c).ID, id, in)
	respond(c, http.StatusOK, t, err)
}

func (s *Server) deleteTimeline(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		respondEmpty(c, s.svc.DeleteTimeline(c.Request.Context(), currentUser(c).ID, id))
	}
}

func (s *Server) fork(c *gin.Context) {
	id, ok := pathID(c, "id")
	var in struct {
		Tick        *int64          `json:"tick"`
		Name        string          `json:"name"`
		Description string          `json:"description"`
		Seed        *int64          `json:"seed"`
		Params      json.RawMessage `json:"params"`
		Rules       *[]sim.Rule     `json:"rules"`
		Events      []sim.Event     `json:"events"`
	}
	if !ok || !decode(c, &in, bodyLimit) {
		return
	}
	if in.Tick == nil {
		writeError(c, http.StatusUnprocessableEntity, "validation_failed", "validation failed",
			[]sim.FieldError{{Field: "tick", Message: "is required"}})
		return
	}
	t, err := s.svc.Fork(c.Request.Context(), currentUser(c).ID, id, service.ForkInput{
		Tick: *in.Tick, Name: in.Name, Description: in.Description, Seed: in.Seed,
		Params: in.Params, Rules: in.Rules, Events: in.Events,
	})
	respond(c, http.StatusCreated, t, err)
}

func (s *Server) simulate(c *gin.Context) {
	id, ok := pathID(c, "id")
	var in struct {
		Ticks int64 `json:"ticks"`
	}
	if !ok || !decode(c, &in, 8<<10) {
		return
	}
	job, err := s.svc.Simulate(c.Request.Context(), currentUser(c).ID, id, in.Ticks)
	if err == nil {
		c.Header("Location", "/api/v1/jobs/"+job.ID.String())
	}
	respond(c, http.StatusAccepted, job, err)
}

func (s *Server) listJobs(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		jobs, err := s.svc.ListJobs(c.Request.Context(), currentUser(c).ID, id)
		respond(c, http.StatusOK, gin.H{"jobs": jobs}, err)
	}
}

// optionalInt parses a non-negative integer query parameter.
func optionalInt(c *gin.Context, name string) (*int64, bool) {
	raw := c.Query(name)
	if raw == "" {
		return nil, true
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 0 {
		writeError(c, http.StatusBadRequest, "invalid_query", "'"+name+"' must be a non-negative integer", nil)
		return nil, false
	}
	return &n, true
}

func (s *Server) replay(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	toTick, ok := optionalInt(c, "toTick")
	if !ok {
		return
	}
	report, err := s.svc.Replay(c.Request.Context(), currentUser(c).ID, id, toTick)
	respond(c, http.StatusOK, report, err)
}

func (s *Server) listSnapshots(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	from, ok := optionalInt(c, "from")
	if !ok {
		return
	}
	to, ok := optionalInt(c, "to")
	if !ok {
		return
	}
	limit, ok := optionalInt(c, "limit")
	if !ok {
		return
	}
	var points int64
	if limit != nil {
		points = *limit
	}
	page, err := s.svc.ListSnapshots(c.Request.Context(), currentUser(c).ID, id, from, to, points, c.Query("factions") == "true")
	respond(c, http.StatusOK, page, err)
}

func (s *Server) getSnapshot(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	tick, err := strconv.ParseInt(c.Param("tick"), 10, 64)
	if err != nil || tick < 0 {
		writeError(c, http.StatusNotFound, "not_found", "resource not found", nil)
		return
	}
	snapshot, err := s.svc.GetSnapshot(c.Request.Context(), currentUser(c).ID, id, tick)
	respond(c, http.StatusOK, snapshot, err)
}

func (s *Server) listEvents(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		list, err := s.svc.ListEvents(c.Request.Context(), currentUser(c).ID, id)
		respond(c, http.StatusOK, list, err)
	}
}

func (s *Server) addEvent(c *gin.Context) {
	id, ok := pathID(c, "id")
	var in sim.Event
	if !ok || !decode(c, &in, 64<<10) {
		return
	}
	info, err := s.svc.AddEvent(c.Request.Context(), currentUser(c).ID, id, in)
	respond(c, http.StatusCreated, info, err)
}

func (s *Server) cancelEvent(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		respondEmpty(c, s.svc.CancelEvent(c.Request.Context(), currentUser(c).ID, id, c.Param("eventId")))
	}
}

func (s *Server) compare(c *gin.Context) {
	var in service.CompareInput
	if !decode(c, &in, 8<<10) {
		return
	}
	result, err := s.svc.Compare(c.Request.Context(), currentUser(c).ID, in)
	respond(c, http.StatusOK, result, err)
}

// Jobs.

func (s *Server) getJob(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		job, err := s.svc.GetJob(c.Request.Context(), currentUser(c).ID, id)
		respond(c, http.StatusOK, job, err)
	}
}

func (s *Server) cancelJob(c *gin.Context) {
	if id, ok := pathID(c, "id"); ok {
		job, err := s.svc.CancelJob(c.Request.Context(), currentUser(c).ID, id)
		respond(c, http.StatusOK, job, err)
	}
}

const (
	maxStreamsPerUser = 10
	maxStreamDuration = 15 * time.Minute
	heartbeatEvery    = 15 * time.Second
)

func (s *Server) reserveStream(userID uuid.UUID) (func(), bool) {
	key := userID.String()
	s.streamMu.Lock()
	defer s.streamMu.Unlock()
	if s.streams[key] >= maxStreamsPerUser {
		return nil, false
	}
	s.streams[key]++
	return func() {
		s.streamMu.Lock()
		defer s.streamMu.Unlock()
		if s.streams[key]--; s.streams[key] <= 0 {
			delete(s.streams, key)
		}
	}, true
}

// streamJob sends job progress as server-sent events: "progress" while the job
// is unfinished and one final "done".
func (s *Server) streamJob(c *gin.Context) {
	id, ok := pathID(c, "id")
	if !ok {
		return
	}
	ctx := c.Request.Context()
	user := currentUser(c)
	// Subscribe before the first read so no commit can be missed.
	updates, unsubscribe := s.svc.Hub.Subscribe(id)
	defer unsubscribe()
	job, err := s.svc.GetJob(ctx, user.ID, id)
	if err != nil {
		fail(c, err)
		return
	}
	release, ok := s.reserveStream(user.ID)
	if !ok {
		writeError(c, http.StatusTooManyRequests, "stream_limit", "too many open progress streams", nil)
		return
	}
	defer release()

	header := c.Writer.Header()
	header.Set("Content-Type", "text/event-stream")
	header.Set("X-Accel-Buffering", "no")
	controller := http.NewResponseController(c.Writer)
	send := func(payload string) bool {
		_ = controller.SetWriteDeadline(time.Now().Add(10 * time.Second))
		if _, err := c.Writer.WriteString(payload); err != nil {
			return false
		}
		c.Writer.Flush()
		return true
	}

	poll := time.NewTicker(time.Second)
	defer poll.Stop()
	heartbeat := time.NewTicker(heartbeatEvery)
	defer heartbeat.Stop()
	expired := time.After(maxStreamDuration)
	last := ""
	for {
		data, err := json.Marshal(job)
		if err != nil {
			return
		}
		name := "progress"
		if job.Finished() {
			name = "done"
		}
		if message := "event: " + name + "\ndata: " + strings.TrimSpace(string(data)) + "\n\n"; message != last {
			if !send(message) {
				return
			}
			last = message
		}
		if job.Finished() {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-s.shutdown:
			return
		case <-expired:
			return
		case <-heartbeat.C:
			if !send(": keep-alive\n\n") {
				return
			}
			continue
		case <-updates:
		case <-poll.C:
		}
		// Re-reading also re-checks access, so revoking a share ends the stream.
		if job, err = s.svc.GetJob(ctx, user.ID, id); err != nil {
			return
		}
	}
}
