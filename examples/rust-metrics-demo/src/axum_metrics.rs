use crate::metrics::{Metrics, PATH};
use axum::{
    Json, Router,
    extract::{Request, State},
    middleware::{self, Next},
    response::Response,
    routing::get,
};
use std::{sync::Arc, time::Instant};

pub fn instrument(app: Router, metrics: Arc<Metrics>, status: fn() -> &'static str) -> Router {
    let scrape_metrics = metrics.clone();
    app.layer(middleware::from_fn_with_state(metrics, record))
        .route(
            PATH,
            get(move || {
                let metrics = scrape_metrics.clone();
                async move { Json(metrics.snapshot("axum", status())) }
            }),
        )
}

async fn record(State(metrics): State<Arc<Metrics>>, request: Request, next: Next) -> Response {
    let start = Instant::now();
    let response = next.run(request).await;
    metrics.record(response.status().as_u16(), start.elapsed());
    response
}
