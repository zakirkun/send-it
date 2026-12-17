package enterprise

import "testing"

func TestAuditHashChainBYOIPAndCoreTaxEFaktur(t *testing.T) {
	mgr := NewManager()
	mgr.AppendAudit("ws_ent", "admin@acme.co.id", "sso.configured", "okta", "Enforced SAML 2.0")
	mgr.AppendAudit("ws_ent", "admin@acme.co.id", "byoip.registered", "203.0.113.0/24", "ASN 64512")

	valid, length, broken := mgr.VerifyAuditChain("ws_ent")
	if !valid || length != 2 || broken != 0 {
		t.Fatalf("expected valid hash chain of length 2, got valid=%v len=%d broken=%d", valid, length, broken)
	}

	// BYOIP validation: /28 must fail, /24 must succeed
	if _, err := mgr.RegisterBYOIP("ws_ent", "203.0.113.0/28", 64512, "ap-southeast-1"); err == nil {
		t.Fatalf("expected /28 prefix to be rejected for BGP BYOIP")
	}
	byo, err := mgr.RegisterBYOIP("ws_ent", "203.0.113.0/24", 64512, "ap-southeast-3")
	if err != nil || byo.CIDR != "203.0.113.0/24" {
		t.Fatalf("expected /24 BYOIP registration to succeed, got %+v err=%v", byo, err)
	}

	// Indonesia Coretax e-Faktur PMK 131/2024 math:
	// Harga Jual = Rp 2,299,000 (Scale Plan)
	// DPP Nilai Lain = 11/12 * 2,299,000 = 2,107,417
	// PPN 12% x DPP Nilai Lain = 252,890 (exact 11% effective!)
	ef, err := GenerateCoreTaxEFaktur("INV-2026-001", "0123.4567.8901.2345", "PT Acme Indonesia", 2299000)
	if err != nil {
		t.Fatalf("generate e-faktur: %v", err)
	}
	if ef.KodeTransaksi != "04" || ef.TarifPPNPct != 12 || ef.PPNTerutangIDR != 252890 || ef.GrandTotalIDR != 2551890 {
		t.Fatalf("unexpected Coretax e-Faktur calculation: %+v", ef)
	}
}
