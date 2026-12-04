#[path = "../actix_metrics.rs"]
mod actix_metrics;
#[path = "../metrics.rs"]
mod metrics;

use actix_web::{App, HttpResponse, HttpServer, middleware::from_fn, web};
use std::time::Duration;

fn app_status() -> &'static str {
    "UP"
}

#[actix_web::main]
async fn main() -> std::io::Result<()> {
    let metrics = web::Data::new(metrics::Metrics::new());
    let address = std::env::var("SPIKE_ADDR").unwrap_or_else(|_| "127.0.0.1:3300".into());
    HttpServer::new(move || {
        App::new()
            .app_data(metrics.clone())
            .wrap(from_fn(actix_metrics::record))
            .service(actix_metrics::endpoint(app_status))
            .route("/ok", web::get().to(|| async { "ok" }))
            .route("/bad", web::get().to(|| async { HttpResponse::BadRequest().finish() }))
            .route("/missing", web::get().to(|| async { HttpResponse::NotFound().finish() }))
            .route("/error", web::get().to(|| async { HttpResponse::InternalServerError().finish() }))
            .route("/cpu", web::get().to(|| async { cpu_work() }))
            .route("/slow", web::get().to(|| async {
                actix_web::rt::time::sleep(Duration::from_millis(150)).await;
                "ok"
            }))
            .default_service(web::to(|| async {
                HttpResponse::NotFound().body("demo fallback")
            }))
    })
    .workers(2)
    .bind(address)?
    .run()
    .await
}


// A bounded CPU-heavy request for the dashboard demonstration.
fn cpu_work() -> &'static str {
    let started = std::time::Instant::now();
    while started.elapsed() < Duration::from_millis(30) {
        std::hint::spin_loop();
    }
    "ok"
}
