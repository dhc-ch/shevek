# Observe

- **Metrics:** `/metrics`, for Prometheus, and `/api/v2/metrics/`, AWX's, for superusers and
  system auditors. `/metrics` answers 403 until you set `SHEVEK_METRICS_TOKEN`; Prometheus then
  sends that value as its bearer token (`authorization.credentials`).
- **Traces:** OpenTelemetry, with `OTEL_EXPORTER_OTLP_ENDPOINT`.
- **Event streams and rules:** their metrics and traces are in
  [Metrics and traces](event-rules.md#metrics-and-traces).
- **Logs:** JSON on stderr (`SHEVEK_LOG_FORMAT=json`), and AWX's external logging to
  logstash, Splunk, Loggly, Sumo Logic or any HTTPS, TCP or UDP receiver (Settings, Logging).
- **Instance health:** the Instances page, `shevek list-instances`, and
  `/api/v2/instances/N/health_check/`.

## External logging

External logging is set under Settings → Logging, as in AWX (`LOG_AGGREGATOR_*`): service logs,
activity stream entries, job events and gathered facts go to logstash, Splunk, Loggly, Sumo Logic
or any HTTPS/HTTP, TCP or UDP receiver, as JSON. Activity stream entries, job events and facts are
INFO messages, so they need `LOG_AGGREGATOR_LEVEL` at INFO.
