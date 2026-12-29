# Deployment Guide

## Current milestone

LionRPA is currently a Go library for the core/Channel SPI. There is no
production server, database, or worker process yet. Deployment in this
milestone means building the module and embedding it in a consumer or a later
LionRPA runtime.

```powershell
cd C:\ws-lionrpa
$env:GOWORK = "off"
go build ./...
go test ./... -count=1
```

## Planned runtime (not implemented)

The future product will add:

```text
cmd/rpa-api       control-plane API
cmd/rpa-worker    task runner / scheduler
cmd/rpa-agent     local desktop/mobile agent (later)
```

The target deployment remains undecided. The architectural constraints are:

- API/worker should be deployable as Go binaries or containers;
- channel adapters can run in-process or as remote agents;
- credentials and browser/mobile profiles must stay in controlled storage;
- no `go.work` or local module paths in production builds;
- every release must have a tag, CHANGELOG entry, tests, and rollback notes.

No production deployment claims are made at the current milestone.
