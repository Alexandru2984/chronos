package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"chronos/internal/engine"
	"chronos/internal/store"
)

type universeDTO struct {
	store.Universe
	Rules engine.Rules `json:"rules"`
}

func toUniverseDTO(u store.Universe) universeDTO {
	var cfg store.InitialConfig
	if len(u.Config) > 0 {
		_ = json.Unmarshal(u.Config, &cfg)
	}
	if cfg.Rules.FoodProductionPerPop == 0 && cfg.Rules.FoodConsumptionPerPop == 0 && len(u.Config) == 0 {
		cfg.Rules = engine.DefaultRules()
	}
	return universeDTO{Universe: u, Rules: cfg.Rules}
}

type universeDetailDTO struct {
	Universe      universeDTO          `json:"universe"`
	Factions      []store.Faction      `json:"factions"`
	Relationships []store.Relationship `json:"relationships"`
	Timelines     []store.Timeline     `json:"timelines"`
}

func (s *Server) handleListUniverses(c *gin.Context) {
	includeArchived := c.Query("include_archived") == "true" || c.Query("include_archived") == "1"
	list, err := s.store.ListUniverses(c.Request.Context(), currentUser(c).ID, includeArchived)
	if err != nil {
		s.internalError(c, err)
		return
	}
	out := make([]universeDTO, 0, len(list))
	for _, u := range list {
		out = append(out, toUniverseDTO(u))
	}
	c.JSON(http.StatusOK, out)
}

type createUniverseRequest struct {
	Name          string                    `json:"name"`
	Description   string                    `json:"description"`
	Seed          *int64                    `json:"seed"`
	SchemaVersion *int                      `json:"schema_version"`
	Rules         *engine.Rules             `json:"rules"`
	Factions      []store.FactionInput      `json:"factions"`
	Relationships []store.RelationshipInput `json:"relationships"`
	Events        []engine.Event            `json:"events"`
}

func validateEventsForUniverse(events []engine.Event, factions []store.FactionInput) error {
	if len(events) > 200 {
		return fmt.Errorf("at most 200 events are allowed per timeline")
	}
	ids := map[string]bool{}
	for _, f := range factions {
		ids[f.StableID] = true
	}
	for _, ev := range events {
		if ev.TargetFactionID != "" && ev.TargetFactionID != "*" && !ids[ev.TargetFactionID] {
			return fmt.Errorf("event %q targets unknown faction %q", ev.ID, ev.TargetFactionID)
		}
	}
	return nil
}

func validateUniverseInput(name, description string, seed int64, schemaVersion int, rules engine.Rules, factions []store.FactionInput, rels []store.RelationshipInput, events []engine.Event) error {
	if strings.TrimSpace(name) == "" || len(name) > 120 {
		return fmt.Errorf("name must be between 1 and 120 characters")
	}
	if len(description) > 10000 {
		return fmt.Errorf("description must be at most 10000 characters")
	}
	if schemaVersion != engine.SchemaVersion {
		return fmt.Errorf("unsupported schema_version %d", schemaVersion)
	}
	if len(factions) == 0 {
		return fmt.Errorf("at least one faction is required")
	}
	if len(factions) > 100 {
		return fmt.Errorf("at most 100 factions are allowed")
	}
	if len(rels) > 500 {
		return fmt.Errorf("at most 500 relationships are allowed")
	}
	if err := engine.ValidateRules(rules); err != nil {
		return err
	}
	state := store.StateFromInputs(factions, rels, seed)
	if err := engine.ValidateState(&state); err != nil {
		return err
	}
	normalizedEvents := make([]engine.Event, len(events))
	for i, ev := range events {
		ev.CreatedAtTick = 0
		normalizedEvents[i] = ev
	}
	if err := validateEventsForUniverse(normalizedEvents, factions); err != nil {
		return err
	}
	if err := engine.ValidateConfig(engine.Config{Rules: rules, Events: normalizedEvents}); err != nil {
		return err
	}
	return nil
}

func (s *Server) handleCreateUniverse(c *gin.Context) {
	var req createUniverseRequest
	if err := decodeJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	seed := int64(0)
	if req.Seed != nil {
		seed = *req.Seed
	}
	schemaVersion := engine.SchemaVersion
	if req.SchemaVersion != nil {
		schemaVersion = *req.SchemaVersion
	}
	rules := engine.DefaultRules()
	if req.Rules != nil {
		rules = *req.Rules
	}
	for i := range req.Events {
		req.Events[i].CreatedAtTick = 0
	}
	if err := validateUniverseInput(req.Name, req.Description, seed, schemaVersion, rules, req.Factions, req.Relationships, req.Events); err != nil {
		writeValidationError(c, err)
		return
	}
	u, err := s.store.CreateUniverse(c.Request.Context(), currentUser(c).ID, store.CreateUniverseInput{
		Name: req.Name, Description: req.Description, Seed: seed, SchemaVersion: schemaVersion,
		Rules: rules, Factions: req.Factions, Relationships: req.Relationships, Events: req.Events,
	})
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, toUniverseDTO(u))
}

func (s *Server) handleGetUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	u, ok := s.ownedUniverse(c, id)
	if !ok {
		return
	}
	_ = u
	detail, err := s.store.GetUniverseDetail(c.Request.Context(), id)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, universeDetailDTO{
		Universe: toUniverseDTO(detail.Universe), Factions: detail.Factions,
		Relationships: detail.Relationships, Timelines: detail.Timelines,
	})
}

type patchUniverseRequest struct {
	Name        *string       `json:"name"`
	Description *string       `json:"description"`
	Seed        *int64        `json:"seed"`
	Archived    *bool         `json:"archived"`
	Rules       *engine.Rules `json:"rules"`
}

func (s *Server) handlePatchUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.ownedUniverse(c, id); !ok {
		return
	}
	var req patchUniverseRequest
	if err := decodeJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if req.Name != nil && (strings.TrimSpace(*req.Name) == "" || len(*req.Name) > 120) {
		writeError(c, http.StatusBadRequest, "validation_error", "name must be between 1 and 120 characters")
		return
	}
	if req.Description != nil && len(*req.Description) > 10000 {
		writeError(c, http.StatusBadRequest, "validation_error", "description must be at most 10000 characters")
		return
	}
	if req.Rules != nil {
		if err := engine.ValidateRules(*req.Rules); err != nil {
			writeValidationError(c, err)
			return
		}
	}
	if req.Name == nil && req.Description == nil && req.Seed == nil && req.Archived == nil && req.Rules == nil {
		writeError(c, http.StatusBadRequest, "validation_error", "no fields to update")
		return
	}
	u, err := s.store.PatchUniverse(c.Request.Context(), id, req.Name, req.Description, req.Seed, req.Archived, req.Rules)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, toUniverseDTO(u))
}

func (s *Server) handleDeleteUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.ownedUniverse(c, id); !ok {
		return
	}
	if err := s.store.DeleteUniverse(c.Request.Context(), id); err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

type duplicateUniverseRequest struct {
	Name string `json:"name"`
}

func (s *Server) handleDuplicateUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	src, ok := s.ownedUniverse(c, id)
	if !ok {
		return
	}
	var req duplicateUniverseRequest
	if err := decodeOptionalJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "Copy of " + src.Name
		if len(name) > 120 {
			name = name[:120]
		}
	}
	if len(name) > 120 {
		writeError(c, http.StatusBadRequest, "validation_error", "name must be at most 120 characters")
		return
	}
	u, err := s.store.DuplicateUniverse(c.Request.Context(), id, currentUser(c).ID, name)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, toUniverseDTO(u))
}

func (s *Server) handleExportUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.ownedUniverse(c, id); !ok {
		return
	}
	doc, err := s.store.ExportUniverse(c.Request.Context(), id)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="chronos-universe-%s.json"`, id.String()))
	c.JSON(http.StatusOK, doc)
}

func (s *Server) handleImportUniverse(c *gin.Context) {
	var doc store.ExportDocument
	if err := decodeJSON(c, &doc); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	u, err := s.store.ImportUniverse(c.Request.Context(), currentUser(c).ID, &doc)
	if err != nil {
		if errors.Is(err, store.ErrInvalid) {
			writeError(c, http.StatusBadRequest, "validation_error", err.Error())
			return
		}
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, toUniverseDTO(u))
}

// ---- factions ----

func (s *Server) handleListFactions(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.ownedUniverse(c, id); !ok {
		return
	}
	list, err := s.store.ListFactions(c.Request.Context(), id)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

func validateFactionInput(f store.FactionInput) error {
	state := store.StateFromInputs([]store.FactionInput{f}, nil, 0)
	return engine.ValidateState(&state)
}

func (s *Server) handleCreateFaction(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.ownedUniverse(c, id); !ok {
		return
	}
	var in store.FactionInput
	if err := decodeJSON(c, &in); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if err := validateFactionInput(in); err != nil {
		writeValidationError(c, err)
		return
	}
	f, err := s.store.CreateFaction(c.Request.Context(), id, in)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, f)
}

func (s *Server) handleUpdateFaction(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	existing, err := s.store.GetFaction(c.Request.Context(), id)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	if _, ok := s.ownedUniverse(c, existing.UniverseID); !ok {
		return
	}
	var in store.FactionInput
	if err := decodeJSON(c, &in); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if err := validateFactionInput(in); err != nil {
		writeValidationError(c, err)
		return
	}
	f, err := s.store.UpdateFaction(c.Request.Context(), id, in)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, f)
}

func (s *Server) handleDeleteFaction(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	existing, err := s.store.GetFaction(c.Request.Context(), id)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	if _, ok := s.ownedUniverse(c, existing.UniverseID); !ok {
		return
	}
	if err := s.store.DeleteFaction(c.Request.Context(), id); err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ---- relationships ----

func (s *Server) handleListRelationships(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.ownedUniverse(c, id); !ok {
		return
	}
	list, err := s.store.ListRelationships(c.Request.Context(), id)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, list)
}

func (s *Server) handleCreateRelationship(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.ownedUniverse(c, id); !ok {
		return
	}
	var in store.RelationshipInput
	if err := decodeJSON(c, &in); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if in.Source == in.Target {
		writeError(c, http.StatusBadRequest, "validation_error", "source and target factions must differ")
		return
	}
	r, err := s.store.CreateRelationship(c.Request.Context(), id, in)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, r)
}

type updateRelationshipRequest struct {
	Score *int64 `json:"score"`
}

func (s *Server) handleUpdateRelationship(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	existing, err := s.store.GetRelationship(c.Request.Context(), id)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	if _, ok := s.ownedUniverse(c, existing.UniverseID); !ok {
		return
	}
	var req updateRelationshipRequest
	if err := decodeJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if req.Score == nil {
		writeError(c, http.StatusBadRequest, "validation_error", "score is required")
		return
	}
	r, err := s.store.UpdateRelationship(c.Request.Context(), id, *req.Score)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, r)
}

func (s *Server) handleDeleteRelationship(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	existing, err := s.store.GetRelationship(c.Request.Context(), id)
	if err != nil {
		s.handleStoreError(c, err)
		return
	}
	if _, ok := s.ownedUniverse(c, existing.UniverseID); !ok {
		return
	}
	if err := s.store.DeleteRelationship(c.Request.Context(), id); err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

// ---- sharing ----

func (s *Server) handleListShares(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.ownedUniverse(c, id); !ok {
		return
	}
	shares, err := s.store.ListShares(c.Request.Context(), id)
	if err != nil {
		s.internalError(c, err)
		return
	}
	c.JSON(http.StatusOK, shares)
}

type createShareRequest struct {
	Label string `json:"label"`
}

func (s *Server) handleCreateShare(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.ownedUniverse(c, id); !ok {
		return
	}
	var req createShareRequest
	if err := decodeOptionalJSON(c, &req); err != nil {
		writeError(c, http.StatusBadRequest, "invalid_request", err.Error())
		return
	}
	if len(req.Label) > 120 {
		writeError(c, http.StatusBadRequest, "validation_error", "label must be at most 120 characters")
		return
	}
	sh, token, err := s.store.CreateShare(c.Request.Context(), id, req.Label)
	if err != nil {
		s.internalError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"share": sh, "token": token, "path": "/shared/" + token})
}

func (s *Server) handleRevokeShare(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	shareID, ok := parseUUIDParam(c, "shareId")
	if !ok {
		return
	}
	if _, ok := s.ownedUniverse(c, id); !ok {
		return
	}
	if err := s.store.RevokeShare(c.Request.Context(), id, shareID); err != nil {
		s.handleStoreError(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

var _ = uuid.Nil
