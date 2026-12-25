package api

import (
	"bytes"
	"encoding/json"
	"net/http"

	"chronos/internal/store"

	"github.com/gin-gonic/gin"
)

func (s *Server) exportUniverse(c *gin.Context) {
	id := c.Param("id")
	if _, ok := s.requireRead(c, id); !ok {
		return
	}
	doc, err := s.store.ExportUniverse(c.Request.Context(), id)
	if err != nil {
		respondError(c, err)
		return
	}
	c.JSON(http.StatusOK, doc)
}

func (s *Server) importUniverse(c *gin.Context) {
	u, ok := requireUser(c)
	if !ok {
		return
	}
	var req struct {
		Document json.RawMessage `json:"document"`
	}
	if err := decodeJSON(c, &req); err != nil {
		respondError(c, err)
		return
	}
	if len(req.Document) == 0 {
		respondError(c, errBadRequest("document is required"))
		return
	}
	var doc store.ExportDocument
	dec := json.NewDecoder(bytes.NewReader(req.Document))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&doc); err != nil {
		respondError(c, validation(err))
		return
	}
	imported, err := s.store.ImportUniverse(c.Request.Context(), u.ID, &doc)
	if err != nil {
		respondError(c, validation(err))
		return
	}
	c.JSON(http.StatusCreated, gin.H{"universe": s.toUniverseResponse(c, imported, "owner")})
}
