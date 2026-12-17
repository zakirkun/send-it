package audiences

import "testing"

func TestCSVHygieneQuarantineAndUUPDPDSARErasure(t *testing.T) {
	mgr := NewManager()
	aud, err := mgr.CreateAudience("ws_1", "Indonesia Newsletter", "Jl. Sudirman Jakarta", true)
	if err != nil {
		t.Fatalf("create audience: %v", err)
	}

	// Dirty CSV (>15% invalid/disposable) must be blocked by Hygiene Shield
	dirtyCSV := "email,first_name\nok1@gmail.com,A\nok2@gmail.com,B\nbad1@mailinator.com,C\ninvalid-email,D\nok3@gmail.com,E\n"
	sum, err := mgr.ImportCSV("ws_1", aud.ID, dirtyCSV, "127.0.0.1")
	if err != nil {
		t.Fatalf("import csv: %v", err)
	}
	if !sum.QuarantinedList || sum.Imported != 0 {
		t.Fatalf("expected dirty CSV to be quarantined with 0 imports, got %+v", sum)
	}

	// Clean contact upsert + DSAR erasure
	cnt, err := mgr.UpsertContact("ws_1", aud.ID, "siti@example.co.id", "Siti", "Rahma", "id-ID", "explicit_opt_in", "signup_form", "10.0.0.1", nil)
	if err != nil {
		t.Fatalf("upsert contact: %v", err)
	}
	origEmail, erased, err := mgr.EraseDSAR("ws_1", cnt.ID, "10.0.0.1")
	if err != nil || origEmail != "siti@example.co.id" {
		t.Fatalf("erase dsar failed: %v", err)
	}
	if erased.ConsentStatus != "erased" || erased.FirstName != "" || erased.Email == origEmail {
		t.Fatalf("PII was not scrubbed on DSAR erase: %+v", erased)
	}

	// Re-importing the erased person must be blocked automatically
	if _, err := mgr.UpsertContact("ws_1", aud.ID, "siti@example.co.id", "Siti", "", "id-ID", "explicit_opt_in", "api", "", nil); err == nil {
		t.Fatalf("expected re-import of DSAR-erased contact to be blocked")
	}
}
