package ippools

import "testing"

func TestDedicatedIPWarmupOverflowAndBlacklistFailover(t *testing.T) {
	mgr := NewManager()
	ip, err := mgr.ProvisionDedicatedIP("ws_scale", "203.0.113.50", "mail.acme.co.id", true)
	if err != nil {
		t.Fatalf("provision dedicated ip: %v", err)
	}
	if ip.Warmup == nil || ip.Warmup.CurrentDay != 1 || ip.Warmup.DailyCapTotal != 50 {
		t.Fatalf("unexpected day 1 warmup schedule: %+v", ip.Warmup)
	}

	// Exhaust Day-1 Google ISP cap (35% of 50 = 17 messages)
	googleCap := ip.Warmup.ISPDailyCaps["google"]
	for i := 0; i < googleCap; i++ {
		dec, err := mgr.AllocateForSend("203.0.113.50", "gmail.com")
		if err != nil || dec.Overflowed || dec.SelectedIP != "203.0.113.50" {
			t.Fatalf("message %d expected direct dedicated IP, got %+v err=%v", i+1, dec, err)
		}
	}

	// Next Gmail send must smoothly overflow to warm shared pool instead of failing
	overflowDec, err := mgr.AllocateForSend("203.0.113.50", "gmail.com")
	if err != nil || !overflowDec.Overflowed || overflowDec.PoolName != "pool_tx_shared_warm" {
		t.Fatalf("expected warmup overflow to pool_tx_shared_warm, got %+v err=%v", overflowDec, err)
	}

	// Blacklisting the IP must immediately failover to AWS SES failover pool
	_, _ = mgr.SetStatus("203.0.113.50", "blacklisted")
	failoverDec, err := mgr.AllocateForSend("203.0.113.50", "outlook.com")
	if err != nil || !failoverDec.Overflowed || failoverDec.PoolName != "pool_failover_ses" {
		t.Fatalf("expected immediate AWS SES failover on blacklisted IP, got %+v err=%v", failoverDec, err)
	}
}
