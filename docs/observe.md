# Observe

- **Metrics:** `/metrics` (Prometheus; `SHEVEK_METRICS_TOKEN` to protect it) and
  `/api/v2/metrics/`, AWX's.
- **Traces:** OpenTelemetry, with `OTEL_EXPORTER_OTLP_ENDPOINT`.
- **Event streams and rules:** their metrics and traces are in
  [Metrics and traces](event-rules.md#metrics-and-traces).
- **Logs:** JSON on stderr (`SHEVEK_LOG_FORMAT=json`), and AWX's external logging to
  logstash, Splunk, Loggly, Sumo Logic or any HTTPS, TCP or UDP receiver (Settings, Logging).
- **Instance health:** the Instances page, `shevek list-instances`, and
  `/api/v2/instances/N/health_check/`.
