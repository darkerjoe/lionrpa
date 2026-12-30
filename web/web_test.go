// +----------------------------------------------------------------------
// | LionRPA Web Channel
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: web/web_test
// +----------------------------------------------------------------------
package web

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/darkerjoe/liongo-modules/browser"
	browserworkflow "github.com/darkerjoe/liongo-modules/browser/workflow"
	"github.com/darkerjoe/lionrpa/channel"
)

type fakeBackend struct {
	page    *fakePage
	profile string
	opens   int
	err     error
}

func (b *fakeBackend) Open(_ context.Context, profile string) (page, error) {
	b.opens++
	b.profile = profile
	if b.err != nil {
		return nil, b.err
	}
	if b.page == nil {
		b.page = &fakePage{}
	}
	return b.page, nil
}

type call struct {
	selector string
	value    string
}

type waitCall struct {
	selector string
	timeout  time.Duration
}

type evalCall struct {
	expression string
	args       []any
}

type uploadCall struct {
	selector string
	files    []string
}

type fakePage struct {
	navigated []string
	clicks    []string
	fills     []call
	types     []call
	presses   []call
	waits     []waitCall
	evals     []evalCall
	uploads   []uploadCall

	cookies      []browserworkflow.Cookie
	cookieURL    []string
	setCookies   []browserworkflow.Cookie
	cookiesErr   error
	setCookieErr error

	url  string
	html string

	shadows       []string
	shadowPage    *fakePage
	shadowErr     error
	screenshot    []byte
	screenshotErr error
	htmlErr       error

	navigateErr error
	clickErr    error
	fillErr     error
	typeErr     error
	pressErr    error
	waitErr     error
	evalErr     error
	evalResult  any
	uploadErr   error
	closeErr    error

	closed     bool
	closeCalls int
}

func (p *fakePage) Navigate(_ context.Context, url string) error {
	if p.navigateErr != nil {
		return p.navigateErr
	}
	p.navigated = append(p.navigated, url)
	return nil
}

func (p *fakePage) Click(_ context.Context, selector string) error {
	if p.clickErr != nil {
		return p.clickErr
	}
	p.clicks = append(p.clicks, selector)
	return nil
}

func (p *fakePage) Fill(_ context.Context, selector, value string) error {
	if p.fillErr != nil {
		return p.fillErr
	}
	p.fills = append(p.fills, call{selector: selector, value: value})
	return nil
}

func (p *fakePage) Type(_ context.Context, selector, text string) error {
	if p.typeErr != nil {
		return p.typeErr
	}
	p.types = append(p.types, call{selector: selector, value: text})
	return nil
}

func (p *fakePage) Press(_ context.Context, selector, key string) error {
	if p.pressErr != nil {
		return p.pressErr
	}
	p.presses = append(p.presses, call{selector: selector, value: key})
	return nil
}

func (p *fakePage) WaitVisible(_ context.Context, selector string, timeout time.Duration) error {
	if p.waitErr != nil {
		return p.waitErr
	}
	p.waits = append(p.waits, waitCall{selector: selector, timeout: timeout})
	return nil
}

func (p *fakePage) Eval(_ context.Context, expression string, args ...any) (any, error) {
	if p.evalErr != nil {
		return nil, p.evalErr
	}
	p.evals = append(p.evals, evalCall{expression: expression, args: args})
	return p.evalResult, nil
}

func (p *fakePage) Upload(_ context.Context, selector string, files []string) error {
	if p.uploadErr != nil {
		return p.uploadErr
	}
	p.uploads = append(p.uploads, uploadCall{selector: selector, files: files})
	return nil
}

func (p *fakePage) Cookies(_ context.Context, urls []string) ([]browserworkflow.Cookie, error) {
	if p.cookiesErr != nil {
		return nil, p.cookiesErr
	}
	p.cookieURL = append([]string(nil), urls...)
	return append([]browserworkflow.Cookie(nil), p.cookies...), nil
}

func (p *fakePage) SetCookies(_ context.Context, cookies []browserworkflow.Cookie) error {
	if p.setCookieErr != nil {
		return p.setCookieErr
	}
	p.setCookies = append([]browserworkflow.Cookie(nil), cookies...)
	return nil
}

func (p *fakePage) URL() string { return p.url }

func (p *fakePage) Shadow(_ context.Context, selector string) (region, error) {
	p.shadows = append(p.shadows, selector)
	if p.shadowErr != nil {
		return nil, p.shadowErr
	}
	if p.shadowPage != nil {
		return p.shadowPage, nil
	}
	return p, nil
}

func (p *fakePage) Screenshot(context.Context) ([]byte, error) {
	if p.screenshotErr != nil {
		return nil, p.screenshotErr
	}
	return p.screenshot, nil
}

func (p *fakePage) HTML(context.Context) (string, error) {
	if p.htmlErr != nil {
		return "", p.htmlErr
	}
	return p.html, nil
}

func (p *fakePage) Close() error {
	p.closeCalls++
	if p.closeErr != nil {
		return p.closeErr
	}
	p.closed = true
	return nil
}

func testChannel(t *testing.T, b backend) *Channel {
	t.Helper()
	c, err := newChannel(b, Options{})
	if err != nil {
		t.Fatalf("newChannel: %v", err)
	}
	return c
}

func TestChannelDefaults(t *testing.T) {
	if _, err := New(nil, Options{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("New(nil) error = %v", err)
	}
	if _, err := newChannel(nil, Options{}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("newChannel(nil) error = %v", err)
	}

	managerChannel, err := New(&browser.Manager{}, Options{})
	if err != nil {
		t.Fatalf("New manager channel: %v", err)
	}
	desc := managerChannel.Descriptor()
	if desc.Name != DefaultName || desc.Kind != channel.KindWeb || len(desc.Capabilities) == 0 {
		t.Fatalf("descriptor = %#v", desc)
	}
	desc.Capabilities[0] = "mutated"
	if managerChannel.Descriptor().Capabilities[0] == "mutated" {
		t.Fatal("descriptor capabilities were not copied")
	}

	custom := testChannel(t, &fakeBackend{})
	custom.descriptor.Name = "web-publish"
	customDesc := custom.Descriptor()
	if customDesc.Name != "web-publish" {
		t.Fatalf("custom name = %q", customDesc.Name)
	}
}

func TestOpenNavigatesAndCloses(t *testing.T) {
	backend := &fakeBackend{page: &fakePage{}}
	c := testChannel(t, backend)
	session, err := c.Open(context.Background(), channel.OpenOptions{Profile: "profile-a", Target: "https://example.test"})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if backend.profile != "profile-a" {
		t.Fatalf("profile = %q", backend.profile)
	}
	if len(backend.page.navigated) != 1 || backend.page.navigated[0] != "https://example.test" {
		t.Fatalf("navigations = %#v", backend.page.navigated)
	}
	if session.ID() == "" {
		t.Fatal("session ID is empty")
	}
	if err := session.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := session.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if !backend.page.closed || backend.page.closeCalls != 1 {
		t.Fatalf("page closed=%v closeCalls=%d", backend.page.closed, backend.page.closeCalls)
	}
	if _, err := session.Execute(context.Background(), channel.Action{Name: ActionClick, Params: json.RawMessage(`{"selector":"a"}`)}); !errors.Is(err, channel.ErrSessionClosed) {
		t.Fatalf("Execute after close error = %v", err)
	}
}

func TestOpenWithoutTargetAndErrors(t *testing.T) {
	backend := &fakeBackend{page: &fakePage{}}
	c := testChannel(t, backend)
	session, err := c.Open(context.Background(), channel.OpenOptions{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(backend.page.navigated) != 0 {
		t.Fatalf("unexpected navigation: %#v", backend.page.navigated)
	}
	_ = session.Close()

	backend.page = &fakePage{navigateErr: errors.New("navigation failed")}
	if _, err := c.Open(context.Background(), channel.OpenOptions{Target: "https://bad.test"}); err == nil {
		t.Fatal("Open with failing navigation succeeded")
	}
	if !backend.page.closed {
		t.Fatal("failed navigation did not close the page")
	}

	backend2 := &fakeBackend{err: errors.New("backend failed")}
	c2 := testChannel(t, backend2)
	if _, err := c2.Open(context.Background(), channel.OpenOptions{}); err == nil {
		t.Fatal("Open with failing backend succeeded")
	}
}

func TestActionsMapToBrowserPage(t *testing.T) {
	backend := &fakeBackend{page: &fakePage{evalResult: map[string]any{"ok": true}, html: "<html>ok</html>", url: "https://page.test"}}
	c := testChannel(t, backend)
	session, err := c.Open(context.Background(), channel.OpenOptions{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	ctx := context.Background()

	if _, err := session.Execute(ctx, channel.Action{Name: ActionNavigate, Params: json.RawMessage(`{"url":"https://next.test"}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: ActionClick, Params: json.RawMessage(`{"selector":"#submit"}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: ActionFill, Params: json.RawMessage(`{"selector":"#title","value":"hello"}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: ActionType, Params: json.RawMessage(`{"selector":"#body","text":"world"}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: ActionPress, Params: json.RawMessage(`{"selector":"#title","key":"Enter"}`)}); err != nil {
		t.Fatal(err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: ActionWaitVisible, Params: json.RawMessage(`{"selector":".done","timeout":"5s"}`)}); err != nil {
		t.Fatal(err)
	}
	obs, err := session.Execute(ctx, channel.Action{Name: ActionEval, Params: json.RawMessage(`{"expression":"return 1","args":[1,"two"]}`)})
	if err != nil {
		t.Fatal(err)
	}
	var evalResult map[string]any
	if err := json.Unmarshal(obs.Data, &evalResult); err != nil || evalResult["ok"] != true {
		t.Fatalf("eval observation = %s, err=%v", obs.Data, err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: ActionUpload, Params: json.RawMessage(`{"selector":"#file","files":["a.txt"]}`)}); err != nil {
		t.Fatal(err)
	}
	backend.page.cookies = []browserworkflow.Cookie{{Name: "sid", Value: "sensitive-cookie-value"}}
	cookieObs, err := session.Execute(ctx, channel.Action{
		Name:   ActionPersistCookies,
		Params: json.RawMessage(`{"urls":["https://page.test"],"ttl":"24h"}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(cookieObs.Data), "sensitive-cookie-value") {
		t.Fatalf("persist-cookies observation leaked cookie data: %s", cookieObs.Data)
	}
	if len(backend.page.setCookies) != 1 || backend.page.setCookies[0].Name != "sid" ||
		backend.page.setCookies[0].Value != "sensitive-cookie-value" ||
		backend.page.setCookies[0].Expires.Before(time.Now().Add(23*time.Hour)) {
		t.Fatalf("set cookies = %#v", backend.page.setCookies)
	}
	if len(backend.page.cookieURL) != 1 || backend.page.cookieURL[0] != "https://page.test" {
		t.Fatalf("cookie urls = %#v", backend.page.cookieURL)
	}

	p := backend.page
	if len(p.navigated) != 1 || p.clicks[0] != "#submit" || p.fills[0].value != "hello" || p.types[0].value != "world" {
		t.Fatalf("action calls not recorded: %#v", p)
	}
	if p.waits[0].timeout != 5*time.Second || p.presses[0].value != "Enter" {
		t.Fatalf("wait/press = %#v %#v", p.waits, p.presses)
	}
	if len(p.evals[0].args) != 2 || len(p.uploads[0].files) != 1 {
		t.Fatalf("eval/upload = %#v %#v", p.evals, p.uploads)
	}

	urlObs, err := session.Observe(ctx, channel.Query{Name: QueryURL})
	if err != nil {
		t.Fatal(err)
	}
	var gotURL string
	if err := json.Unmarshal(urlObs.Data, &gotURL); err != nil || gotURL != "https://page.test" {
		t.Fatalf("url observation = %s, err=%v", urlObs.Data, err)
	}
	htmlObs, err := session.Observe(ctx, channel.Query{Name: QueryHTML})
	if err != nil {
		t.Fatal(err)
	}
	var gotHTML string
	if err := json.Unmarshal(htmlObs.Data, &gotHTML); err != nil || gotHTML != "<html>ok</html>" {
		t.Fatalf("html observation = %s, err=%v", htmlObs.Data, err)
	}
}

func TestInvalidActionsAndQueries(t *testing.T) {
	backend := &fakeBackend{page: &fakePage{}}
	c := testChannel(t, backend)
	session, err := c.Open(context.Background(), channel.OpenOptions{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	ctx := context.Background()

	if _, err := session.Execute(ctx, channel.Action{Name: "unknown"}); !errors.Is(err, channel.ErrInvalidAction) || !errors.Is(err, ErrUnsupportedAction) {
		t.Fatalf("unknown action error = %v", err)
	}
	if _, err := session.Observe(ctx, channel.Query{Name: "unknown"}); !errors.Is(err, channel.ErrInvalidAction) {
		t.Fatalf("unknown query error = %v", err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: ActionNavigate, Params: json.RawMessage(`{broken`)}); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("invalid params error = %v", err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: ActionNavigate}); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("missing url error = %v", err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: ActionClick, Params: json.RawMessage(`{}`)}); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("missing selector error = %v", err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: ActionUpload, Params: json.RawMessage(`{"selector":"#file"}`)}); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("missing files error = %v", err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: ActionWaitVisible, Params: json.RawMessage(`{"selector":"#x","timeout":"bad"}`)}); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("invalid timeout error = %v", err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: ActionWaitVisible, Params: json.RawMessage(`{"selector":"#x","timeout":"-1s"}`)}); !errors.Is(err, ErrInvalidParams) {
		t.Fatalf("negative timeout error = %v", err)
	}
	if _, err := session.Observe(ctx, channel.Query{Name: QueryURL}); err != nil {
		t.Fatalf("URL query: %v", err)
	}
}

func TestCloseErrorIsRetained(t *testing.T) {
	page := &fakePage{closeErr: errors.New("close failed")}
	backend := &fakeBackend{page: page}
	c := testChannel(t, backend)
	session, err := c.Open(context.Background(), channel.OpenOptions{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := session.Close(); err == nil {
		t.Fatal("Close succeeded, want error")
	}
	if err := session.Close(); err == nil {
		t.Fatal("second Close succeeded, want retained error")
	}
	if page.closeCalls != 1 {
		t.Fatalf("close calls = %d", page.closeCalls)
	}
}

func TestPageActionErrorsAreReturned(t *testing.T) {
	boom := errors.New("boom")
	ctx := context.Background()
	cases := []struct {
		name   string
		page   *fakePage
		action channel.Action
	}{
		{name: "navigate", page: &fakePage{navigateErr: boom}, action: channel.Action{Name: ActionNavigate, Params: json.RawMessage(`{"url":"https://x.test"}`)}},
		{name: "click", page: &fakePage{clickErr: boom}, action: channel.Action{Name: ActionClick, Params: json.RawMessage(`{"selector":"#x"}`)}},
		{name: "fill", page: &fakePage{fillErr: boom}, action: channel.Action{Name: ActionFill, Params: json.RawMessage(`{"selector":"#x","value":"v"}`)}},
		{name: "type", page: &fakePage{typeErr: boom}, action: channel.Action{Name: ActionType, Params: json.RawMessage(`{"selector":"#x","text":"v"}`)}},
		{name: "press", page: &fakePage{pressErr: boom}, action: channel.Action{Name: ActionPress, Params: json.RawMessage(`{"selector":"#x","key":"Enter"}`)}},
		{name: "wait", page: &fakePage{waitErr: boom}, action: channel.Action{Name: ActionWaitVisible, Params: json.RawMessage(`{"selector":"#x"}`)}},
		{name: "eval", page: &fakePage{evalErr: boom}, action: channel.Action{Name: ActionEval, Params: json.RawMessage(`{"expression":"1"}`)}},
		{name: "upload", page: &fakePage{uploadErr: boom}, action: channel.Action{Name: ActionUpload, Params: json.RawMessage(`{"selector":"#x","files":["a"]}`)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := testChannel(t, &fakeBackend{page: tc.page})
			session, err := c.Open(ctx, channel.OpenOptions{})
			if err != nil {
				t.Fatalf("Open: %v", err)
			}
			if _, err := session.Execute(ctx, tc.action); !errors.Is(err, boom) {
				t.Fatalf("Execute error = %v, want boom", err)
			}
			_ = session.Close()
		})
	}
}

func TestShadowScopeAndScreenshot(t *testing.T) {
	inner := &fakePage{}
	page := &fakePage{shadowPage: inner, screenshot: []byte("png-bytes")}
	c := testChannel(t, &fakeBackend{page: page})
	session, err := c.Open(context.Background(), channel.OpenOptions{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	ctx := context.Background()
	if _, err := session.Execute(ctx, channel.Action{Name: ActionClick, Params: json.RawMessage(`{"selector":"#inside","shadow":"wujie-app"}`)}); err != nil {
		t.Fatalf("shadow click: %v", err)
	}
	if len(page.shadows) != 1 || page.shadows[0] != "wujie-app" {
		t.Fatalf("shadow selectors = %#v", page.shadows)
	}
	if len(inner.clicks) != 1 || inner.clicks[0] != "#inside" {
		t.Fatalf("inner clicks = %#v", inner.clicks)
	}
	if len(page.clicks) != 0 {
		t.Fatalf("page clicks = %#v", page.clicks)
	}
	obs, err := session.Observe(ctx, channel.Query{Name: QueryScreenshot})
	if err != nil {
		t.Fatalf("screenshot: %v", err)
	}
	if len(obs.Evidence) != 1 || obs.Evidence[0].MediaType != "image/png" || !strings.HasPrefix(obs.Evidence[0].URI, "data:image/png;base64,") {
		t.Fatalf("screenshot evidence = %#v", obs.Evidence)
	}
	encoded := strings.TrimPrefix(obs.Evidence[0].URI, "data:image/png;base64,")
	decoded, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || string(decoded) != "png-bytes" {
		t.Fatalf("decoded screenshot = %q, err=%v", decoded, err)
	}
	_ = session.Close()
}

func TestShadowAndScreenshotErrorsAreReturned(t *testing.T) {
	boom := errors.New("boom")
	page := &fakePage{shadowErr: boom, screenshotErr: boom}
	c := testChannel(t, &fakeBackend{page: page})
	session, err := c.Open(context.Background(), channel.OpenOptions{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	ctx := context.Background()
	if _, err := session.Execute(ctx, channel.Action{Name: ActionClick, Params: json.RawMessage(`{"selector":"#x","shadow":"host"}`)}); !errors.Is(err, boom) {
		t.Fatalf("shadow error = %v", err)
	}
	if _, err := session.Observe(ctx, channel.Query{Name: QueryScreenshot}); !errors.Is(err, boom) {
		t.Fatalf("screenshot error = %v", err)
	}
	_ = session.Close()
}

func TestBrowserPageCloseWithNoLease(t *testing.T) {
	p := &browserPage{}
	if err := p.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := p.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
}

func TestPageQueryAndEncodingErrorsAreReturned(t *testing.T) {
	boom := errors.New("boom")
	backend := &fakeBackend{page: &fakePage{htmlErr: boom}}
	c := testChannel(t, backend)
	session, err := c.Open(context.Background(), channel.OpenOptions{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := session.Observe(context.Background(), channel.Query{Name: QueryHTML}); !errors.Is(err, boom) {
		t.Fatalf("HTML error = %v, want boom", err)
	}
	_ = session.Close()

	backend = &fakeBackend{page: &fakePage{evalResult: func() {}}}
	c = testChannel(t, backend)
	session, err = c.Open(context.Background(), channel.OpenOptions{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if _, err := session.Execute(context.Background(), channel.Action{Name: ActionEval, Params: json.RawMessage(`{"expression":"1"}`)}); err == nil {
		t.Fatal("eval encoding error was not returned")
	}
	_ = session.Close()
}
