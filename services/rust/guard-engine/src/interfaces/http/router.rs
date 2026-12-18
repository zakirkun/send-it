use crate::application::usecases::evaluate_email_usecase::EvaluateEmailUseCase;
use crate::application::usecases::manage_suppressions_usecase::ManageSuppressionsUseCase;
use crate::interfaces::http::{evaluation_handler, health_handler, suppression_handler};
use axum::{
    extract::{Request, State},
    http::StatusCode,
    middleware::{self, Next},
    response::Response,
    routing::{get, post},
    Router,
};
use std::sync::Arc;

#[derive(Clone)]
pub struct AppState {
    pub evaluate_email: Arc<EvaluateEmailUseCase>,
    pub manage_suppressions: Arc<ManageSuppressionsUseCase>,
    pub internal_token: Option<String>,
}

fn constant_time_eq(a: &[u8], b: &[u8]) -> bool {
    if a.len() != b.len() {
        return false;
    }
    let mut diff: u8 = 0;
    for (x, y) in a.iter().zip(b.iter()) {
        diff |= x ^ y;
    }
    diff == 0
}

async fn require_internal_token(
    State(state): State<AppState>,
    req: Request,
    next: Next,
) -> Result<Response, StatusCode> {
    if let Some(expected) = &state.internal_token {
        let provided = req
            .headers()
            .get("x-internal-token")
            .and_then(|v| v.to_str().ok())
            .unwrap_or("");
        if !constant_time_eq(provided.as_bytes(), expected.as_bytes()) {
            return Err(StatusCode::UNAUTHORIZED);
        }
    }
    Ok(next.run(req).await)
}

pub fn build_router(state: AppState) -> Router {
    let internal_routes = Router::new()
        .route(
            "/internal/v1/evaluate",
            post(evaluation_handler::evaluate_email),
        )
        .route(
            "/internal/v1/suppressions",
            get(suppression_handler::list_suppressions)
                .post(suppression_handler::add_suppression)
                .delete(suppression_handler::remove_suppression),
        )
        .layer(middleware::from_fn_with_state(
            state.clone(),
            require_internal_token,
        ));

    Router::new()
        .route("/healthz", get(health_handler::healthz))
        .merge(internal_routes)
        .with_state(state)
}
