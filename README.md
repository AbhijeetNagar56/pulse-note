# PulseNote

A lightweight notes and incident tracking web application written in Go (`net/http` + embedded `html/template`), built as an end-to-end cloud-native and DevOps reference project.

## Features

- **Notes & Incident Board:** Create, toggle incident status, and delete notes via a server-rendered UI.
- **Health & Readiness Probes:** `/healthz` and `/readyz` endpoints for container and Kubernetes lifecycle checks.
- **Prometheus Telemetry:** Exposes custom request counters, latency histograms, and active note/incident gauges at `/metrics`.
- **Minimal Container Image:** Multi-stage `scratch` Docker build running as a non-root user.