package dto

import "github.com/send-it/sendit-core/internal/modules/finopsstudio"

// CompileVisualBlocksRequest is the transport DTO for POST /v1/builder/compile.
type CompileVisualBlocksRequest struct {
	BrandName   string                    `json:"brand_name"`
	AccentColor string                    `json:"accent_color"`
	Locale      string                    `json:"locale"`
	Blocks      []finopsstudio.EmailBlock `json:"blocks"`
}

// SaveVisualBuilderTemplateRequest is the transport DTO for POST /v1/builder/save-template.
type SaveVisualBuilderTemplateRequest struct {
	Slug        string                    `json:"slug"`
	Name        string                    `json:"name"`
	Subject     string                    `json:"subject"`
	BrandName   string                    `json:"brand_name"`
	AccentColor string                    `json:"accent_color"`
	Locale      string                    `json:"locale"`
	Blocks      []finopsstudio.EmailBlock `json:"blocks"`
	Publish     bool                      `json:"publish"`
}

// ComputeSTOPlanRequest is the transport DTO for POST /v1/sto/plan.
type ComputeSTOPlanRequest struct {
	Recipients []string `json:"recipients"`
	Timezone   string   `json:"timezone"`
}
