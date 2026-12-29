# Test Guide

## Prerequisites

- Go 1.26.0
- No external services or secrets are required for the core tests.

## Commands

```powershell
cd C:\ws-lionrpa
$env:GOWORK = "off"
gofmt -l .
go vet ./...
go build ./...
go test ./... -count=1
go test ./... -count=1 -race
```

## What is covered

```text
engine:   cross-channel workflow across fake desktop/app/web channels;
          session cleanup, unknown channel, human handler, duplicate channel,
          unknown workflow.
workflow: registry lookup, duplicate and invalid metadata.
```

## Not covered yet

- persistent task queue, leases, retries and crash recovery;
- real browser/desktop/mobile adapters;
- credential/evidence/audit persistence;
- API/worker agents.
