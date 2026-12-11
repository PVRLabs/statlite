# StatLite disk space requirements

StatLite stores monitoring history in a local SQLite database. Disk usage
depends primarily on the number of targets, polling interval, retention period,
and which metrics each target exposes. Application traffic volume has little
direct effect because each poll stores metric snapshots.

With the default 30-second polling interval and 90-day retention, monitoring
five applications requires roughly **1.2 GiB** of database storage.

## Estimated database size

| Targets | 30 days, 30s polling | 90 days, 30s polling | 90 days, 60s polling |
| ---: | ---: | ---: | ---: |
| 1 | 80 MiB | 240 MiB | 120 MiB |
| 3 | 240 MiB | 700 MiB | 350 MiB |
| 5 | 400 MiB | 1.2 GiB | 600 MiB |
| 10 | 800 MiB | 2.3 GiB | 1.2 GiB |

Use these approximate estimates for planning. Actual database sizes vary with
metric coverage and collection results.

## Measurement basis

A six-month stress-test database contained five monitored targets,
approximately 2.6 million polls, and 31.6 million metric samples. With the
indexes used for historical dashboard queries, the database occupied about
2.3 GiB. That works out to roughly 2.6 MiB per target per day at 30-second
polling. The table extrapolates from that measurement.

## Disk space planning

- Allow extra space for SQLite sidecar files, including WAL files when WAL is
  enabled, and for database maintenance and schema upgrades.
- Increasing the polling interval from 30 to 60 seconds approximately halves
  database growth.
- Shorter retention reduces stored history. SQLite can reuse space freed by
  retention cleanup while the database file remains the same size.
- For five applications on a small VPS, start with around **2 GiB** for
  StatLite data and allow additional headroom for backups and other workloads.
