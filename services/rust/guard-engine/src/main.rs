mod engine;
mod hygiene;
mod models;
mod phishing;
mod spam;

use crate::engine::GuardEngine;
use crate::models::{AddSuppressionRequest, EvaluateRequest, SuppressionQuery};
use axum::{
    extract::{Query, State},
    http::StatusCode,
    routing::{get, post},
    Json, Router,
};
use serde_json::json;
use std::env;
use std::net::SocketAddr;
use std::sync::Arc;
use tracing::info;

#[derive(Clone)]
struct AppState {
    engine: Arc<GuardEngine>,
}

#[tokio::main]
async fn main() {
    tracing_subscriber::fmt()
        .with_env_filter(env::var("RUST_LOG").unwrap_or_else(|_| "info".to_string()))
        .init();

    let addr: SocketAddr = env::var("GUARD_ENGINE_ADDR")
        .unwrap_or_else(|_| "0.0.0.0:8081".to_string())
        .parse()
        .expect("invalid GUARD_ENGINE_ADDR");

    let rspamd_url = env::var("RSPAMD_URL").ok().filter(|s| !s.trim().is_empty());
    let state = AppState {
        engine: Arc::new(GuardEngine::new(rspamd_url.clone())),
    };

    let app = Router::new()
        .route("/healthz", get(healthz))
        .route("/internal/v1/evaluate", post(evaluate_handler))
        .route(
            "/internal/v1/suppressions",
            get(list_suppressions_handler)
                .post(add_suppression_handler)
                .delete(remove_suppression_handler),
        )
        .with_state(state);

    info!(%addr, ?rspamd_url, "Send-It Rust guard-engine listening");
    let listener = tokio::net::TcpListener::bind(addr)
        .await
        .expect("failed to bind guard-engine address");

    axum::serve(listener, app).await.expect("guard-engine server error");
}

async fn healthz() -> Json<serde_json::Value> {
    Json(json!({
        "service": "guard-engine",
        "status": "ok",
        "layers": ["L1_velocity", "L2_hygiene", "L3_spam_url_malware", "L4_ai_phish"]
    }))
}

async fn evaluate_handler(
    State(state): State<AppState>,
    Json(req): Json<EvaluateRequest>,
) -> (StatusCode, Json<serde_json::Value>) {
    let verdict = state.engine.evaluate(&req).await;
    (StatusCode::OK, Json(json!(verdict)))
}

async fn add_suppression_handler(
    State(state): State<AppState>,
    Json(req): Json<AddSuppressionRequest>,
) -> (StatusCode, Json<serde_json::Value>) {
    state
        .engine
        .hygiene
        .add_suppression(&req.workspace_id, &req.email);
    (
        StatusCode::CREATED,
        Json(json!({
            "status": "suppressed",
            "workspace_id": req.workspace_id,
            "email": req.email,
            "reason": req.reason
        })),
    )
}

async fn list_suppressions_handler(
    State(state): State<AppState>,
    Query(q): Query<SuppressionQuery>,
) -> Json<serde_json::Value> {
    let emails = state.engine.hygiene.list_suppressions(&q.workspace_id);
    Json(json!({
        "workspace_id": q.workspace_id,
        "count": emails.len(),
        "emails": emails
    }))
}

async fn remove_suppression_handler(
    State(state): State<AppState>,
    Query(q): Query<SuppressionQuery>,
) -> (StatusCode, Json<serde_json::Value>) {
    let email = q.email.unwrap_or_default();
    let removed = state
        .engine
        .hygiene
        .remove_suppression(&q.workspace_id, &email);
    let status = if removed {
        StatusCode::OK
    } else {
        StatusCode::NOT_FOUND
    };
    (
        status,
        Json(json!({
            "removed": removed,
            "workspace_id": q.workspace_id,
            "email": email
        })),
    )
}
