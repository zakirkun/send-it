use serde::{Deserialize, Serialize};

#[derive(Debug, Clone, Deserialize)]
pub struct AddSuppressionRequestDto {
    pub workspace_id: String,
    pub email: String,
    pub reason: String,
}

#[derive(Debug, Clone, Serialize)]
pub struct AddSuppressionResponseDto {
    pub status: String,
    pub workspace_id: String,
    pub email: String,
    pub reason: String,
}

#[derive(Debug, Clone, Deserialize)]
pub struct SuppressionQueryDto {
    pub workspace_id: String,
    #[serde(default)]
    pub email: Option<String>,
}

#[derive(Debug, Clone, Serialize)]
pub struct ListSuppressionsResponseDto {
    pub workspace_id: String,
    pub count: usize,
    pub emails: Vec<String>,
}

#[derive(Debug, Clone, Serialize)]
pub struct RemoveSuppressionResponseDto {
    pub removed: bool,
    pub workspace_id: String,
    pub email: String,
}
