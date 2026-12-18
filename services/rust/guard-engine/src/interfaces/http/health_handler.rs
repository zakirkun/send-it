use crate::application::dto::health_dto::HealthCheckResponseDto;
use axum::Json;

pub async fn healthz() -> Json<HealthCheckResponseDto> {
    Json(HealthCheckResponseDto::default())
}
