package cache

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	"github.com/send-it/sendit-core/internal/infrastructure/ratelimit"
)

const StateSyncChannel = "sendit.state.sync"

// atomic GCRA Lua script for Valkey/Redis (supports multi-recipient cost > 1 safely).
var gcraLua = redis.NewScript(`
local key = KEYS[1]
local now_ms = tonumber(ARGV[1])
local emission_ms = tonumber(ARGV[2])
local burst_ms = tonumber(ARGV[3])
local cost = tonumber(ARGV[4])
local ttl_ms = tonumber(ARGV[5])

local tat = tonumber(redis.call("GET", key) or "0")
if tat < now_ms then
  tat = now_ms
end

local increment = emission_ms * cost
local allow_at = tat - burst_ms
if now_ms < allow_at then
  local retry_ms = allow_at - now_ms
  return {0, 0, retry_ms, tat}
end

local new_tat = tat + increment
local remaining_ms = burst_ms - (new_tat - now_ms)
local remaining = 0
if remaining_ms > 0 and emission_ms > 0 then
  remaining = math.floor(remaining_ms / emission_ms)
end

redis.call("SET", key, tostring(new_tat), "PX", ttl_ms)
return {1, remaining, 0, new_tat}
`)

// ValkeyClient wraps go-redis/v9 for distributed GCRA rate limiting, shared KV caching,
// and cross-process state invalidation Pub/Sub between ingest-api and smtp-ingress.
type ValkeyClient struct {
	rdb    *redis.Client
	logger *slog.Logger
}

// ConnectValkey parses a redis:// or valkey:// URL, connects, and pings Valkey.
func ConnectValkey(ctx context.Context, rawURL string, logger *slog.Logger) (*ValkeyClient, error) {
	u := strings.TrimSpace(rawURL)
	if u == "" {
		return nil, errors.New("VALKEY_URL is empty")
	}
	if strings.HasPrefix(u, "valkey://") {
		u = "redis://" + strings.TrimPrefix(u, "valkey://")
	}
	if strings.HasPrefix(u, "valkeys://") {
		u = "rediss://" + strings.TrimPrefix(u, "valkeys://")
	}
	opts, err := redis.ParseURL(u)
	if err != nil {
		return nil, fmt.Errorf("parse VALKEY_URL: %w", err)
	}
	opts.DialTimeout = 3 * time.Second
	opts.ReadTimeout = 2 * time.Second
	opts.WriteTimeout = 2 * time.Second
	opts.PoolSize = 32

	rdb := redis.NewClient(opts)
	pingCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	if err := rdb.Ping(pingCtx).Err(); err != nil {
		_ = rdb.Close()
		return nil, fmt.Errorf("ping valkey: %w", err)
	}
	return &ValkeyClient{rdb: rdb, logger: logger}, nil
}

func (c *ValkeyClient) Close() error {
	if c == nil || c.rdb == nil {
		return nil
	}
	return c.rdb.Close()
}

// AllowGCRA executes an atomic distributed GCRA check in Valkey matching ratelimit.Decision.
func (c *ValkeyClient) AllowGCRA(ctx context.Context, workspaceID, trustTier string, cost int) (ratelimit.Decision, error) {
	if c == nil || c.rdb == nil {
		return ratelimit.Decision{}, errors.New("valkey client not initialized")
	}
	limitPerMinute, burst := ratelimit.PerMinuteLimit(trustTier)
	if cost <= 0 {
		cost = 1
	}
	now := time.Now().UTC()
	emissionMs := int64(math.Max(1, float64(60000)/float64(limitPerMinute)))
	burstMs := emissionMs * int64(burst)
	ttlMs := burstMs + emissionMs*int64(cost) + 60000

	res, err := gcraLua.Run(ctx, c.rdb, []string{"sendit:gcra:" + workspaceID},
		now.UnixMilli(), emissionMs, burstMs, cost, ttlMs,
	).Int64Slice()
	if err != nil {
		return ratelimit.Decision{}, err
	}
	if len(res) < 4 {
		return ratelimit.Decision{}, errors.New("unexpected gcra lua result")
	}
	retrySec := int64(0)
	if res[2] > 0 {
		retrySec = (res[2] / 1000) + 1
	}
	return ratelimit.Decision{
		Allowed:       res[0] == 1,
		Limit:         limitPerMinute,
		Remaining:     int(res[1]),
		ResetUnix:     time.UnixMilli(res[3]).UTC().Unix(),
		RetryAfterSec: retrySec,
	}, nil
}

func (c *ValkeyClient) SetJSON(ctx context.Context, key string, val any, ttl time.Duration) error {
	if c == nil || c.rdb == nil {
		return nil
	}
	raw, err := json.Marshal(val)
	if err != nil {
		return err
	}
	return c.rdb.Set(ctx, "sendit:kv:"+key, raw, ttl).Err()
}

func (c *ValkeyClient) GetJSON(ctx context.Context, key string, dest any) (bool, error) {
	if c == nil || c.rdb == nil {
		return false, nil
	}
	raw, err := c.rdb.Get(ctx, "sendit:kv:"+key).Bytes()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return false, nil
		}
		return false, err
	}
	return true, json.Unmarshal(raw, dest)
}

// PublishStateChange notifies peer instances (e.g. smtp-ingress) that a persisted state namespace changed.
func (c *ValkeyClient) PublishStateChange(ctx context.Context, namespace string) {
	if c == nil || c.rdb == nil || strings.TrimSpace(namespace) == "" {
		return
	}
	pubCtx, cancel := context.WithTimeout(ctx, 1*time.Second)
	defer cancel()
	if err := c.rdb.Publish(pubCtx, StateSyncChannel, namespace).Err(); err != nil && c.logger != nil {
		c.logger.Warn("valkey state sync publish failed", "namespace", namespace, "error", err)
	}
}

// SubscribeStateChanges listens for cross-process state invalidations until ctx is cancelled.
func (c *ValkeyClient) SubscribeStateChanges(ctx context.Context, onNamespace func(namespace string)) {
	if c == nil || c.rdb == nil || onNamespace == nil {
		return
	}
	pubsub := c.rdb.Subscribe(ctx, StateSyncChannel)
	go func() {
		defer func() { _ = pubsub.Close() }()
		ch := pubsub.Channel()
		for {
			select {
			case <-ctx.Done():
				return
			case msg, ok := <-ch:
				if !ok {
					return
				}
				if ns := strings.TrimSpace(msg.Payload); ns != "" {
					onNamespace(ns)
				}
			}
		}
	}()
}

// HybridLimiter uses Valkey distributed GCRA when connected, transparently falling back to local GCRA.
type HybridLimiter struct {
	valkey *ValkeyClient
	local  *ratelimit.GCRALimiter
	logger *slog.Logger
}

func NewHybridLimiter(valkey *ValkeyClient, logger *slog.Logger) *HybridLimiter {
	return &HybridLimiter{
		valkey: valkey,
		local:  ratelimit.NewGCRALimiter(),
		logger: logger,
	}
}

func (h *HybridLimiter) Allow(ctx context.Context, workspaceID, trustTier string, cost int) ratelimit.Decision {
	if h.valkey != nil {
		dec, err := h.valkey.AllowGCRA(ctx, workspaceID, trustTier, cost)
		if err == nil {
			return dec
		}
		if h.logger != nil {
			h.logger.Warn("valkey GCRA unavailable, falling back to local limiter", "workspace_id", workspaceID, "error", err)
		}
	}
	return h.local.Allow(workspaceID, trustTier, cost)
}
