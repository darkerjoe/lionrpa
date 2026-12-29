# ADR-0001: Core uses channel-neutral SPI

- Status: Accepted
- Date: 2026-12-30

## Context

LionRPA must automate Web browsers, desktop applications, and mobile apps. The
existing `browser` module is a Web-specific runtime with a browser-specific
Workflow SPI. Coupling the RPA core to browser would make later desktop/mobile
channels require core changes.

## Decision

The RPA core defines its own channel-neutral `channel` SPI (`Channel`, `Session`,
`Action`, `Query`, `Observation`). Platform or device-specific implementations
live in independent adapters. `browser` remains a Web runtime and is used by a
future Web Channel adapter; the core never imports browser, desktop, or mobile
packages.

Workflows are separate platform/product/action packages and use the RPA
contracts, not channel-internal types.

## Consequences

- Core can be tested with fake Web/Desktop/APP channels.
- Adding a channel requires a new adapter, not core changes.
- Browser-specific features stay in the Web adapter and are not exposed as core
  types.
- Some browser concepts (leases, health, checkpoints, human requests) will be
  reimplemented or wrapped at the RPA layer rather than imported directly.
- Remote desktop/mobile agents can implement the same SPI later.
