use actix_web::{App, HttpResponse, HttpServer, web};
use actix_web_prom::PrometheusMetricsBuilder;
use std::sync::atomic::{AtomicUsize, Ordering};

#[actix_web::main]
async fn main() -> std::io::Result<()> {
    let metrics = PrometheusMetricsBuilder::new("actix")
        .endpoint("/metrics")
        .exclude("/metrics")
        .mask_unmatched_patterns("__unmatched__")
        .build()
        .unwrap();

    let workers = AtomicUsize::new(0);
    let workers = std::sync::Arc::new(workers);
    HttpServer::new(move || {
        let worker = workers.fetch_add(1, Ordering::Relaxed);
        App::new()
            .wrap(metrics.clone())
            .route("/item/{id}", web::get().to(move |id: web::Path<u64>| async move {
                let mut response = if *id == 0 {
                    HttpResponse::InternalServerError()
                } else {
                    HttpResponse::Ok()
                };
                response.body(worker.to_string())
            }))
    })
    .workers(2)
    .bind("127.0.0.1:18094")?
    .run()
    .await
}
