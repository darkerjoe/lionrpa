# Compatibility Matrix

| Object | Version / constraint |
| :--- | :--- |
| LionRPA core | `v0.1.0` (v0.x API may change with ADR and minor bump) |
| Go minimum | 1.26 |
| Module path | `github.com/darkerjoe/lionrpa` |
| Liongo framework | not yet a core dependency; runtime integration is later |
| Channel adapters | independent modules; Web adapter uses Liongo browser when implemented |
| Workflow packs | `github.com/darkerjoe/lionrpa` public contracts; platform modules in `lionrpa-workflows` |
| Database/queue | not selected for this milestone |
| Browser/desktop/mobile execution | not implemented; fake channels only |

Target OS for Web channel validation: Linux x86_64 + Chrome stable, using a
Docker Linux container. Windows remains a development environment.
