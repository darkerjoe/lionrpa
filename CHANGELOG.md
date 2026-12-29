# Changelog

## Unreleased

- Added negative/cancellation tests for fake channels and coverage for human,
  workflow registry and engine error paths.
- Documented team baseline: usage, config, compatibility, data changes,
  permissions, data model, security and consumer integration.
- Added dependency-boundary and static-security checks to CI.

## 0.1.0 - 2026-12-30

- Initialized LionRPA as an independent cross-channel RPA core.
- Added channel-neutral Channel/Session/Action/Query/Observation SPI.
- Added human intervention request/handler layer.
- Added workflow contract, metadata, and explicit registry.
- Added minimal engine with session lifecycle cleanup.
- Added deterministic fake Web/Desktop/APP channels and cross-channel tests.
