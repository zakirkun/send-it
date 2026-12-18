use crate::domain::entities::TrustTier;
use crate::domain::policy::velocity_per_minute_cap;
use crate::domain::ports::VelocityLimiter;
use std::collections::HashMap;
use std::sync::Mutex;
use std::time::{Duration, Instant};

struct GcraBucket {
    tat: Instant,
    last_seen: Instant,
}

/// Smooth GCRA velocity limiter weighted by recipient count (`to.len().max(1)`),
/// preventing 2x fixed-window boundary bursts and bounding memory via stale eviction (S3-09).
pub struct InMemoryVelocityLimiter {
    buckets: Mutex<HashMap<String, GcraBucket>>,
}

impl Default for InMemoryVelocityLimiter {
    fn default() -> Self {
        Self::new()
    }
}

impl InMemoryVelocityLimiter {
    pub fn new() -> Self {
        Self {
            buckets: Mutex::new(HashMap::new()),
        }
    }
}

impl VelocityLimiter for InMemoryVelocityLimiter {
    fn is_velocity_exceeded(&self, workspace_id: &str, tier: TrustTier, cost: u32) -> bool {
        let per_minute_cap = velocity_per_minute_cap(tier).max(1) as u64;
        let units = cost.max(1) as u64;
        let emission = Duration::from_nanos(60_000_000_000 / per_minute_cap);
        let burst = emission.saturating_mul(per_minute_cap as u32);
        let increment = emission.saturating_mul(units as u32);

        let mut map = match self.buckets.lock() {
            Ok(guard) => guard,
            // Fail closed when mutex is poisoned instead of silently bypassing velocity limits.
            Err(_) => return true,
        };
        let now = Instant::now();
        if map.len() > 10_000 {
            map.retain(|_, b| now.duration_since(b.last_seen) < Duration::from_secs(300));
        }

        let entry = map
            .entry(workspace_id.to_string())
            .or_insert_with(|| GcraBucket {
                tat: now,
                last_seen: now,
            });
        entry.last_seen = now;

        let base_tat = if entry.tat < now { now } else { entry.tat };
        let new_tat = base_tat + increment;
        if new_tat > now + burst {
            return true;
        }
        entry.tat = new_tat;
        false
    }
}
