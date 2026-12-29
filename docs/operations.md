# Operations Guide

## Current milestone

The repository currently provides only Go libraries and test support. There is
no long-running service to monitor or operate.

## Future runtime requirements

When the API/worker/agent processes are added, operations must define:

- `/health` and `/ready` endpoints;
- structured logs and correlation/request IDs;
- task/run queue metrics, failures, retries, human waits and active sessions;
- channel adapter health, version, concurrent sessions and rate limits;
- alerts for queue backlog, repeated failures, lost agents and expired sessions;
- credential/profile rotation, revocation and audit retention;
- backup/restore for task state and evidence references;
- emergency stop for a channel, account, workflow or the whole runtime.

## Failure handling

```text
No silent fallback that changes a workflow's meaning.
Channel/session failures must return errors with context and be classified.
Human-required states must not be reported as success.
No stealth, CAPTCHA bypass, or unauthorized access-control bypass.
```

These are requirements for the next milestone; they are not implemented in the
current core library.
