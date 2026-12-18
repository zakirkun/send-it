use crate::application::dto::suppression_dto::{
    AddSuppressionRequestDto, AddSuppressionResponseDto, ListSuppressionsResponseDto,
    RemoveSuppressionResponseDto, SuppressionQueryDto,
};
use crate::interfaces::http::router::AppState;
use axum::{
    extract::{Query, State},
    http::StatusCode,
    Json,
};

pub async fn add_suppression(
    State(state): State<AppState>,
    Json(request): Json<AddSuppressionRequestDto>,
) -> (StatusCode, Json<AddSuppressionResponseDto>) {
    let response = state.manage_suppressions.add(request);
    (StatusCode::CREATED, Json(response))
}

pub async fn list_suppressions(
    State(state): State<AppState>,
    Query(query): Query<SuppressionQueryDto>,
) -> Json<ListSuppressionsResponseDto> {
    Json(state.manage_suppressions.list(&query.workspace_id))
}

pub async fn remove_suppression(
    State(state): State<AppState>,
    Query(query): Query<SuppressionQueryDto>,
) -> (StatusCode, Json<RemoveSuppressionResponseDto>) {
    let email = query.email.unwrap_or_default();
    let response = state
        .manage_suppressions
        .remove(&query.workspace_id, &email);
    let status = if response.removed {
        StatusCode::OK
    } else {
        StatusCode::NOT_FOUND
    };
    (status, Json(response))
}
