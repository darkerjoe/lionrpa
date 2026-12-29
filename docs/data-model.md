# Data Model Baseline

## Current in-memory contracts

```text
Channel       descriptor + open
Session       leased channel execution context
Action/Query  channel-specific command/observation
Observation   JSON data + evidence references
Workflow      name/version/description/maturity/risk/input schema/run
Result        status + JSON output + human request
Registry      explicit workflow name lookup
Human         request/response contract
```

## Planned durable objects

The following are product requirements, not implemented tables yet:

```text
WorkflowDefinition  name/version/risk/maturity/input schema/contract
Run                 workflow id, input/output/status, actor, timestamps
Step/Task           order, state, attempts, errors, human waits
ChannelConnection   channel kind/name/adapter version/capability/health
SessionLease        channel/account/profile/device, owner, expiry
HumanTask           kind/prompt, requested_by, status, response, expiry
EvidenceRef         artifact reference, media type, source session, retention
AuditEvent          actor, action, target, outcome, source, immutable record
```

## Rules

- IDs are opaque to consumers; internal database IDs must not leak.
- Timestamps are stored and transferred in UTC.
- Raw credentials/cookies/QR codes are never stored in these core records;
  adapters/runtimes hold references to controlled secrets.
- Evidence may be large: store and authorize it separately, keep only references
  in the task/run record.
- No design decision on database/queue is frozen yet.
