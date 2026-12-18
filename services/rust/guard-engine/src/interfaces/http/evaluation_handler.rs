use crate::application::dto::evaluation_dto::{EvaluateEmailRequestDto, EvaluateEmailResponseDto};
use crate::interfaces::http::router::AppState;
use axum::{extract::State, http::StatusCode, Json};

pub async fn evaluate_email(
    State(state): State<AppState>,
    Json(request): Json<EvaluateEmailRequestDto>,
) -> (StatusCode, Json<EvaluateEmailResponseDto>) {
    let response = state.evaluate_email.execute(request).await;
    (StatusCode::OK, Json(response))
}
