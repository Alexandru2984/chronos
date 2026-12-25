package api

import (
	"errors"
	"net/http"

	"chronos/backend/internal/store"

	"github.com/gin-gonic/gin"
)

func (s *Server) universeAccess(c *gin.Context, universeID, minAccess string) (string, bool) {
	access, err := s.cfg.Store.GetAccess(c.Request.Context(), currentUser(c).ID, universeID)
	if err != nil {
		mapStoreError(c, err)
		return "", false
	}
	if minAccess == "owner" && access != "owner" {
		fail(c, http.StatusForbidden, "forbidden", "owner permission required")
		return "", false
	}
	return access, true
}

func (s *Server) listUniverses(c *gin.Context) {
	includeArchived := c.Query("archived") == "true"
	items, err := s.cfg.Store.ListUniverses(c.Request.Context(), currentUser(c).ID, includeArchived)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universes": items})
}

func (s *Server) createUniverse(c *gin.Context) {
	var def store.UniverseDefinition
	if err := decodeJSON(c, &def, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	u, err := s.cfg.Store.CreateUniverse(c.Request.Context(), currentUser(c).ID, def)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"universe": u})
}

func (s *Server) getUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	u, err := s.cfg.Store.GetUniverse(c.Request.Context(), id, currentUser(c).ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universe": u})
}

type patchUniverseRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
	Seed        *int64  `json:"seed"`
}

func (s *Server) patchUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.universeAccess(c, id, "owner"); !ok {
		return
	}
	var req patchUniverseRequest
	if err := decodeJSON(c, &req, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	if req.Name != nil && (len(*req.Name) == 0 || len(*req.Name) > 160) {
		fail(c, http.StatusBadRequest, "invalid_input", "name must be 1..160 characters")
		return
	}
	if req.Description != nil && len(*req.Description) > 4000 {
		fail(c, http.StatusBadRequest, "invalid_input", "description too long")
		return
	}
	if _, err := s.cfg.Store.UpdateUniverseMetadata(c.Request.Context(), id, deref(req.Name), deref(req.Description), req.Seed); err != nil {
		mapStoreError(c, err)
		return
	}
	u, err := s.cfg.Store.GetUniverse(c.Request.Context(), id, currentUser(c).ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universe": u})
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (s *Server) replaceUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.universeAccess(c, id, "owner"); !ok {
		return
	}
	var def store.UniverseDefinition
	if err := decodeJSON(c, &def, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	u, err := s.cfg.Store.ReplaceBlueprint(c.Request.Context(), id, def)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universe": u})
}

func (s *Server) deleteUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.universeAccess(c, id, "owner"); !ok {
		return
	}
	u, err := s.cfg.Store.GetUniverse(c.Request.Context(), id, currentUser(c).ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	if c.Query("confirm") != u.Name {
		fail(c, http.StatusBadRequest, "confirmation_required", "confirm query must match the universe name")
		return
	}
	if err := s.cfg.Store.DeleteUniverse(c.Request.Context(), id); err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

type duplicateRequest struct {
	Name string `json:"name"`
}

func (s *Server) duplicateUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.universeAccess(c, id, "owner"); !ok {
		return
	}
	var req duplicateRequest
	if err := decodeJSON(c, &req, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	src, err := s.cfg.Store.GetUniverse(c.Request.Context(), id, currentUser(c).ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	if req.Name == "" {
		req.Name = "Copy of " + src.Name
		if len(req.Name) > 160 {
			req.Name = req.Name[:160]
		}
	}
	u, err := s.cfg.Store.DuplicateUniverse(c.Request.Context(), id, currentUser(c).ID, req.Name)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"universe": u})
}

type archiveRequest struct {
	Archived bool `json:"archived"`
}

func (s *Server) setArchive(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.universeAccess(c, id, "owner"); !ok {
		return
	}
	var req archiveRequest
	if err := decodeJSON(c, &req, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	if err := s.cfg.Store.SetArchived(c.Request.Context(), id, req.Archived); err != nil {
		mapStoreError(c, err)
		return
	}
	u, err := s.cfg.Store.GetUniverse(c.Request.Context(), id, currentUser(c).ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"universe": u})
}

func (s *Server) exportUniverse(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	doc, err := s.cfg.Store.ExportUniverse(c.Request.Context(), id, currentUser(c).ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.Header("Content-Disposition", `attachment; filename="chronos-universe-`+id+`.json"`)
	c.JSON(http.StatusOK, doc)
}

func (s *Server) importUniverse(c *gin.Context) {
	var doc store.ExportDocument
	if err := decodeJSON(c, &doc, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	u, err := s.cfg.Store.ImportUniverse(c.Request.Context(), currentUser(c).ID, doc)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"universe": u})
}

type shareRequest struct {
	Email string `json:"email"`
}

func (s *Server) listShares(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.universeAccess(c, id, "owner"); !ok {
		return
	}
	shares, err := s.cfg.Store.ListShares(c.Request.Context(), id)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"shares": shares})
}

func (s *Server) addShare(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.universeAccess(c, id, "owner"); !ok {
		return
	}
	var req shareRequest
	if err := decodeJSON(c, &req, s.cfg.MaxBodyBytes); err != nil {
		fail(c, http.StatusBadRequest, "invalid_json", "invalid request body: "+err.Error())
		return
	}
	target, err := s.cfg.Store.GetUserByEmailOrID(c.Request.Context(), req.Email)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			fail(c, http.StatusBadRequest, "invalid_input", "user not found")
			return
		}
		mapStoreError(c, err)
		return
	}
	sh, err := s.cfg.Store.AddShare(c.Request.Context(), id, target.ID)
	if err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{"share": sh})
}

func (s *Server) removeShare(c *gin.Context) {
	id, ok := parseUUIDParam(c, "id")
	if !ok {
		return
	}
	if _, ok := s.universeAccess(c, id, "owner"); !ok {
		return
	}
	userID, ok := parseUUIDParam(c, "userId")
	if !ok {
		return
	}
	if err := s.cfg.Store.RemoveShare(c.Request.Context(), id, userID); err != nil {
		mapStoreError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}
