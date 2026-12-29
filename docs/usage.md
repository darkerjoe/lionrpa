# Usage Guide

## Current use

LionRPA core is a Go library. A consumer registers channels and workflows
explicitly, then calls `engine.Run` with a workflow name and JSON input.

```go
eng, err := engine.New(engine.Options{
    Channels: []channel.Channel{myWebChannel, myDesktopChannel},
    Workflows: []workflow.Workflow{myWorkflow},
    Human: myHumanHandler, // optional; human.Unavailable() is used when nil
})
if err != nil {
    // handle configuration error
}
result, err := eng.Run(ctx, "wechat.videos.publish", json.RawMessage(`{...}`))
```

A workflow opens channels through `workflow.Environment`:

```go
web, err := env.Open(ctx, "web", channel.OpenOptions{
    Target: "https://example.test",
    Profile: "account-a",
})
if err != nil {
    return workflow.Result{Status: workflow.StatusFailed}, err
}
// The engine closes opened sessions when Run returns.
obs, err := web.Observe(ctx, channel.Query{Name: "state"})
```

## Implemented packages

```text
channel      Channel/Session/Action/Query/Observation SPI
human        human.Request, human.Response, human.Handler
workflow     Workflow contract and Registry
engine       Options, New, Run
channeltest  fake channels for tests and examples
```

## Compatibility

See [compatibility.md](compatibility.md). At this milestone there is no HTTP
API, persistence, task queue or real browser/desktop/mobile adapter.
