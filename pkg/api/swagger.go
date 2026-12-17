package api

//go:generate go run ../../tools/acquire-swagger-ui/main.go swagger-ui

// The Swagger UI assets are vendored in swagger-ui/ so a fresh clone can build
// and test without running npm. Refresh them from the pinned swagger-ui-dist
// dependency with `go generate ./pkg/api`.

import _ "embed"

//go:embed swagger.html
var swaggerHTML []byte

//go:embed swagger-ui/swagger-ui-bundle.js
var swaggerJS []byte

//go:embed swagger-ui/swagger-ui.css
var swaggerCSS []byte

//go:embed swagger-init.js
var swaggerInitJS []byte
