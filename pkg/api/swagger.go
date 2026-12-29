package api

//go:generate go run ../../tools/acquire-swagger-ui/main.go swagger-ui

// The Swagger UI assets are vendored in swagger-ui/ so a fresh clone can build
// and test without running npm. Refresh them from the pinned swagger-ui-dist
// dependency with `go generate ./pkg/api`.
//
// The bundle is only embedded in debug builds (`-tags dfdebug`). Release builds
// serve a small HTML page linking to the OpenAPI document instead, which keeps
// ~2 MB of Swagger UI JavaScript and CSS out of the shipped binary.
