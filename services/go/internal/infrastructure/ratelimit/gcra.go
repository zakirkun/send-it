package ratelimit

import (
	"sync"
	"time"
)

// Decision contains GCRA rate-limit outcome and standard X-RateLimit-* metadata.
type Decision struct {
	Allowed       bool
	Limit         int
	Remaining     int
	ResetUnix     int64
	RetryAfterSec int64
}

type bucketState struct {
	tat time.Time // Theoretical Arrival Time (GCRA)
}

// GCRALimiter enforces smooth burst-tolerant rate limiting per workspace & trust tier.
type GCRALimiter struct {
	mu     sync.Mutex
	states map[string]*bucketState
	nowFn  func() time.Time
}

func NewGCRALimiter() *GCRALimiter {
	return &GCRALimiter{
		states: make(map[string]*bucketState),
		nowFn:  time.Now,
	}
}

// PerMinuteLimit returns the canonical workspace sending rate limit per Trust Tier.
func PerMinuteLimit(tier string) (limit int, burst int) {
	switch tier {
	case "T0":
		return 20, 10
	case "T1":
		return 100, 25
	case "T2":
		return 600, 100
	case "T3":
		return 3000, 300
	case "T4":
		return 20000, 1500
	default:
		return 20, 10
	}
}

// Allow checks and consumes `cost` tokens for workspaceID using GCRA.
func (l *GCRALimiter) Allow(workspaceID, trustTier string, cost int) Decision {
	if cost <= 0 {
		cost = 1
	}
	limit, burst := PerMinuteLimit(trustTier)
	emissionInterval := time.Minute / time.Duration(limit)
	burstTolerance := emissionInterval * time.Duration(burst)
	costDuration := emissionInterval * time.Duration(cost)

	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.nowFn()
	st, ok := l.states[workspaceID]
	if !ok {
		st = &bucketState{tat: now}
		l.states[workspaceID] = st
	}

	tat := st.tat
	idleBucket := !tat.After(now)
	if tat.Before(now) {
		tat = now
	}
	newTAT := tat.Add(costDuration)
	allowAt := newTAT.Add(-burstTolerance)

	// Allow an idle bucket to accept a single multi-recipient request up to the per-minute limit
	// (recording the full TAT debt so subsequent requests wait out the emission window cleanly, S4-18).
	if allowAt.After(now) && !(idleBucket && cost <= limit) {
		retryAfter := int64(allowAt.Sub(now).Seconds()) + 1
		return Decision{
			Allowed:       false,
			Limit:         limit,
			Remaining:     0,
			ResetUnix:     tat.Unix(),
			RetryAfterSec: retryAfter,
		}
	}

	st.tat = newTAT
	usedBudget := newTAT.Sub(now)
	remaining := int((burstTolerance - usedBudget) / emissionInterval)
	if remaining < 0 {
		remaining = 0
	}
	return Decision{
		Allowed:   true,
		Limit:     limit,
		Remaining: remaining,
		ResetUnix: newTAT.Unix(),
	}
}
