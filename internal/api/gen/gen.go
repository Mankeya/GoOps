// Package gen holds Go types and the server interface generated from
// api/openapi.yaml (ADR 0006). Files ending in .gen.go are generated: do not edit.
package gen

//go:generate go tool oapi-codegen -config ../../../api/oapi-codegen.yaml ../../../api/openapi.yaml
