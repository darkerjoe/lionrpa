# Data Changes

## Current milestone

There is no database, schema, migration, backfill or stored data in the core
library. Nothing needs migrating for v0.1.x.

## Future rules

When persistence is introduced:

- migrations must be versioned with up/down scripts and tested `up -> down -> up`;
- a release must document migration order, backup, compatibility window and
  rollback;
- task/run/session/human/evidence/audit records must use explicit tenant/run
  ownership and retention rules;
- secrets/cookies/QR codes/raw Profiles must not be stored in core tables;
- backfills must be idempotent and resumable.

See [data-model.md](data-model.md) for the planned durable objects.
