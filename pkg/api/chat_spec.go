package api

import (
	"reflect"

	"github.com/danielgtaylor/huma/v2"
)

// registerChatOpenAPI documents POST /api/ai/chat in the OpenAPI contract.
//
// The route itself stays a raw mux handler because it streams SSE over POST
// with a JSON fallback and custom heartbeats; Huma cannot route that shape.
// The operation is injected into the document (together with typed request
// and event schemas) so the published contract covers every API route, and
// contract tests can fail when a route is missing from the document.
func registerChatOpenAPI(api huma.API) {
	doc := api.OpenAPI()
	schemas := doc.Components.Schemas

	requestSchema := schemas.Schema(reflect.TypeOf(ChatBody{}), true, "ChatBody")
	eventSchema := schemas.Schema(reflect.TypeOf(ChatEventBody{}), true, "ChatEventBody")

	problemSchema := &huma.Schema{
		Type: "object",
		Properties: map[string]*huma.Schema{
			"type":   {Type: "string", Format: "uri"},
			"title":  {Type: "string"},
			"status": {Type: "integer"},
			"detail": {Type: "string"},
			"code":   {Type: "string"},
		},
	}

	op := &huma.Operation{
		OperationID: "chat",
		Method:      "POST",
		Path:        "/api/ai/chat",
		Summary:     "Run one assistant chat turn",
		Description: "Streams the run as SSE events (default) or returns the complete event array as JSON when stream=false.",
		RequestBody: &huma.RequestBody{
			Required: true,
			Content: map[string]*huma.MediaType{
				"application/json": {Schema: requestSchema},
			},
		},
		Responses: map[string]*huma.Response{
			"200": {
				Description: "SSE stream of chat events, or the JSON event array when stream=false",
				Content: map[string]*huma.MediaType{
					"text/event-stream": {
						Schema: &huma.Schema{Type: "string", Description: "SSE stream whose data payloads are ChatEventBody objects"},
					},
					"application/json": {
						Schema: &huma.Schema{
							Type:  "array",
							Items: eventSchema,
						},
					},
				},
			},
			"400": {
				Description: "Invalid request",
				Content: map[string]*huma.MediaType{
					"application/problem+json": {Schema: problemSchema},
				},
			},
			"409": {
				Description: "A chat run is already active",
				Content: map[string]*huma.MediaType{
					"application/problem+json": {Schema: problemSchema},
				},
			},
			"503": {
				Description: "AI chat is unavailable",
				Content: map[string]*huma.MediaType{
					"application/problem+json": {Schema: problemSchema},
				},
			},
		},
	}

	path := doc.Paths["/api/ai/chat"]
	if path == nil {
		path = &huma.PathItem{}
		doc.Paths["/api/ai/chat"] = path
	}
	path.Post = op
}
