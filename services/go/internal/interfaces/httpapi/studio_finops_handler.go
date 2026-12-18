package httpapi

import (
	"net/http"
	"strings"
	"time"

	"github.com/send-it/sendit-core/internal/application/dto"
	"github.com/send-it/sendit-core/internal/modules/billing"
	"github.com/send-it/sendit-core/internal/modules/customerportal"
	"github.com/send-it/sendit-core/internal/modules/enterprise"
	"github.com/send-it/sendit-core/internal/modules/finopsstudio"
)

func (s *Server) registerStudioAndFinOpsRoutes(mux *http.ServeMux) {
	// 1. Visual Block Email Builder & AI Send-Time Optimization (STO)
	mux.HandleFunc("POST /v1/builder/compile", s.handleCompileVisualBlocks)
	mux.HandleFunc("POST /v1/builder/save-template", s.handleSaveVisualBuilderTemplate)
	mux.HandleFunc("POST /v1/sto/plan", s.handleComputeSTOPlan)

	// 2. Self-Service Billing Forecast, Hard Monthly Spend Caps & Indonesian PKP NPWP Tax Profile
	mux.HandleFunc("GET /v1/billing/self-serve", s.handleBillingSelfServeOverview)
	mux.HandleFunc("PUT /v1/billing/tax-profile", s.handleSaveTaxProfile)
	mux.HandleFunc("PUT /v1/billing/spend-cap", s.handleSaveSpendCap)
	mux.HandleFunc("POST /v1/billing/self-serve/efaktur", s.handleSelfServeEFaktur)

	// 3. SIEM Audit Log Export (CSV/NDJSON/CEF) & MCP AI-Agent Tooling Manifest
	mux.HandleFunc("GET /v1/enterprise/audit-logs/export", s.handleExportSIEMAuditLogs)
	mux.HandleFunc("GET /v1/developer/mcp-manifest", s.handleGetMCPManifest)
}

func (s *Server) handleCompileVisualBlocks(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.authenticate(w, r, ""); !ok {
		return
	}
	var req dto.CompileVisualBlocksRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed visual builder payload.")
		return
	}
	compiled, err := finopsstudio.CompileVisualBlocks(req.BrandName, req.AccentColor, req.Locale, req.Blocks)
	if err != nil {
		writeError(w, http.StatusBadRequest, "builder_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, compiled)
}

func (s *Server) handleSaveVisualBuilderTemplate(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "templates:manage")
	if !ok {
		return
	}
	var req dto.SaveVisualBuilderTemplateRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed builder template save JSON.")
		return
	}
	loc := strings.ToLower(strings.TrimSpace(req.Locale))
	if loc == "" {
		loc = "en"
	}
	compiled, err := finopsstudio.CompileVisualBlocks(req.BrandName, req.AccentColor, loc, req.Blocks)
	if err != nil {
		writeError(w, http.StatusBadRequest, "builder_error", err.Error())
		return
	}
	subj := strings.TrimSpace(req.Subject)
	if subj == "" {
		subj = req.Name
	}
	tpl, err := s.customerPortal.CreateTemplate(
		principal.WorkspaceID, req.Slug, req.Name, "broadcast", loc,
		map[string]customerportal.LocalizedContent{
			loc: {Subject: subj, HTMLBody: compiled.HTML, TextBody: compiled.Text},
		},
		nil, req.Publish, principal.KeyPrefix,
	)
	if err != nil {
		writeError(w, http.StatusBadRequest, "template_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "builder.saved_template", tpl.Slug, "Blocks compiled to HTML")
	writeJSON(w, http.StatusCreated, map[string]any{
		"template": tpl,
		"compiled": compiled,
	})
}

func (s *Server) handleComputeSTOPlan(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	var req dto.ComputeSTOPlanRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed STO request JSON.")
		return
	}
	loc := finopsstudio.ResolveLocation(req.Timezone)
	hist := make(map[string]int)
	for _, c := range s.engagement.ListContactsEngagement(principal.WorkspaceID, "") {
		if c.LastOpenedAt != nil {
			hist[c.Email] = c.LastOpenedAt.In(loc).Hour()
		}
	}
	plan, err := finopsstudio.ComputeSTOPredictions(req.Recipients, req.Timezone, hist)
	if err != nil {
		writeError(w, http.StatusBadRequest, "sto_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, plan)
}

func (s *Server) handleBillingSelfServeOverview(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	sub := s.billing.GetSubscription(principal.WorkspaceID)
	usage := s.billing.GetUsage(principal.WorkspaceID)
	inv := s.billing.CalculateInvoice(principal.WorkspaceID)
	plan := billing.Catalog[sub.PlanCode]
	taxProf := s.finopsStudio.GetTaxProfile(principal.WorkspaceID)
	spendCap := s.finopsStudio.GetSpendCap(principal.WorkspaceID, sub.Currency)
	forecast := finopsstudio.ComputeBillingForecast(plan, sub, usage, spendCap, time.Now().UTC().Day())

	writeJSON(w, http.StatusOK, map[string]any{
		"subscription": sub,
		"usage":        usage,
		"invoice":      inv,
		"forecast":     forecast,
		"spend_cap":    spendCap,
		"tax_profile":  taxProf,
	})
}

func (s *Server) handleSaveTaxProfile(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "billing:manage")
	if !ok {
		return
	}
	var req finopsstudio.TaxProfile
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed tax profile JSON.")
		return
	}
	req.WorkspaceID = principal.WorkspaceID
	saved, err := s.finopsStudio.SaveTaxProfile(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "tax_profile_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "billing.tax_profile_updated", saved.NPWP16, saved.CompanyLegalName)
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleSaveSpendCap(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "billing:manage")
	if !ok {
		return
	}
	var req finopsstudio.SpendCapPolicy
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_payload", "Malformed spend cap JSON.")
		return
	}
	req.WorkspaceID = principal.WorkspaceID
	saved, err := s.finopsStudio.SaveSpendCap(req)
	if err != nil {
		writeError(w, http.StatusBadRequest, "spend_cap_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "billing.spend_cap_updated", saved.Currency, "Cap updated")
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleSelfServeEFaktur(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "billing:manage")
	if !ok {
		return
	}
	tp := s.finopsStudio.GetTaxProfile(principal.WorkspaceID)
	if tp.NPWP16 == "" || tp.CompanyLegalName == "" {
		writeError(w, http.StatusBadRequest, "tax_profile_incomplete", "Save your 16-digit PKP NPWP and Legal Company Name before exporting e-Faktur.")
		return
	}
	inv := s.billing.CalculateInvoice(principal.WorkspaceID)
	harga := inv.SubtotalMinor + inv.OverageMinor
	if inv.Currency != "IDR" {
		writeError(w, http.StatusBadRequest, "efaktur_not_applicable", "Indonesian Coretax e-Faktur (PMK 131/2024) is only available for IDR-billed subscriptions.")
		return
	}
	if harga <= 0 {
		writeError(w, http.StatusBadRequest, "efaktur_zero_amount", "Cannot generate e-Faktur for a Rp 0 invoice (Free plan or zero taxable base).")
		return
	}
	ef, err := enterprise.GenerateCoreTaxEFaktur("INV-SELF-"+time.Now().UTC().Format("20060102"), tp.NPWP16, tp.CompanyLegalName, harga)
	if err != nil {
		writeError(w, http.StatusBadRequest, "efaktur_error", err.Error())
		return
	}
	s.enterprise.AppendAudit(principal.WorkspaceID, principal.KeyPrefix, "billing.self_serve_efaktur", ef.InvoiceNumber, "NPWP="+ef.BuyerNPWP16)
	writeJSON(w, http.StatusOK, ef)
}

func (s *Server) handleExportSIEMAuditLogs(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	format := r.URL.Query().Get("format")
	entries := s.enterprise.ListAudits(principal.WorkspaceID)
	contentType, filename, payload := finopsstudio.ExportAuditLogs(entries, format)
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", `attachment; filename="`+filename+`"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(payload))
}

func (s *Server) handleGetMCPManifest(w http.ResponseWriter, r *http.Request) {
	principal, ok := s.authenticate(w, r, "")
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, finopsstudio.BuildMCPManifest(s.publicBaseURL, principal.WorkspaceID))
}
