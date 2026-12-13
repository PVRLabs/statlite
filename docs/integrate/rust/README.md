# Integrate Rust applications with StatLite

| Framework | Integration guides | Runnable Metrics v1 example |
| --- | --- | --- |
| Axum | [Native Prometheus target](../../targets/axum.md) · [Metrics v1](axum.md) | [Rust demo](../../../examples/rust-metrics-demo/) |
| Actix Web | [Native Prometheus target](../../targets/actix.md) · [Metrics v1](actix-web.md) | [Rust demo](../../../examples/rust-metrics-demo/) |

For StatLite-only deployments, start with Metrics v1. The recipes use copyable
middleware to expose a JSON endpoint with HTTP metrics and application status
for a single process. On Linux with readable procfs, they also report process
CPU and resident memory (RSS).

See the [integration index](../README.md) for other integrations.
