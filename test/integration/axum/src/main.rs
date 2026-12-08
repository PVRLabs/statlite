use axum::{Router, extract::Path, http::StatusCode, routing::get};
use axum_prometheus::{EndpointLabel, PrometheusMetricLayerBuilder};

#[tokio::main]
async fn main() {
    let (layer, handle) = PrometheusMetricLayerBuilder::new()
        .with_ignore_pattern("/metrics")
        .with_endpoint_label_type(EndpointLabel::MatchedPathWithFallbackFn(
            |_| "__unmatched__".into(),
        ))
        .with_default_metrics()
        .build_pair();
    let app = Router::new()
        .route("/item/{id}", get(item))
        .route("/metrics", get(move || std::future::ready(handle.render())))
        .layer(layer);
    let listener = tokio::net::TcpListener::bind("127.0.0.1:18094").await.unwrap();
    axum::serve(listener, app).await.unwrap();
}

async fn item(Path(id): Path<u64>) -> StatusCode {
    if id == 0 {
        StatusCode::INTERNAL_SERVER_ERROR
    } else {
        StatusCode::OK
    }
}
