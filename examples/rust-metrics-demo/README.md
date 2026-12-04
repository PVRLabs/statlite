# Rust Metrics v1 demos

Run one demo from this directory with Rust 1.93.0:

```sh
cargo run --locked --release --features axum-demo --bin axum
cargo run --locked --release --features actix-demo --bin actix
```

Each demo listens on `127.0.0.1:3300`. To run both together, set
`SPIKE_ADDR=127.0.0.1:3301` on one command and use its own StatLite target.

```sh
curl -i http://127.0.0.1:3300/slow
curl -i http://127.0.0.1:3300/unmatched
curl -fsS http://127.0.0.1:3300/statlite/metrics
statlite inspect http://127.0.0.1:3300/statlite/metrics
```

Copy `src/metrics.rs`, `src/linux_process.rs`, and the appropriate framework module into
your application. The [Axum guide](../../docs/integrate/rust/axum.md) and
[Actix Web guide](../../docs/integrate/rust/actix-web.md) show registration and
StatLite configuration.
