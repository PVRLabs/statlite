#[path = "../axum_metrics.rs"]
mod axum_metrics;
#[path = "../metrics.rs"]
mod metrics;

use axum::{Router, http::StatusCode, routing::get};
use std::{sync::Arc, time::Duration};

fn app_status() -> &'static str {
    "UP"
}

#[tokio::main(flavor = "multi_thread", worker_threads = 2)]
async fn main() {
    let app = Router::new()
        .route("/ok", get(|| async { "ok" }))
        .route("/bad", get(|| async { StatusCode::BAD_REQUEST }))
        .route("/missing", get(|| async { StatusCode::NOT_FOUND }))
        .route("/error", get(|| async { StatusCode::INTERNAL_SERVER_ERROR }))
        .route("/cpu", get(|| async { cpu_work() }))
        .route("/slow", get(|| async {
            tokio::time::sleep(Duration::from_millis(150)).await;
            "ok"
        }))
        .fallback(|| async { (StatusCode::NOT_FOUND, "demo fallback") });
    let app = axum_metrics::instrument(app, Arc::new(metrics::Metrics::new()), app_status);
    let address = std::env::var("SPIKE_ADDR").unwrap_or_else(|_| "127.0.0.1:3300".into());
    let listener = tokio::net::TcpListener::bind(address).await.unwrap();
    axum::serve(listener, app).await.unwrap();
}


// A bounded CPU-heavy request for the dashboard demonstration.
fn cpu_work() -> &'static str {
    let started = std::time::Instant::now();
    while started.elapsed() < Duration::from_millis(30) {
        std::hint::spin_loop();
    }
    "ok"
}
