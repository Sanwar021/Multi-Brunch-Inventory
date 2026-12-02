package api

import "embed"

// Spec embeds openapi.yaml so the API docs endpoint is always available.
//
//go:embed openapi.yaml
var Spec embed.FS
