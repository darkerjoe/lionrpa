# LionRPA Architecture

## 1. Product boundary

LionRPA is a cross-channel automation platform. A workflow can open and coordinate
sessions on Web, Desktop, and Mobile APP execution channels. Platform business
flows (for example, 微信视频号 publish/crawl) are separate workflow packs.

```text
engine ──> workflow ──> channel ──> adapter (browser/desktop/mobile)
   │           │            │
   └──────> human <────────┘
```

## 2. Core packages

| Package | Responsibility | Dependency rule |
| :--- | :--- | :--- |
| `channel` | Channel/Session/Action/Query/Observation SPI | standard library only |
| `human` | Human intervention request/handler | standard library only |
| `workflow` | Workflow contract, metadata, registry | `channel`, `human` |
| `engine` | Run orchestration and session lifecycle | `workflow`, `channel`, `human` |
| `channeltest` | Deterministic fake channels for tests | `channel` |

The core never imports a concrete browser, desktop, mobile, or platform adapter.
A new channel or platform flow must not change the core.

## 3. Channel SPI

A channel declares its `Kind` (web, desktop, app) and capabilities, then opens
sessions. A session executes opaque channel-specific actions and queries. The
core transports JSON input/output and evidence references, but does not interpret
platform-specific action names.

Future Web/Desktop/APP adapters implement the same SPI. Desktop and mobile
adapters can run as remote agents rather than in the core process.

## 4. Current milestone

This repository currently provides the core contract, minimal runner, human
request layer, and fake Web/Desktop/APP channels used to prove cross-channel
execution. Browser integration and real desktop/mobile adapters are later
milestones.

## 5. Planned layers

```text
RPA controls: workflow definitions, tasks/runs, queue, scheduling, retries,
              compensation, human tasks, credentials, evidence, audit,
              policy, observability
Channels:     independent Web/Desktop/APP adapters
Workflows:    platform/product/action packs, separate from core
```

See `C:\doc-workspace\lionrpa\ARCHITECTURE.md` and the workflow layout document
for the product-level design.
