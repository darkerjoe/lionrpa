# Consumer Integration

LionRPA is a reusable capability for other projects, not a dayushijie-specific
module. dayushijie is the first consumer; other projects should consume the
same core, channels and workflow packs.

## Intended integration

```text
consumer project
  -> LionRPA public API (later: HTTP/task API; now: Go SDK)
  -> LionRPA core/engine
  -> independent channels (Web/Desktop/APP)
  -> platform workflows (for example wechat.videos.publish)
```

Consumer-specific business rules and roles stay in the consumer:

```text
dayushijie owns:
  merchant/leader/talent business roles, product/catalog/material, points,
  publish tasks as business records, data entitlement and business audit.

LionRPA owns:
  generic workflow execution, channels/sessions, task scheduling/retries,
  human intervention, credential references, evidence and execution audit.
```

The current library is intentionally not tied to dayushijie tables or roles.
The exact queue/credential/human/audit split between LionRPA and a consumer is
still a design decision (see `G0-O14` in dayushijie docs).

## Workflow packs

Platform workflows live in the separate `lionrpa-workflows` repository and
must not import consumer business packages. A consumer selects a workflow by
name and supplies business input through the public contract.

First expected consumer use cases are:

```text
wechat.videos.publish  (from wechat-channels.publish)
wechat.videos.crawl
```

These are placeholders until the Web channel adapter and core runtime are
implemented.
