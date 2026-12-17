package api

import "github.com/danielgtaylor/huma/v2"

// AttachmentBody describes one stored attachment.
type AttachmentBody struct {
	Filename    string `json:"filename" doc:"Stored filename inside the owner folder"`
	Path        string `json:"path" doc:"Relative path: attachments/<adr-uuid>/<filename>"`
	Size        int64  `json:"size" doc:"Stored size in bytes"`
	ContentType string `json:"contentType" doc:"Sniffed content type"`
	Hash        string `json:"hash" doc:"SHA-256 of the stored bytes"`
	Inline      bool   `json:"inline" doc:"True when the type renders inline in the SPA"`
	Ref         string `json:"ref" doc:"Canonical adr:// attachment reference"`
}

// ListAdrAttachmentsInput is the request for listing one ADR's attachments.
type ListAdrAttachmentsInput struct {
	AdrUUID string `path:"adrUuid" doc:"ADR UUID"`
}

// ListAdrAttachmentsOutput is the response for listing attachments.
type ListAdrAttachmentsOutput struct {
	Body []AttachmentBody
}

// UploadAttachmentForm is the multipart form of an upload.
type UploadAttachmentForm struct {
	File huma.FormFile `form:"file" contentType:"application/octet-stream" required:"true"`
}

// UploadAdrAttachmentInput is the request for uploading one attachment.
type UploadAdrAttachmentInput struct {
	AdrUUID string `path:"adrUuid" doc:"ADR UUID"`
	RawBody huma.MultipartFormFiles[UploadAttachmentForm]
}

// UploadAdrAttachmentOutput is the response for a stored attachment.
type UploadAdrAttachmentOutput struct {
	Body AttachmentBody
}

// GetAdrAttachmentInput is the request for fetching attachment bytes.
type GetAdrAttachmentInput struct {
	AdrUUID     string `path:"adrUuid" doc:"ADR UUID"`
	Filename    string `path:"filename" doc:"Stored attachment filename"`
	IfNoneMatch string `header:"If-None-Match" required:"false" doc:"ETag from a previous fetch"`
}

// ReplaceAdrAttachmentInput is the request for replacing attachment bytes.
type ReplaceAdrAttachmentInput struct {
	AdrUUID  string `path:"adrUuid" doc:"ADR UUID"`
	Filename string `path:"filename" doc:"Stored attachment filename"`
	IfMatch  string `header:"If-Match" required:"false" doc:"Current attachment hash for optimistic locking"`
	RawBody  huma.MultipartFormFiles[UploadAttachmentForm]
}

// ReplaceAdrAttachmentOutput is the response for a replaced attachment.
type ReplaceAdrAttachmentOutput struct {
	Body AttachmentBody
	ETag string `header:"ETag"`
}

// RenameAttachmentBody is the request body of a rename.
type RenameAttachmentBody struct {
	Name string `json:"name" minLength:"1" doc:"New descriptive filename, with or without the extension"`
}

// RenameAdrAttachmentInput is the request for renaming one attachment.
type RenameAdrAttachmentInput struct {
	AdrUUID  string `path:"adrUuid" doc:"ADR UUID"`
	Filename string `path:"filename" doc:"Stored attachment filename"`
	Body     RenameAttachmentBody
}

// RenameAdrAttachmentOutput is the response for a renamed attachment.
type RenameAdrAttachmentOutput struct {
	Body AttachmentBody
}

// DeleteAdrAttachmentInput is the request for deleting one attachment.
type DeleteAdrAttachmentInput struct {
	AdrUUID  string `path:"adrUuid" doc:"ADR UUID"`
	Filename string `path:"filename" doc:"Stored attachment filename"`
}

// DeleteAdrAttachmentOutput is the empty response of a delete.
type DeleteAdrAttachmentOutput struct{}
