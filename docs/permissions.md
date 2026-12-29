# Permission and Boundary Baseline

## Current scope

The core is a library and has no network API or user/ tenant authentication.
Consumers are responsible for their own request authentication, business roles
and data authorization.

## Boundaries

```text
Consumer project:
  authenticates and authorizes its own users/staff;
  decides which workflow may run for which business object;
  retains business roles, account mapping and business data.

LionRPA (future service):
  authenticates its API clients;
  authorizes workflow/channel/credential access per consumer/tenant;
  enforces per-channel, per-account/device and per-session isolation;
  records execution audit and exposes evidence only to authorized callers.

Channel adapters:
  receive scoped credentials/session hints through controlled interfaces;
  must not use one account/profile/device for another tenant.
```

## Immediate rules

- No real user identity or tenant model is implemented in the current core.
- Channel session owners must be traceable to a run and a consumer.
- A human task must identify the requesting run, channel/session and actor.
- Do not log credentials, cookies, QR codes, verification codes or raw Profiles.
- Endpoint authentication/authorization, tenant isolation and audit retention are
  required before any public RPA service endpoint is exposed.
