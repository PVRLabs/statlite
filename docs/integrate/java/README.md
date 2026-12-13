# Integrate Java applications with StatLite

Java applications can implement [StatLite Metrics v1](../../statlite-metrics-v1.md)
directly. Use your own instrumentation or adapt metrics from a library such as
Micrometer, then expose a JSON endpoint for StatLite to poll with
`type: statlite-metrics`.

| Approach | Integration guide |
| --- | --- |
| Javalin with Micrometer | [Javalin Metrics v1 recipe](javalin.md) |
| CoilBase framework | [CoilBase monitoring guide](https://github.com/PVRLabs/coilbase/blob/main/docs/statlite-monitoring.md) |

The Javalin recipe runs outside StatLite's integration CI. A
[runnable Javalin example](https://github.com/PVRLabs/experiments/tree/main/statlite/javalin-micrometer)
is available in PVRLabs/experiments.

CoilBase provides a reusable Metrics v1 helper and opt-in monitoring for
applications built with its Avaje Jex integration.

For Spring Boot, Quarkus, and Micronaut, see the
[native Java targets](../../integrations.md#java). See the
[integration index](../README.md) for other languages.
