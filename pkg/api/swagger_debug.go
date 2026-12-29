//go:build dfdebug

package api

import _ "embed"

//go:embed swagger.html
var docsHTML []byte

//go:embed swagger-ui/swagger-ui-bundle.js
var swaggerJS []byte

//go:embed swagger-ui/swagger-ui.css
var swaggerCSS []byte

//go:embed swagger-init.js
var swaggerInitJS []byte
