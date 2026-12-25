package api

import (
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"chronos/internal/sim"
	"chronos/internal/store"

	"github.com/gin-gonic/gin"
)

type universeResponse struct {
	ID            string          `json:"id"`
	OwnerID       string          `json:"owner_id"`
	Name          string          `json:"name"`
	Description   string          `json:"description"`
	Seed          int64           `json:"seed"`
	SchemaVersion int             `json:"schema_version"`
	Config        json.RawMessage `json:"config"`
	Status        string          `json:"status"`
	Access        string          `json:"access,omitempty"`
	RootTimeline  string          `json:"root_timeline_id,omitempty"`
	CreatedAt     time.Time       `json:"created_at"`
	UpdatedAt     time.Time       `json:"updated_at"`
}

func (s *Server) toUniverseResponse(c *gin.Context, u *store.Universe, access string) universeResponse {
	resp := universeResponse{
		ID: u.ID, OwnerID: u.OwnerID, Name: u.Name, Description: u.Description,
		Seed: u.Seed, SchemaVersion: u.SchemaVersion, Config: u.Config,
		Status: u.Status, Access: access, CreatedAt: u.CreatedAt, UpdatedAt: u.UpdatedAt,
	}
	if root, err := s.store.RootTimelineID(c.Request.Context(), u.ID); err == nil {
		resp.RootTimeline = root
	}
	return resp
}

type createUniverseRequest struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Seed        *int64          `json:"seed"`
	Config      json.RawMessage `json:"config"`
}

type patchUniverseRequest struct {
	Name        *string         `json:"name"`
	Description *string         `json:"description"`
	Seed        *int64          `json:"seed"`
	Config      json.RawMessage `json:"config"`
	Status      *string         `json:"status"`
}

func randomSeed() int64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return time.Now().UnixNano()
	}
	v := int64(binary.BigEndian.Uint64(b[:]))
	if v < 0 {
		v = -v
	}
	return v
}

func (s *Server) registerUniverseRoutes(rg *gin.RouterGroup) {
	rg.GET("/universes", s.listUniverses)
	rg.POST("/universes", s.createUniverse)
	rg.POST("/universes/import", s.importUniverse)
	rg.GET("/universes/:id", s.getUniverse)
	rg.PATCH("/universes/:id", s.patchUniverse)
	rg.DELETE("/universes/:id", s.deleteUniverse)
	rg.POST("/universes/:id/archive", s.archiveUniverse)
	rg.POST("/universes/:id/restore", s.restoreUniverse)
	rg.POST("/universes/:id/duplicate", s.duplicateUniverse)
	rg.GET("/universes/:id/export", s.exportUniverse)
	rg.GET("/universes/:id/shares", s.listShares)
	rg.POST("/universes/:id/shares", s.addShare)
	rg.DELETE("/universes/:id/shares", s.removeShare)
}

func (s *Server) listUniverses(c *gin.Context) {
	u, ok := requireUser(c)
	if !ok {
		return
	}
	items, err := s.store.ListUniverses(c.Request.Context(), u.ID)
	if err != nil {
		respondError(c, err)
		return
	}
	out := make([]universeResponse, 0, len(items))
	for i := range items {
		out = append(out, s.toUniverseResponse(c, &items[i].Universe, items[i].Access))
	}
	c.JSON(http.StatusOK, gin.H{"universes": out})
}

func (s *Server) createUniverse(c *gin.Context) {
	u, ok := requireUser(c)
	if !ok {
		return
	}
	var req createUniverseRequest
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 200 {
		respondError(c, validation(errors.New("name must be 1..200 characters")))
		return
	}
	if len(req.Description) > 5000 {
		respondError(c, validation(errors.New("description must be at most 5000 characters")))
		return
	}
	seed := randomSeed()
	if req.Seed != nil {
		seed = *req.Seed
	}
	cfg, err := buildSimulationConfig(seed, req.Config)
	if err != nil {
		respondError(c, validation(err))
		return
	}
	created, root, err := s.store.CreateUniverse(c.Request.Context(), u.ID, name, req.Description, seed, cfg)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"universe": s.toUniverseResponse(c, created, "owner"), "root_timeline_id": root.ID})
}

func (s *Server) getUniverse(c *gin.Context) {
	id := c.Param("id")
	access, ok := s.requireRead(c, id)
	if !ok {
		return
	}
	u, err := s.store.GetUniverse(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universe": s.toUniverseResponse(c, u, access)})
}

func (s *Server) patchUniverse(c *gin.Context) {
	id := c.Param("id")
	if _, ok := s.requireOwner(c, id); !ok {
		return
	}
	var req patchUniverseRequest
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	patch := store.UniversePatch{Name: req.Name, Description: req.Description, Seed: req.Seed}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		if name == "" || len(name) > 200 {
			respondError(c, validation(errors.New("name must be 1..200 characters")))
			return
		}
		patch.Name = &name
	}
	if req.Description != nil && len(*req.Description) > 5000 {
		respondError(c, validation(errors.New("description must be at most 5000 characters")))
		return
	}
	if req.Status != nil {
		st := *req.Status
		if st != "active" && st != "archived" {
			respondError(c, validation(errors.New("status must be active or archived")))
			return
		}
		patch.Status = &st
	}
	if len(req.Config) > 0 && string(req.Config) != "null" {
		existing, err := s.store.GetUniverse(c.Request.Context(), id)
		if err != nil {
			respondError(c, err)
			return
		}
		seed := existing.Seed
		if patch.Seed != nil {
			seed = *patch.Seed
		}
		cfg, err := buildSimulationConfig(seed, req.Config)
		if err != nil {
			respondError(c, validation(err))
			return
		}
		patch.Config = cfg
	}
	updated, err := s.store.UpdateUniverse(c.Request.Context(), id, patch)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universe": s.toUniverseResponse(c, updated, "owner")})
}

func (s *Server) deleteUniverse(c *gin.Context) {
	id := c.Param("id")
	if _, ok := s.requireOwner(c, id); !ok {
		return
	}
	confirm := c.Query("confirm")
	u, err := s.store.GetUniverse(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	if confirm != u.Name {
		respondError(c, errConflict("confirmation failed: pass ?confirm=<universe name> to delete"))
		return
	}
	if err := s.store.DeleteUniverse(c.Request.Context(), id); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) archiveUniverse(c *gin.Context) {
	s.setUniverseStatus(c, "archived")
}

func (s *Server) restoreUniverse(c *gin.Context) {
	s.setUniverseStatus(c, "active")
}

func (s *Server) setUniverseStatus(c *gin.Context, status string) {
	id := c.Param("id")
	if _, ok := s.requireOwner(c, id); !ok {
		return
	}
	updated, err := s.store.UpdateUniverse(c.Request.Context(), id, store.UniversePatch{Status: &status})
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universe": s.toUniverseResponse(c, updated, "owner")})
}

func (s *Server) duplicateUniverse(c *gin.Context) {
	id := c.Param("id")
	u, ok := requireUser(c)
	if !ok {
		return
	}
	access, err := s.store.UniverseAccess(c.Request.Context(), id, u.ID)
	if err != nil || access == "" {
		respondError(c, errNotFound("universe not found"))
		return
	}
	src, err := s.store.GetUniverse(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	cfg, err := decodeConfigPublic(src.Config)
	if err != nil {
		respondError(c, err)
		return
	}
	dupe, root, err := s.store.CreateUniverse(c.Request.Context(), u.ID, "Copy of "+src.Name, src.Description, src.Seed, cfg)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"universe": s.toUniverseResponse(c, dupe, "owner"), "root_timeline_id": root.ID})
}

func decodeConfigPublic(raw json.RawMessage) (*sim.SimulationConfig, error) {
	var cfg sim.SimulationConfig
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return nil, err
	}
	if err := sim.ValidateConfig(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

type shareRequest struct {
	Email      string `json:"email"`
	Permission string `json:"permission"`
}

func (s *Server) listShares(c *gin.Context) {
	id := c.Param("id")
	if _, ok := s.requireOwner(c, id); !ok {
		return
	}
	shares, err := s.store.ListShares(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	out := make([]gin.H, 0, len(shares))
	for _, sh := range shares {
		out = append(out, gin.H{"user_id": sh.ID, "email": sh.Email, "username": sh.Username, "permission": "read"})
	}
	c.JSON(http.StatusOK, gin.H{"shares": out})
}

func (s *Server) addShare(c *gin.Context) {
	id := c.Param("id")
	if _, ok := s.requireOwner(c, id); !ok {
		return
	}
	var req shareRequest
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	req.Email = strings.ToLower(strings.TrimSpace(req.Email))
	perm := req.Permission
	if perm == "" {
		perm = "read"
	}
	if !emailRe.MatchString(req.Email) {
		respondError(c, validation(errors.New("valid grantee email is required")))
		return
	}
	if err := s.store.AddShare(c.Request.Context(), id, req.Email, perm); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			respondError(c, errNotFound("grantee user not found"))
			return
		}
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *Server) removeShare(c *gin.Context) {
	id := c.Param("id")
	if _, ok := s.requireOwner(c, id); !ok {
		return
	}
	email := strings.ToLower(strings.TrimSpace(c.Query("email")))
	if email == "" {
		respondError(c, errBadRequest("email query parameter is required"))
		return
	}
	if err := s.store.RemoveShare(c.Request.Context(), id, email); err != nil {
		respondError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}
