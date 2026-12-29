# Public Go API

The current v0.x API is a set of Go packages:

```text
github.com/darkerjoe/lionrpa/channel
github.com/darkerjoe/lionrpa/human
github.com/darkerjoe/lionrpa/workflow
github.com/darkerjoe/lionrpa/engine
```

## Interface list

| Contract | Inputs | Outputs / errors | Auth / idempotency |
| :--- | :--- | :--- | :--- |
| `channel.Channel.Descriptor` | none | `channel.Descriptor` | none |
| `channel.Channel.Open` | ctx, `channel.OpenOptions` | `channel.Session`, error | adapter-owned; not idempotent by default |
| `channel.Session.Execute` | ctx, `channel.Action` | `channel.Observation`, error | adapter-owned |
| `channel.Session.Observe` | ctx, `channel.Query` | `channel.Observation`, error | read-only |
| `channel.Session.Close` | none | error | idempotent |
| `workflow.Workflow.Run` | ctx, environment, JSON input | `workflow.Result`, error | trusted local code |
| `workflow.Registry.Register` | workflow | error | duplicate name rejected |
| `workflow.Registry.Lookup` | name | workflow, error | read-only |
| `engine.New` | channels/workflows/human | engine, error | explicit assembly |
| `engine.Run` | ctx, workflow name, JSON input | result, error | one run; sessions closed on return |
| `human.Handler.Request` | ctx, `human.Request` | `human.Response`, error | external handler owned |

## Errors

```text
channel.ErrInvalidChannel
channel.ErrChannelNotFound
channel.ErrSessionClosed
channel.ErrInvalidAction
human.ErrUnavailable
workflow.ErrInvalidWorkflow
workflow.ErrWorkflowExists
workflow.ErrWorkflowNotFound
engine.ErrInvalidEngine
engine.ErrChannelExists
```

Errors are matched with `errors.Is`. Channel-specific action errors are
returned by adapters and should wrap their own sentinel errors.

## Stability

- v0.x may change with a minor bump and ADR when a public contract changes;
- v1 requires a frozen public API and compatibility policy;
- consumers should depend on tagged releases, not local paths;
- channel adapters and workflow packs must use these public packages, never
  unexported internals.

The API is intentionally channel-neutral. Browser/desktop/mobile capabilities
belong in adapter packages and are exposed through `channel` contracts.
