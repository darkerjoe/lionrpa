# Configuration

## Current milestone

The core library has no configuration file, environment variables, network
listeners or secrets. All dependencies are supplied explicitly through
`engine.Options` (channels, workflows, human handler).

| Item | Required | Default | Notes |
| :--- | :---: | :--- | :--- |
| `Channels` | yes for real runs | none | explicit channel registry |
| `Workflows` | yes for real runs | none | explicit workflow registry |
| `Human` | no | `human.Unavailable()` | supply a real handler when human steps exist |
| `GOWORK` | no | off in CI | tests must not depend on a local `go.work` |

There are no CLI flags, config files, database URLs, Redis URLs, API keys or
profile paths in this milestone. No example contains a real secret.

## Future runtime

API/worker/agent configuration, database/queue settings and secret sources will
be documented when those components exist. Production configuration must use
environment variables or a secret manager and must never commit credentials.
