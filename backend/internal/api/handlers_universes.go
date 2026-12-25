package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"chronos/backend/internal/domain"
	"chronos/backend/internal/engine"
	"chronos/backend/internal/imex"
	"chronos/backend/internal/store"

	"github.com/gin-gonic/gin"
)

type createUniverseRequest struct {
	Name             string                       `json:"name"`
	Description      string                       `json:"description"`
	Seed             int64                        `json:"seed"`
	RootTimelineName string                       `json:"root_timeline_name"`
	InitialConfig    *domain.InitialUniverseConfig `json:"initial_config"`
}

type patchUniverseRequest struct {
	Name           *string                       `json:"name"`
	Description    *string                       `json:"description"`
	Seed           *int64                        `json:"seed"`
	IsArchived     *bool                         `json:"is_archived"`
	IsSharedPublic *bool                         `json:"is_shared_public"`
	InitialConfig  *domain.InitialUniverseConfig `json:"initial_config"`
}

type duplicateUniverseRequest struct {
	Name string `json:"name"`
}

type addShareRequest struct {
	Identifier string `json:"identifier"` // Target username or email
}

func defaultInitialConfig() domain.InitialUniverseConfig {
	return domain.InitialUniverseConfig{
		Factions: []domain.FactionState{
			{
				ID:          "faction-alpha",
				Name:        "Alpha Concord",
				Description: "Agrarian and diplomatic founding civilization",
				Population:  100,
				Food:        100,
				Energy:      100,
				Materials:   100,
				Technology:  10,
				Stability:   500,
			},
		},
		Relationships: []domain.RelationshipState{},
		Rules:         engine.DefaultRuleSet(),
	}
}

func validateInitialConfig(cfg *domain.InitialUniverseConfig) error {
	if cfg.Relationships == nil {
		cfg.Relationships = []domain.RelationshipState{}
	}
	if cfg.Rules.ConditionalRules == nil {
		cfg.Rules.ConditionalRules = []domain.ConditionalRule{}
	}
	// If BaseRules was completely omitted (all zeros), leave explicit zeros valid unless invalid;
	// callers provide full BaseRules.
	if err := engine.ValidateFactionsAndRelationships(cfg.Factions, cfg.Relationships); err != nil {
		return err
	}
	return engine.ValidateRuleSet(cfg.Rules)
}

func (s *Server) handleListUniverses(c *gin.Context) {
	user := currentUser(c)
	includeArchived := c.Query("include_archived") == "true" || c.Query("include_archived") == "1"

	universes, err := s.store.ListUniversesForUser(c.Request.Context(), user.ID, includeArchived)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universes": universes})
}

func (s *Server) handleCreateUniverse(c *gin.Context) {
	user := currentUser(c)
	var req createUniverseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			respondStoreError(c, err)
			return
		}
		respondError(c, http.StatusBadRequest, "validation_error", "invalid JSON request body")
		return
	}

	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 120 {
		respondError(c, http.StatusBadRequest, "validation_error", "universe name must be 1..120 characters")
		return
	}
	if len(req.Description) > 4000 {
		respondError(c, http.StatusBadRequest, "validation_error", "description must be at most 4000 characters")
		return
	}

	cfg := defaultInitialConfig()
	if req.InitialConfig != nil {
		cfg = *req.InitialConfig
	}
	if err := validateInitialConfig(&cfg); err != nil {
		respondError(c, http.StatusBadRequest, "validation_error", err.Error())
		return
	}

	u, rootTL, err := s.store.CreateUniverse(c.Request.Context(), domain.Universe{
		OwnerID:       user.ID,
		Name:          name,
		Description:   strings.TrimSpace(req.Description),
		Seed:          req.Seed,
		SchemaVersion: domain.SchemaVersion,
		InitialConfig: cfg,
	}, req.RootTimelineName)
	if err != nil {
		respondStoreError(c, err)
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"universe":      u,
		"root_timeline": rootTL,
	})
}

func (s *Server) handleGetUniverse(c *gin.Context) {
	user := currentUser(c)
	universeID := c.Param("id")

	u, err := s.store.GetUniverseForUser(c.Request.Context(), universeID, user.ID)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universe": u})
}

func (s *Server) handlePatchUniverse(c *gin.Context) {
	user := currentUser(c)
	universeID := c.Param("id")

	var req patchUniverseRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			respondStoreError(c, err)
			return
		}
		respondError(c, http.StatusBadRequest, "validation_error", "invalid JSON request body")
		return
	}

	var upd store.UniverseUpdate
	if req.Name != nil {
		trimmed := strings.TrimSpace(*req.Name)
		if trimmed == "" || len(trimmed) > 120 {
			respondError(c, http.StatusBadRequest, "validation_error", "universe name must be 1..120 characters")
			return
		}
		upd.Name = &trimmed
	}
	if req.Description != nil {
		if len(*req.Description) > 4000 {
			respondError(c, http.StatusBadRequest, "validation_error", "description must be at most 4000 characters")
			return
		}
		upd.Description = req.Description
	}
	upd.Seed = req.Seed
	upd.IsArchived = req.IsArchived
	upd.IsSharedPublic = req.IsSharedPublic

	if req.InitialConfig != nil {
		cfgCopy := *req.InitialConfig
		if err := validateInitialConfig(&cfgCopy); err != nil {
			respondError(c, http.StatusBadRequest, "validation_error", err.Error())
			return
		}
		upd.InitialConfig = &cfgCopy
	}

	u, err := s.store.UpdateUniverse(c.Request.Context(), universeID, user.ID, upd)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universe": u})
}

func (s *Server) handleDuplicateUniverse(c *gin.Context) {
	user := currentUser(c)
	universeID := c.Param("id")

	var req duplicateUniverseRequest
	_ = c.ShouldBindJSON(&req)

	newName := strings.TrimSpace(req.Name)
	if len(newName) > 120 {
		respondError(c, http.StatusBadRequest, "validation_error", "universe name must be at most 120 characters")
		return
	}

	u, rootTL, err := s.store.DuplicateUniverse(c.Request.Context(), universeID, user.ID, newName)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"universe":      u,
		"root_timeline": rootTL,
	})
}

func (s *Server) handleDeleteUniverse(c *gin.Context) {
	user := currentUser(c)
	universeID := c.Param("id")

	if err := s.store.DeleteUniverse(c.Request.Context(), universeID, user.ID); err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (s *Server) handleListUniverseShares(c *gin.Context) {
	user := currentUser(c)
	universeID := c.Param("id")

	shares, err := s.store.ListUniverseShares(c.Request.Context(), universeID, user.ID)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"shares": shares})
}

func (s *Server) handleAddUniverseShare(c *gin.Context) {
	user := currentUser(c)
	universeID := c.Param("id")

	var req addShareRequest
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Identifier) == "" {
		respondError(c, http.StatusBadRequest, "validation_error", "identifier (email or username) is required")
		return
	}

	sh, err := s.store.AddUniverseShare(c.Request.Context(), universeID, user.ID, req.Identifier)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"share": sh})
}

func (s *Server) handleRemoveUniverseShare(c *gin.Context) {
	user := currentUser(c)
	universeID := c.Param("id")
	shareID := c.Param("shareId")

	if err := s.store.RemoveUniverseShare(c.Request.Context(), universeID, user.ID, shareID); err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "removed"})
}

func (s *Server) handleExportUniverse(c *gin.Context) {
	user := currentUser(c)
	universeID := c.Param("id")

	doc, err := s.store.BuildExportDocument(c.Request.Context(), universeID, user.ID)
	if err != nil {
		respondStoreError(c, err)
		return
	}

	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"chronos-universe-%s.json\"", universeID))
	c.JSON(http.StatusOK, doc)
}

func (s *Server) handleImportUniverse(c *gin.Context) {
	user := currentUser(c)
	var doc domain.UniverseExportDocument
	if err := c.ShouldBindJSON(&doc); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			respondStoreError(c, err)
			return
		}
		respondError(c, http.StatusBadRequest, "validation_error", "malformed JSON export document")
		return
	}

	if err := imex.ValidateExportDocument(doc); err != nil {
		respondError(c, http.StatusBadRequest, "import_validation_error", err.Error())
		return
	}

	u, err := s.store.ImportUniverseDocument(c.Request.Context(), user.ID, doc)
	if err != nil {
		respondStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"universe": u})
}
