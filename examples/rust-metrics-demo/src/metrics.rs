use serde_json::{Value, json};
use std::{sync::Mutex, time::Duration};

#[cfg(target_os = "linux")]
#[path = "linux_process.rs"]
mod linux_process;

pub const PATH: &str = "/statlite/metrics";

#[derive(Clone, Copy, Default)]
struct Totals {
    requests: u64,
    not_found: u64,
    client_errors: u64,
    server_errors: u64,
    duration: Duration,
}

pub struct Metrics {
    started_at: String,
    totals: Mutex<Totals>,
    #[cfg(target_os = "linux")]
    process: Mutex<linux_process::ProcessMetrics>,
}

impl Metrics {
    pub fn new() -> Self {
        Self {
            started_at: time::OffsetDateTime::now_utc()
                .format(&time::format_description::well_known::Rfc3339)
                .expect("current UTC time is representable as RFC 3339"),
            totals: Mutex::default(),
            #[cfg(target_os = "linux")]
            process: Mutex::new(linux_process::ProcessMetrics::new()),
        }
    }

    pub fn record(&self, status: u16, duration: Duration) {
        let mut totals = self.totals.lock().unwrap();
        totals.requests += 1;
        totals.not_found += u64::from(status == 404);
        totals.client_errors += u64::from((400..500).contains(&status));
        totals.server_errors += u64::from((500..600).contains(&status));
        totals.duration += duration;
    }

    pub fn snapshot(&self, integration: &str, status: &str) -> Value {
        let totals = *self.totals.lock().unwrap();
        let metrics = json!({
            "requests_total": totals.requests,
            "responses_404_total": totals.not_found,
            "responses_4xx_total": totals.client_errors,
            "responses_5xx_total": totals.server_errors,
            "request_duration_seconds_total": totals.duration.as_secs_f64(),
        });
        #[cfg(target_os = "linux")]
        let metrics = {
            let mut metrics = metrics;
            let (cpu, rss) = self.process.lock().unwrap().sample();
            if let Some(cores) = cpu {
                metrics["process_cpu_usage"] = json!(cores);
            }
            if let Some(bytes) = rss {
                metrics["runtime_heap_used_bytes"] = json!(bytes);
            }
            metrics
        };
        json!({
            "schema": "statlite-metrics/v1",
            "integration": integration,
            "status": status,
            "started_at": self.started_at,
            "metrics": metrics,
        })
    }
}
