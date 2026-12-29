# Public Go API

The current v0.x API is a set of Go packages:

```text
github.com/darkerjoe/lionrpa/channel
github.com/darkerjoe/lionrpa/human
github.com/darkerjoe/lionrpa/workflow
github.com/darkerjoe/lionrpa/engine
```

Stability:

- v0.x may change with a minor bump and ADR when a public contract changes;
- v1 requires a frozen public API and compatibility policy;
- consumers should depend on tagged releases, not local paths;
- channel adapters and workflow packs must use these public packages, never
  unexported internals.

The API is intentionally channel-neutral. Browser/desktop/mobile capabilities
belong in adapter packages and are exposed through `channel` contracts.
