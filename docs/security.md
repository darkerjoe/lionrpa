# Security Model

## Current scope

The core library currently provides channel-neutral contracts, human requests,
a workflow registry and a minimal runner. It does not store credentials,
authenticate requests, or expose network services.

## Boundaries

```text
Core:
  does not own user identity, tenant accounts, passwords or tokens;
  does not embed browser/desktop/mobile secrets;
  passes human requests but does not choose or store credential values.

Channel adapters:
  are responsible for their own session/profile/device access;
  must respect explicit authorization and platform rules;
  must not log secrets, cookies, QR codes, verification codes or raw profiles.

Workflows:
  are trusted code, declare risk/capabilities, and must not bypass platform
  access controls or CAPTCHA.
```

## Future requirements

A future RPA service must add authentication/authorization at its API boundary,
secret storage/rotation, per-tenant isolation, audit retention, evidence access
control, and an emergency-disable policy. Those are not yet implemented.

## Secrets in development

No real API keys, credentials, profiles, cookies, QR codes or verification
codes may be committed. Tests must use deterministic fakes only.
