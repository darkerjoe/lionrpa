// +----------------------------------------------------------------------
// | LionRPA Web Channel
// +----------------------------------------------------------------------
// | Copyright (c) 2026 darkerjoe
// +----------------------------------------------------------------------
// | Licensed ( MIT )
// +----------------------------------------------------------------------
// | Description: web/integration_test
// +----------------------------------------------------------------------
package web

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/darkerjoe/liongo-modules/browser"
	"github.com/darkerjoe/lionrpa/channel"
)

func findBrowser() string {
	if p := os.Getenv("LIONGO_BROWSER_PATH"); p != "" {
		return p
	}
	candidates := []string{
		"/usr/bin/google-chrome",
		"/usr/bin/google-chrome-stable",
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
		filepath.Join("C:\\Program Files\\Google\\Chrome\\Application\\chrome.exe"),
		filepath.Join("C:\\Program Files (x86)\\Google\\Chrome\\Application\\chrome.exe"),
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
	}
	for _, path := range candidates {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	for _, name := range []string{"google-chrome", "google-chrome-stable", "chromium", "chromium-browser"} {
		if path, err := exec.LookPath(name); err == nil {
			return path
		}
	}
	return ""
}

func TestBrowserIntegration(t *testing.T) {
	if testing.Short() {
		t.Skip("browser integration test skipped in short mode")
	}
	executable := findBrowser()
	if executable == "" {
		t.Skip("Chrome/Chromium not installed; set LIONGO_BROWSER_PATH to run browser integration")
	}
	html := `<!doctype html><html><body>
<input id="q"><button id="go" onclick="document.getElementById('out').textContent=document.getElementById('q').value">go</button>
<div id="out"></div><div id="shadow-host"></div>
<script>
const host = document.getElementById('shadow-host');
const root = host.attachShadow({mode: 'open'});
root.innerHTML = '<input id="inner">';
</script></body></html>`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(html))
	}))
	defer server.Close()

	manager, err := browser.NewManager(browser.ManagerOptions{
		ExecutablePath:      executable,
		AutoDownloadBrowser: false,
		UserDataRoot:        t.TempDir(),
		Headless:            true,
		NoSandbox:           true,
		MaxWorkers:          1,
		IdleTimeout:         30 * time.Second,
		HealthCheckInterval: 30 * time.Second,
		PagePoolSize:        2,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	t.Cleanup(func() {
		if err := manager.Close(); err != nil {
			t.Logf("manager.Close: %v", err)
		}
	})
	channelAdapter, err := New(manager, Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	session, err := channelAdapter.Open(ctx, channel.OpenOptions{Target: server.URL})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() {
		if err := session.Close(); err != nil {
			t.Fatalf("Close: %v", err)
		}
	}()

	if _, err := session.Execute(ctx, channel.Action{Name: ActionFill, Params: json.RawMessage(`{"selector":"#q","value":"hello"}`)}); err != nil {
		t.Fatalf("fill: %v", err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: ActionClick, Params: json.RawMessage(`{"selector":"#go"}`)}); err != nil {
		t.Fatalf("click: %v", err)
	}
	obs, err := session.Execute(ctx, channel.Action{Name: ActionEval, Params: json.RawMessage(`{"expression":"document.getElementById('out').textContent"}`)})
	if err != nil {
		t.Fatalf("eval: %v", err)
	}
	var got string
	if err := json.Unmarshal(obs.Data, &got); err != nil || got != "hello" {
		t.Fatalf("eval result = %s, err=%v", obs.Data, err)
	}
	htmlObs, err := session.Observe(ctx, channel.Query{Name: QueryHTML})
	if err != nil {
		t.Fatalf("html: %v", err)
	}
	var gotHTML string
	if err := json.Unmarshal(htmlObs.Data, &gotHTML); err != nil || !strings.Contains(gotHTML, `id="out"`) {
		t.Fatalf("html observation invalid: %s err=%v", htmlObs.Data, err)
	}
	if _, err := session.Execute(ctx, channel.Action{Name: ActionFill, Params: json.RawMessage(`{"selector":"#inner","value":"shadowed","shadow":"#shadow-host"}`)}); err != nil {
		t.Fatalf("shadow fill: %v", err)
	}
	shadowObs, err := session.Execute(ctx, channel.Action{Name: ActionEval, Params: json.RawMessage(`{"expression":"this.querySelector('#inner').value","shadow":"#shadow-host"}`)})
	if err != nil {
		t.Fatalf("shadow eval: %v", err)
	}
	var shadowValue string
	if err := json.Unmarshal(shadowObs.Data, &shadowValue); err != nil || shadowValue != "shadowed" {
		t.Fatalf("shadow eval result = %s, err=%v", shadowObs.Data, err)
	}
	screenshotObs, err := session.Observe(ctx, channel.Query{Name: QueryScreenshot})
	if err != nil {
		t.Fatalf("screenshot: %v", err)
	}
	if len(screenshotObs.Evidence) != 1 || screenshotObs.Evidence[0].MediaType != "image/png" || !strings.HasPrefix(screenshotObs.Evidence[0].URI, "data:image/png;base64,") {
		t.Fatalf("screenshot evidence invalid: %#v", screenshotObs.Evidence)
	}
	urlObs, err := session.Observe(ctx, channel.Query{Name: QueryURL})
	if err != nil {
		t.Fatalf("url: %v", err)
	}
	var gotURL string
	if err := json.Unmarshal(urlObs.Data, &gotURL); err != nil || !strings.HasPrefix(gotURL, server.URL) {
		t.Fatalf("url observation = %s err=%v (runtime=%s)", urlObs.Data, err, runtime.GOOS)
	}
}

func testBrowserManager(t *testing.T, executable string) *browser.Manager {
	t.Helper()
	manager, err := browser.NewManager(browser.ManagerOptions{
		ExecutablePath:      executable,
		AutoDownloadBrowser: false,
		UserDataRoot:        t.TempDir(),
		Headless:            true,
		NoSandbox:           true,
		MaxWorkers:          1,
		IdleTimeout:         30 * time.Second,
		HealthCheckInterval: 30 * time.Second,
		PagePoolSize:        2,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	return manager
}

func TestBrowserIntegrationRejectsInvalidProfile(t *testing.T) {
	if testing.Short() {
		t.Skip("browser integration test skipped in short mode")
	}
	executable := findBrowser()
	if executable == "" {
		t.Skip("Chrome/Chromium not installed; set LIONGO_BROWSER_PATH to run browser integration")
	}
	manager := testBrowserManager(t, executable)
	t.Cleanup(func() { _ = manager.Close() })
	channelAdapter, err := New(manager, Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := channelAdapter.Open(ctx, channel.OpenOptions{Profile: "../invalid"}); err == nil {
		t.Fatal("Open with invalid profile succeeded")
	}
}

func TestBrowserIntegrationReportsClosedManager(t *testing.T) {
	if testing.Short() {
		t.Skip("browser integration test skipped in short mode")
	}
	executable := findBrowser()
	if executable == "" {
		t.Skip("Chrome/Chromium not installed; set LIONGO_BROWSER_PATH to run browser integration")
	}
	manager := testBrowserManager(t, executable)
	channelAdapter, err := New(manager, Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if err := manager.Close(); err != nil {
		t.Fatalf("manager.Close: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if _, err := channelAdapter.Open(ctx, channel.OpenOptions{}); err == nil {
		t.Fatal("Open after manager close succeeded")
	}
}
