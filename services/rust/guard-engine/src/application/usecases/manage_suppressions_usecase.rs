use crate::application::dto::suppression_dto::{
    AddSuppressionRequestDto, AddSuppressionResponseDto, ListSuppressionsResponseDto,
    RemoveSuppressionResponseDto,
};
use crate::domain::ports::SuppressionRepository;
use std::sync::Arc;

pub struct ManageSuppressionsUseCase {
    repository: Arc<dyn SuppressionRepository>,
}

impl ManageSuppressionsUseCase {
    pub fn new(repository: Arc<dyn SuppressionRepository>) -> Self {
        Self { repository }
    }

    pub fn add(&self, req: AddSuppressionRequestDto) -> AddSuppressionResponseDto {
        self.repository.add_suppression(&req.workspace_id, &req.email);
        AddSuppressionResponseDto {
            status: "suppressed".to_string(),
            workspace_id: req.workspace_id,
            email: req.email,
            reason: req.reason,
        }
    }

    pub fn list(&self, workspace_id: &str) -> ListSuppressionsResponseDto {
        let emails = self.repository.list_suppressions(workspace_id);
        ListSuppressionsResponseDto {
            workspace_id: workspace_id.to_string(),
            count: emails.len(),
            emails,
        }
    }

    pub fn remove(&self, workspace_id: &str, email: &str) -> RemoveSuppressionResponseDto {
        let removed = self.repository.remove_suppression(workspace_id, email);
        RemoveSuppressionResponseDto {
            removed,
            workspace_id: workspace_id.to_string(),
            email: email.to_string(),
        }
    }
}
