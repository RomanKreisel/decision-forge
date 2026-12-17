// Package version reads version.json (repo root) via go generate.
// Run `go generate ./pkg/version/` after changing version.json.
package version

//go:generate go run gen.go

var version string

// Version returns the application version populated at build time by go
// generate from version.json.
func Version() string { return version }
