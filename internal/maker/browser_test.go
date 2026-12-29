package maker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestViewInARealBrowser shows hostile pages in an installed browser and counts
// what reaches a server on this computer. It runs only on request:
//
//	MAKE_BROWSER=/usr/bin/chromium go test -run RealBrowser -v ./internal/maker
//
// MAKE_BROWSER_NEEDS names folders outside of /usr that the browser needs.
func TestViewInARealBrowser(t *testing.T) {
	browser := os.Getenv("MAKE_BROWSER")
	if browser == "" {
		t.Skip("MAKE_BROWSER is not set")
	}
	needBox(t)
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer srv.Close()
	hostile := strings.ReplaceAll(hostileText, "https://somewhere-else.invalid/", srv.URL+"/") +
		`<style>@import url(` + srv.URL + `/css)</style><iframe src="` + srv.URL + `/frame"></iframe><link rel=stylesheet href="` + srv.URL + `/link">` +
		`<form action="` + srv.URL + `/form"><button>x</button></form><script>document.forms[0].submit()</script>`
	d := reviewsIOwe()
	page, err := d.View.render([]map[string]string{{"project": hostile, "summary": hostile}}, "")
	if err != nil {
		t.Fatal(err)
	}
	// The same HTML without being made harmless, once with the page's rule.
	raw := "<!DOCTYPE html><html><head><title>x</title></head><body>" + hostile + "</body></html>"
	ruled := strings.Replace(raw, "<head>", `<head><meta http-equiv="Content-Security-Policy" content="`+viewPolicy+`">`, 1)
	for _, c := range []struct {
		name, page    string
		inBox, leaves bool
	}{
		{"nothing protects it", raw, false, true},
		{"only the rule", ruled, false, false},
		{"only the box", raw, true, false},
		{"a view, without the box", string(page), false, false},
		{"a view as it is opened", string(page), true, false},
	} {
		hits.Store(0)
		at := filepath.Join(t.TempDir(), "page.html")
		if err := os.WriteFile(at, []byte(c.page), 0o644); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		args := []string{"--headless", "--no-sandbox", "--virtual-time-budget=2000", "--dump-dom", "--disable-gpu", "--no-first-run"}
		var cmd *exec.Cmd
		if c.inBox {
			boxedCmd, err := viewBox(browser, append(args, "--user-data-dir=/box/profile", "file:///run/view/page.html"), at, strings.Fields(os.Getenv("MAKE_BROWSER_NEEDS"))...)
			if err != nil {
				t.Fatal(err)
			}
			cmd = exec.CommandContext(ctx, boxedCmd.Path, boxedCmd.Args[1:]...)
			cmd.Env = boxedCmd.Env
		} else {
			cmd = exec.CommandContext(ctx, browser, append(args, "--user-data-dir="+t.TempDir(), "file://"+at)...)
		}
		cmd.WaitDelay = time.Second
		out, err := cmd.Output()
		cancel()
		shown := strings.Contains(string(out), "somewhere") || strings.Contains(string(out), "127.0.0.1")
		if err != nil || !shown && !c.leaves { // Without protection it leaves the page at once.
			t.Errorf("%s: the browser showed nothing (%v): %s", c.name, err, out)
		}
		if got := hits.Load() > 0; got != c.leaves {
			t.Errorf("%s: %d requests arrived", c.name, hits.Load())
		}
		t.Logf("%s: %d requests arrived, %d bytes shown", c.name, hits.Load(), len(out))
	}
}
