// Package openapi embeds the API description served by the backend.
package openapi

import _ "embed"

// Spec is the OpenAPI document.
//
//go:embed openapi.yaml
var Spec []byte
