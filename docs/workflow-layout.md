# Workflow Layout

Workflow packs use `platform/product/action` directories. A platform keeps its
own Go module; each product and action is a package inside that module.

## Naming

```text
platform ID:   wechat, xiaohongshu
product ID:    videos (视频号), moments (朋友圈), shop (微信小店)
action:        publish, crawl
```

We use `videos` for 微信视频号, `moments` for 朋友圈. We do **not** call the
second level `channel`, because `channel` is reserved for the execution
transport (Web/Desktop/APP). The platform-specific `channel` SPI boundary is
independent of business product names.

## Example

```text
rpa-workflows/
├─ wechat/
│  ├─ go.mod
│  ├─ videos/
│  │  ├─ publish/
│  │  └─ crawl/
│  ├─ moments/
│  │  ├─ publish/
│  │  └─ crawl/
│  ├─ shop/
│  └─ internal/platform/
└─ xiaohongshu/
   ├─ go.mod
   └─ internal/platform/
```

A leaf package contains the workflow implementation, input schema, metadata
(name/version/risk/maturity/capabilities), tests, and README. Workflow packages
depend on the RPA SDK/channel SPI, never on browser internals or on specific
channel adapter types.
