package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"chronos/internal/store"

	"github.com/gin-gonic/gin"
)

// Error codes used by the JSON error envelope.
const (
	CodeInvalidRequest   = "invalid_request"
	CodeUnauthorized     = "unauthorized"
	CodeForbidden        = "forbidden"
	CodeNotFound         = "not_found"
	CodeConflict         = "conflict"
	CodeValidation       = "validation_error"
	CodeRateLimited      = "rate_limited"
	CodeInternal         = "internal_error"
	CodeJobLimitExceeded = "job_limit_exceeded"
)

type errorBody struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorEnvelope struct {
	Error errorBody `json:"error"`
}

// APIError is a structured, client-safe error.
type APIError struct {
	Status  int
	Code    string
	Message string
	Cause   error
}

func (e *APIError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Cause)
	}
	return e.Message
}

func newAPIError(status int, code, msg string) *APIError {
	return &APIError{Status: status, Code: code, Message: msg}
}

func errBadRequest(msg string) *APIError  { return newAPIError(http.StatusBadRequest, CodeInvalidRequest, msg) }
func errUnauthorized(msg string) *APIError { return newAPIError(http.StatusUnauthorized, CodeUnauthorized, msg) }
func errForbidden(msg string) *APIError   { return newAPIError(http.StatusForbidden, CodeForbidden, msg) }
func errNotFound(msg string) *APIError    { return newAPIError(http.StatusNotFound, CodeNotFound, msg) }
func errConflict(msg string) *APIError    { return newAPIError(http.StatusConflict, CodeConflict, msg) }
func errValidation(msg string) *APIError  { return newAPIError(http.StatusUnprocessableEntity, CodeValidation, msg) }

func respondError(c *gin.Context, err error) {
	var apiErr *APIError
	if errors.As(err, &apiErr) {
		c.JSON(apiErr.Status, errorEnvelope{Error: errorBody{Code: apiErr.Code, Message: apiErr.Message}})
		return
	}
	switch {
	case errors.Is(err, store.ErrNotFound):
		c.JSON(http.StatusNotFound, errorEnvelope{Error: errorBody{Code: CodeNotFound, Message: "resource not found"}})
	case errors.Is(err, store.ErrConflict):
		c.JSON(http.StatusConflict, errorEnvelope{Error: errorBody{Code: CodeConflict, Message: err.Error()}})
	case errors.Is(err, store.ErrTimelineDelete):
		c.JSON(http.StatusConflict, errorEnvelope{Error: errorBody{Code: CodeConflict, Message: err.Error()}})
	default:
		c.JSON(http.StatusInternalServerError, errorEnvelope{Error: errorBody{Code: CodeInternal, Message: "internal server error"}})
	}
}

// validation converts a domain validation failure into a structured 422
// response.
func validation(err error) *APIError {
	if err == nil {
		return nil
	}
	return newAPIError(http.StatusUnprocessableEntity, CodeValidation, err.Error())
}

// decodeJSON decodes a request body with unknown-field rejection.
func decodeJSON(c *gin.Context, dst any) error {
	dec := json.NewDecoder(c.Request.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return errBadRequest("invalid JSON body: " + cleanJSONError(err))
	}
	if dec.More() {
		return errBadRequest("request body must contain a single JSON object")
	}
	return nil
}

func cleanJSONError(err error) string {
	msg := err.Error()
	msg = strings.ReplaceAll(msg, "json: ", "")
	if len(msg) > 300 {
		msg = msg[:300]
	}
	return msg
}
