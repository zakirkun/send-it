use crate::domain::entities::TrustTier;
use crate::domain::policy::velocity_per_minute_cap;
use crate::domain::ports::VelocityLimiter;
use std::collections::HashMap;
use std::sync::Mutex;
use std::time::{Duration, Instant};

struct VelocityBucket {
    window_start: Instant,
    count: u32,
}

pub struct InMemoryVelocityLimiter {
    buckets: Mutex<HashMap<String, VelocityBucket>>,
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
    fn is_velocity_exceeded(&self, workspace_id: &str, tier: TrustTier) -> bool {
        let per_minute_cap = velocity_per_minute_cap(tier);
        let mut map = match self.buckets.lock() {
            Ok(guard) => guard,
            Err(_) => return false,
        };
        let now = Instant::now();
        let entry = map
            .entry(workspace_id.to_string())
            .or_insert_with(|| VelocityBucket {
                window_start: now,
                count: 0,
            });
        if now.duration_since(entry.window_start) >= Duration::from_secs(60) {
            entry.window_start = now;
            entry.count = 0;
        }
        entry.count += 1;
        entry.count > per_minute_cap
    }
}
