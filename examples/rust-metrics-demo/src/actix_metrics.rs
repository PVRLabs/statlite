use crate::metrics::{Metrics, PATH};
use actix_web::{
    Error, HttpResponse,
    body::MessageBody,
    dev::{ServiceRequest, ServiceResponse},
    http::Method,
    middleware::Next,
    web,
};
use std::time::Instant;

pub fn endpoint(status: fn() -> &'static str) -> actix_web::Resource {
    web::resource(PATH).route(web::get().to(move |metrics: web::Data<Metrics>| async move {
        HttpResponse::Ok().json(metrics.snapshot("actix-web", status()))
    }))
}

pub async fn record(
    metrics: web::Data<Metrics>,
    request: ServiceRequest,
    next: Next<impl MessageBody>,
) -> Result<ServiceResponse<impl MessageBody>, Error> {
    if request.method() == Method::GET && request.path() == PATH {
        return next.call(request).await;
    }
    let start = Instant::now();
    let result = next.call(request).await;
    let status = match &result {
        Ok(response) => response.status(),
        Err(error) => error.as_response_error().status_code(),
    };
    metrics.record(status.as_u16(), start.elapsed());
    result
}
