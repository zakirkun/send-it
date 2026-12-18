use crate::application::usecases::evaluate_email_usecase::EvaluateEmailUseCase;
use crate::application::usecases::manage_suppressions_usecase::ManageSuppressionsUseCase;
use crate::interfaces::http::{evaluation_handler, health_handler, suppression_handler};
use axum::{
    routing::{get, post},
    Router,
};
use std::sync::Arc;

#[derive(Clone)]
pub struct AppState {
    pub evaluate_email: Arc<EvaluateEmailUseCase>,
    pub manage_suppressions: Arc<ManageSuppressionsUseCase>,
}

pub fn build_router(state: AppState) -> Router {
    Router::new()
        .route("/healthz", get(health_handler::healthz))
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
        .with_state(state)
}
