package api

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"chronos/backend/internal/store"

	"github.com/gin-gonic/gin"
)

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func fail(c *gin.Context, status int, code, msg string) {
	c.AbortWithStatusJSON(status, gin.H{"error": errorBody{Code: code, Message: msg}})
}

func mapStoreError(c *gin.Context, err error) {
	switch {
	case err == nil:
		return
	case errors.Is(err, store.ErrNotFound):
		fail(c, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, store.ErrForbidden):
		fail(c, http.StatusForbidden, "forbidden", "access denied")
	case errors.Is(err, store.ErrJobActive):
		fail(c, http.StatusConflict, "job_active", err.Error())
	case errors.Is(err, store.ErrConflict):
		fail(c, http.StatusConflict, "conflict", err.Error())
	case errors.Is(err, store.ErrInvalid):
		fail(c, http.StatusBadRequest, "invalid_input", err.Error())
	default:
		slog.Error("internal request error", "error", err, "path", c.FullPath())
		fail(c, http.StatusInternalServerError, "internal_error", "internal server error")
	}
}

func decodeJSON(c *gin.Context, dst any, maxBytes int64) error {
	dec := json.NewDecoder(io.LimitReader(c.Request.Body, maxBytes+1))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return errors.New("unexpected trailing data")
	}
	return nil
}

func parseUUIDParam(c *gin.Context, name string) (string, bool) {
	v := c.Param(name)
	if len(v) != 36 || strings.Count(v, "-") != 4 {
		fail(c, http.StatusBadRequest, "invalid_id", "invalid "+name)
		return "", false
	}
	return v, true
}
