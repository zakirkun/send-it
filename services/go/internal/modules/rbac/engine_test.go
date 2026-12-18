package rbac

import "testing"

func TestDynamicRBACExplicitDenyOverridesAllowAndFiltersMenus(t *testing.T) {
	eng := NewEngine()

	// 1. Explicit Deny MUST override even super_admin wildcard "*"
	if !eng.Check([]string{"role_super_admin"}, nil, "admin:domains:suspend") {
		t.Fatalf("super_admin should have admin:domains:suspend")
	}
	if eng.Check([]string{"role_super_admin"}, []string{"admin:domains:suspend"}, "admin:domains:suspend") {
		t.Fatalf("explicit deny must override super_admin wildcard")
	}

	// 2. Dynamic Custom Role creation & live SDUI menu compilation
	customRole, err := eng.CreateRole("indonesia_kyb_reviewer", "ID KYB Reviewer", "Reviews Indonesian domains only", []string{
		"admin:overview:read",
		"admin:domains:read",
		"admin:domains:approve",
	})
	if err != nil {
		t.Fatalf("create custom role: %v", err)
	}

	nav := eng.BuildNavigationForUser([]string{customRole.ID}, nil, map[string]int{"domains": 3})
	if len(nav) != 2 {
		t.Fatalf("expected exactly 2 visible menus (overview + domains), got %d: %+v", len(nav), nav)
	}
	if nav[1].Key != "domains" || nav[1].BadgeCount != 3 {
		t.Fatalf("expected domains menu with badge=3, got %+v", nav[1])
	}

	// 3. Dynamically adding a custom menu item immediately surfaces when role grants its permission
	_, err = eng.UpsertMenu(MenuItem{
		Key:                "kyb_docs",
		Label:              "KYB NPWP Queue",
		GroupLabel:         "Trust & Safety",
		SortOrder:          25,
		RequiredPermission: "admin:domains:approve",
		Enabled:            true,
	})
	if err != nil {
		t.Fatalf("upsert custom menu: %v", err)
	}
	navAfter := eng.BuildNavigationForUser([]string{customRole.ID}, nil, nil)
	if len(navAfter) != 3 {
		t.Fatalf("expected 3 menus after adding dynamic menu item, got %d", len(navAfter))
	}

	// 4. Explicit deny on admin:domains:* immediately removes both domains & kyb_docs menus
	navDenied := eng.BuildNavigationForUser([]string{customRole.ID}, []string{"admin:domains:*"}, nil)
	if len(navDenied) != 1 || navDenied[0].Key != "overview" {
		t.Fatalf("expected only overview after explicit deny, got %+v", navDenied)
	}
}
