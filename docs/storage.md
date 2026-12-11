# Storage and schema direction

StatLite persists its monitoring history in SQLite. The storage contract favors
a small runtime footprint, inspectable data, and explicit evolution over a
general-purpose abstraction or migration system.

## Schema versioning

StatLite uses SQLite `PRAGMA user_version` to record the schema version. The
current schema version is **4**, and `currentSchemaVersion` in Go is the source
of truth for the version understood by the application.

Version 0 identifies databases created before explicit schema versioning.
StatLite recognizes the known version 1 schema in those databases and migrates
it directly to version 2. Version 1 databases follow the same migration.
The migration adds nullable target and app-run type and poll source columns;
existing rows keep unknown provenance as `NULL`.

The version 2 to version 3 migration adds nullable `polls.process_start_time`.
Snapshots use the observed poll timestamp when available and fall back to
`app_runs.process_start_time`. Existing poll rows retain `NULL` in the new
column.

The version 3 to version 4 migration builds a covering index on
`polls(target_id, app_run_id, started_at)` for long-range dashboard reads.
SQLite builds the index during store startup. Larger history databases need
additional disk space during the build and for the resulting index. StatLite
checks for a compatible index when opening schema v4.

Older StatLite binaries reject schema v4. To roll back to a version that
supports schema v3, restore a pre-upgrade backup. The restored database
contains history up to the time of that backup.

There is intentionally no general migration framework. The explicit version 1
to version 2 transition validates the known legacy schema and relationships
before changing it. Each migration commits its own transaction, so a failed
later transition leaves the database at the last completed version.
Unsupported or inconsistent databases fail to open.

## Timestamp storage

Chronological timestamps are stored as human-readable SQLite `TEXT`. New
sortable values use an implicit-UTC representation with no timezone suffix and
only the fractional digits needed, for example:

```text
2026-08-28T18:06:20
2026-08-28T18:06:20.1
2026-08-28T18:06:20.123456789
```

The missing timezone suffix does not mean local time. Timestamp values without
an offset in StatLite's SQLite storage are always UTC. Omitting the suffix lets
variable-width fractional seconds remain chronologically sortable as plain
SQLite text.

Legacy rows may contain RFC3339 or RFC3339Nano values ending in `Z`. Reads
remain compatible with both the legacy and implicit-UTC representations, and
existing rows are not migrated. Mixed old and new values within the same second
can therefore have historical ordering or range-boundary edge cases. StatLite
knowingly accepts those cases instead of normalizing queries or rewriting data.
See [Deprecations and compatibility](deprecations.md#timestamp-text-ending-in-z)
for how this legacy data support is tracked.

Timestamps used as logical identity may retain their established representation
to preserve equality with existing rows. In particular,
`app_runs.process_start_time` continues to use its legacy RFC3339Nano UTC
representation. The poll-level process start timestamp uses the same format.

## Future direction

The current text representation is a pragmatic choice, not necessarily the
permanent database model. If StatLite later needs stronger schema evolution,
larger datasets, more sophisticated querying, or a general migration, it may be
appropriate to store timestamps as Unix milliseconds or microseconds in SQLite
`INTEGER` columns.

Any such conversion should be an explicit future schema migration. StatLite
should not incrementally mix integer and text representations in the same
storage contract.
