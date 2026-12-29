//go:build !dfdebug

package api

// docsHTML is the minimal release-build API reference page. It has no script
// or style so it stays compatible with the production CSP.
var docsHTML = []byte(`<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8" />
    <meta name="referrer" content="no-referrer" />
    <meta name="viewport" content="width=device-width, initial-scale=1" />
    <title>DecisionForge API Reference</title>
  </head>
  <body>
    <h1>DecisionForge API Reference</h1>
    <p>The OpenAPI document is available at <a href="/api/openapi.json">/api/openapi.json</a>.</p>
  </body>
</html>
`)

// Embedded Swagger UI assets are omitted from release builds.
var (
	swaggerJS     []byte
	swaggerCSS    []byte
	swaggerInitJS []byte
)
