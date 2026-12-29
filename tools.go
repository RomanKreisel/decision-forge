//go:build tools

// Package tools pins build-time tool dependencies so contributors and CI
// install the same versions via the module graph. It is never compiled into
// the application.
package tools

import (
	_ "github.com/air-verse/air"
	_ "github.com/google/go-licenses"
	_ "github.com/mgechev/revive"
)
