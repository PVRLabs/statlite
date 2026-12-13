# Integrate Java applications with StatLite

For Spring Boot, Quarkus, and Micronaut, use the
[native Java targets](../../integrations.md#java) to collect existing framework
metrics.

Other Java applications can implement [StatLite Metrics v1](../../statlite-metrics-v1.md)
directly using their own instrumentation or an existing metrics library such as
Micrometer.

## Javalin

Follow the [Javalin Metrics v1 recipe](javalin.md) to expose metrics from
Micrometer. See also the [official Javalin tutorial](https://javalin.io/tutorials/javalin-statlite).

A runnable example is available in
[PVRLabs/experiments](https://github.com/PVRLabs/experiments/tree/main/statlite/javalin-micrometer).
This recipe is outside StatLite's integration CI.

## CoilBase

Applications built with CoilBase's Avaje Jex integration can enable built-in
StatLite monitoring without writing custom instrumentation or metrics adapters.

See the [CoilBase monitoring guide](https://github.com/PVRLabs/coilbase/blob/main/docs/statlite-monitoring.md).

See the [integration index](../README.md) for other languages.
