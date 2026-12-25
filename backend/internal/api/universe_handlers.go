package api

import (
	"net/http"

	"github.com/chronos-sim/chronos/internal/sim"
	"github.com/chronos-sim/chronos/internal/store"
	"github.com/gin-gonic/gin"
)

type UniverseHandler struct {
	store *store.Store
}

type createUniverseRequest struct {
	Name              string                 `json:"name" binding:"required"`
	Description       string                 `json:"description"`
	Seed              int64                  `json:"seed"`
	InitialConfig     *sim.Config            `json:"initial_config"`
	Factions          []sim.Faction          `json:"factions"`
	Relationships     []sim.Relationship     `json:"relationships"`
	Rules             []sim.Rule             `json:"rules"`
	ScheduledEvents   []sim.ScheduledEvent   `json:"scheduled_events"`
	ConditionalEvents []sim.ConditionalEvent `json:"conditional_events"`
}

type updateUniverseRequest struct {
	Name          *string     `json:"name"`
	Description   *string     `json:"description"`
	Seed          *int64      `json:"seed"`
	Archived      *bool       `json:"archived"`
	InitialConfig *sim.Config `json:"initial_config"`
}

type duplicateUniverseRequest struct {
	Name string `json:"name"`
}

type shareUniverseRequest struct {
	User string `json:"user" binding:"required"` // username or email
}

func (h *UniverseHandler) List(c *gin.Context) {
	includeArchived := c.Query("include_archived") == "true"
	user := currentUser(c)
	items, err := h.store.ListUniverses(c.Request.Context(), user.ID, includeArchived)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universes": items})
}

func (h *UniverseHandler) Create(c *gin.Context) {
	var req createUniverseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "invalid universe payload")
		return
	}
	user := currentUser(c)
	seed := req.Seed
	if seed == 0 {
		seed = 1
	}
	u, rootTl, err := h.store.CreateUniverse(c.Request.Context(), user.ID, store.CreateUniverseParams{
		Name:              req.Name,
		Description:       req.Description,
		Seed:              seed,
		InitialConfig:     req.InitialConfig,
		Factions:          req.Factions,
		Relationships:     req.Relationships,
		Rules:             req.Rules,
		ScheduledEvents:   req.ScheduledEvents,
		ConditionalEvents: req.ConditionalEvents,
	})
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"universe":      u,
		"root_timeline": rootTl,
	})
}

func (h *UniverseHandler) Get(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	user := currentUser(c)
	_, u, err := h.store.CheckUniverseAccess(c.Request.Context(), id, user.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	timelines, err := h.store.ListTimelines(c.Request.Context(), id, user.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"universe":  u,
		"timelines": timelines,
	})
}

func (h *UniverseHandler) Update(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req updateUniverseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "invalid update payload")
		return
	}
	user := currentUser(c)
	u, err := h.store.UpdateUniverse(c.Request.Context(), id, user.ID, store.UpdateUniverseParams{
		Name:          req.Name,
		Description:   req.Description,
		Seed:          req.Seed,
		Archived:      req.Archived,
		InitialConfig: req.InitialConfig,
	})
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universe": u})
}

func (h *UniverseHandler) Delete(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	user := currentUser(c)
	if err := h.store.DeleteUniverse(c.Request.Context(), id, user.ID); err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *UniverseHandler) Duplicate(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req duplicateUniverseRequest
	_ = c.ShouldBindJSON(&req)
	user := currentUser(c)
	u, err := h.store.DuplicateUniverse(c.Request.Context(), id, user.ID, req.Name)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"universe": u})
}

func (h *UniverseHandler) ListShares(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	user := currentUser(c)
	shares, err := h.store.ListUniverseShares(c.Request.Context(), id, user.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"shares": shares})
}

func (h *UniverseHandler) Share(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	var req shareUniverseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "user is required")
		return
	}
	user := currentUser(c)
	sh, err := h.store.ShareUniverse(c.Request.Context(), id, user.ID, req.User)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"share": sh})
}

func (h *UniverseHandler) RevokeShare(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	targetID, ok := parseUUIDParam(c, "userId")
	if !ok {
		return
	}
	user := currentUser(c)
	if err := h.store.RevokeUniverseShare(c.Request.Context(), id, user.ID, targetID); err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "revoked"})
}

func (h *UniverseHandler) Export(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	user := currentUser(c)
	doc, err := h.store.ExportUniverse(c.Request.Context(), id, user.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, doc)
}

func (h *UniverseHandler) Import(c *gin.Context) {
	var doc store.UniverseExportDoc
	if err := c.ShouldBindJSON(&doc); err != nil {
		respondError(c, http.StatusBadRequest, "invalid_request", "malformed import JSON document")
		return
	}
	user := currentUser(c)
	u, err := h.store.ImportUniverse(c.Request.Context(), user.ID, doc)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"universe": u})
}
