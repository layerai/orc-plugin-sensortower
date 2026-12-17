// Package e2e runs the plugin inside orc against a fake of Sensor Tower's API:
// orc init, then orc feed update, then reads the snapshots orc pinned.
package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

const token = "st_e2e/+token"

// fakeSensorTower serves the endpoints the tests read. Like Sensor Tower, it
// takes the token only as the auth_token query parameter.
type fakeSensorTower struct {
	mu       sync.Mutex
	server   *httptest.Server
	requests []*http.Request
	failWith int
}

func newFake(t *testing.T) *fakeSensorTower {
	f := &fakeSensorTower{}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /v1/ios/ad_intel/creatives/top", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"count": 2, "pages": 1, "ad_units": []any{
			map[string]any{
				"id": "5f2a01", "app_id": 1482155847, "network": "TikTok", "ad_type": "video",
				"app_info":  map[string]any{"name": "Royal Match", "publisher_name": "Dream Games"},
				"creatives": []any{map[string]any{"id": "c1", "creative_url": "https://x.example/c1.mp4", "video_duration": 15}},
			},
			map[string]any{
				"id": "77b1c2", "app_id": 553834731, "network": "TikTok", "ad_type": "video",
				"app_info":  map[string]any{"name": "Candy Crush Saga", "publisher_name": "King"},
				"creatives": []any{},
			},
		}})
	})
	mux.HandleFunc("GET /v1/ios/ranking", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"ranking": []any{1482155847, 553834731}})
	})

	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r)
		fail := f.failWith
		f.mu.Unlock()

		switch {
		case r.URL.Query().Get("auth_token") != token:
			writeJSON(w, 401, map[string]any{"errors": []any{map[string]any{"title": "Invalid authentication token"}}})
		case fail != 0:
			writeJSON(w, fail, map[string]any{"errors": []any{map[string]any{"title": "Invalid country"}}})
		default:
			mux.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(f.server.Close)

	return f
}

func (f *fakeSensorTower) fail(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failWith = status
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// ---- Project ----

func repoRoot() string {
	_, file, _, _ := runtime.Caller(0)
	return filepath.Join(filepath.Dir(file), "..")
}

func write(t *testing.T, root, rel, content string) {
	t.Helper()

	path := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// orc runs orc, pinned in go.mod as a tool, and returns its output and error.
func orc(t *testing.T, args ...string) (string, error) {
	t.Helper()

	cmd := exec.Command("go", append([]string{"tool", "orc"}, args...)...)
	cmd.Dir = repoRoot()
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()

	return out.String(), err
}

func mustOrc(t *testing.T, args ...string) string {
	t.Helper()

	out, err := orc(t, args...)
	if err != nil {
		t.Fatalf("orc %s: %v\n%s", strings.Join(args, " "), err, out)
	}

	return out
}

func project(t *testing.T, f *fakeSensorTower) string {
	t.Helper()

	t.Setenv("ORC_CACHE_DIR", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("ORC_CREDENTIAL_SENSORTOWER", token)

	root := t.TempDir()
	cmd := exec.Command("go", "build", "-tags", "orctest", "-buildmode=c-shared", "-o", filepath.Join(root, "sensortower.wasm"), ".")
	cmd.Dir = repoRoot()
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("building the plugin: %v\n%s", err, out)
	}

	write(t, root, "project.yaml", `version: orc/v1
kind: Project
name: sensortower-e2e
plugins:
  sensortower: { path: sensortower.wasm, config: { base_url: "`+f.server.URL+`" } }
routes:
  feeds:
    "sensortower://": sensortower
locales: [en]
`)
	write(t, root, "feeds.yaml", `version: orc/v1
kind: Feed
name: top_creatives
source: sensortower://ios/ad_intel/creatives/top?category=6014&country=US&network=TikTok&period=weekly&date=7d
use: inspiration
on_change: pin
---
version: orc/v1
kind: Feed
name: chart
source: sensortower://ios/ranking?category=6014&chart_type=topfreeapplications&country=US&date=today
use: facts
on_change: pin
`)

	return root
}

type lockFile struct {
	Feeds map[string]struct {
		Data json.RawMessage `json:"data"`
	} `json:"feeds"`
	Plugins map[string]struct {
		Permissions struct {
			Credentials []map[string]string `json:"credentials"`
		} `json:"permissions"`
	} `json:"plugins"`
}

func readLock(t *testing.T, root string) lockFile {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(root, "orc.lock"))
	if err != nil {
		t.Fatal(err)
	}
	var l lockFile
	if err := json.Unmarshal(data, &l); err != nil {
		t.Fatalf("orc.lock: %v\n%s", err, data)
	}

	return l
}

// ---- Tests ----

func TestFeedsFromSensorTower(t *testing.T) {
	f := newFake(t)
	root := project(t, f)

	out := mustOrc(t, "init", "--yes", root)
	if !strings.Contains(out, "use credential sensortower") || !strings.Contains(out, "query parameter auth_token") {
		t.Errorf("init does not say how the token is sent:\n%s", out)
	}

	mustOrc(t, "feed", "update", "-C", root)

	l := readLock(t, root)
	if creds := l.Plugins["sensortower"].Permissions.Credentials; len(creds) != 1 || creds[0]["query"] != "auth_token" {
		t.Errorf("approved credentials = %v", creds)
	}

	var creatives []map[string]any
	if err := json.Unmarshal(l.Feeds["top_creatives"].Data, &creatives); err != nil {
		t.Fatalf("top_creatives snapshot: %v\n%s", err, l.Feeds["top_creatives"].Data)
	}
	if len(creatives) != 2 || creatives[0]["id"] != "5f2a01" || creatives[0]["rank"] != 1.0 || creatives[1]["network"] != "TikTok" {
		t.Errorf("top_creatives = %v", creatives)
	}

	var chart []map[string]any
	if err := json.Unmarshal(l.Feeds["chart"].Data, &chart); err != nil || len(chart) != 2 || chart[0]["id"] != "1482155847" || chart[1]["rank"] != 2.0 {
		t.Errorf("chart = %s, %v", l.Feeds["chart"].Data, err)
	}

	// The requests carried the token as a parameter only, with relative
	// dates resolved, and the lock never holds it.
	week := time.Now().UTC().AddDate(0, 0, -7).Format(time.DateOnly)
	f.mu.Lock()
	for _, r := range f.requests {
		if r.Header.Get("Authorization") != "" {
			t.Errorf("%s carried an Authorization header", r.URL.Path)
		}
		if r.URL.Path == "/v1/ios/ad_intel/creatives/top" && r.URL.Query().Get("date") != week {
			t.Errorf("date = %q, want %s", r.URL.Query().Get("date"), week)
		}
	}
	f.mu.Unlock()
	lock, _ := os.ReadFile(filepath.Join(root, "orc.lock"))
	if bytes.Contains(lock, []byte("st_e2e")) {
		t.Error("orc.lock holds the token")
	}
}

func TestSensorTowerErrors(t *testing.T) {
	f := newFake(t)
	root := project(t, f)
	mustOrc(t, "init", "--yes", root)
	mustOrc(t, "feed", "update", "-C", root)
	before := readLock(t, root).Feeds["top_creatives"].Data

	// A feed that cannot be read keeps its snapshot, and orc says why.
	f.fail(422)
	out, _ := orc(t, "feed", "update", "-C", root, "top_creatives")
	if !strings.Contains(out, "Invalid country") {
		t.Errorf("feed update against a 422:\n%s", out)
	}
	if after := readLock(t, root).Feeds["top_creatives"].Data; !bytes.Equal(before, after) {
		t.Error("a failed update replaced the snapshot")
	}

	// A wrong token is reported without the token in it.
	f.fail(0)
	t.Setenv("ORC_CREDENTIAL_SENSORTOWER", "st_wrong")
	out, _ = orc(t, "feed", "update", "-C", root, "chart")
	if !strings.Contains(out, "ORC_CREDENTIAL_SENSORTOWER") || strings.Contains(out, "st_wrong") {
		t.Errorf("feed update with a wrong token:\n%s", out)
	}
}
