use guard_engine::application::usecases::evaluate_email_usecase::EvaluateEmailUseCase;
use guard_engine::application::usecases::manage_suppressions_usecase::ManageSuppressionsUseCase;
use guard_engine::infrastructure::memory_suppression_repository::InMemorySuppressionRepository;
use guard_engine::infrastructure::memory_velocity_limiter::InMemoryVelocityLimiter;
use guard_engine::infrastructure::multilingual_phishing_classifier::MultilingualPhishingClassifier;
use guard_engine::infrastructure::rspamd_spam_scanner::RspamdSpamScanner;
use guard_engine::interfaces::http::router::{build_router, AppState};
use std::env;
use std::net::SocketAddr;
use std::sync::Arc;
use tracing::info;

#[tokio::main]
async fn main() {
    tracing_subscriber::fmt()
        .with_env_filter(env::var("RUST_LOG").unwrap_or_else(|_| "info".to_string()))
        .init();

    let addr: SocketAddr = env::var("GUARD_ENGINE_ADDR")
        .unwrap_or_else(|_| "127.0.0.1:8081".to_string())
        .parse()
        .expect("invalid GUARD_ENGINE_ADDR");

    let rspamd_url = env::var("RSPAMD_URL")
        .ok()
        .filter(|value| !value.trim().is_empty());

    let internal_token = env::var("INTERNAL_GUARD_TOKEN")
        .ok()
        .map(|value| value.trim().to_string())
        .filter(|value| !value.is_empty());

    // Wire infrastructure adapters -> application use cases -> HTTP router
    let suppression_repo = Arc::new(InMemorySuppressionRepository::new());
    let velocity_limiter = Arc::new(InMemoryVelocityLimiter::new());
    let spam_scanner = Arc::new(RspamdSpamScanner::new(rspamd_url.clone()));
    let phishing_classifier = Arc::new(MultilingualPhishingClassifier);

    let state = AppState {
        evaluate_email: Arc::new(EvaluateEmailUseCase::new(
            velocity_limiter,
            suppression_repo.clone(),
            spam_scanner,
            phishing_classifier,
        )),
        manage_suppressions: Arc::new(ManageSuppressionsUseCase::new(suppression_repo)),
        internal_token,
    };

    let app = build_router(state);

    info!(%addr, ?rspamd_url, "Send-It Rust guard-engine listening");
    let listener = tokio::net::TcpListener::bind(addr)
        .await
        .expect("failed to bind guard-engine address");

    axum::serve(listener, app)
        .with_graceful_shutdown(async {
            let _ = tokio::signal::ctrl_c().await;
            info!("shutting down Send-It Rust guard-engine gracefully");
        })
        .await
        .expect("guard-engine server error");
}
