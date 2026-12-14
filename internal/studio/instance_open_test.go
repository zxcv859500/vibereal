package studioapp

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstanceOpenHandoffQueuesProjectForRunningStudio(t *testing.T) {
	dataDir := t.TempDir()
	server, err := startInstanceOpenServer(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()

	project := filepath.Join(t.TempDir(), "Door & Key.vibereal")
	if err := forwardProjectOpen(dataDir, project); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-server.requests:
		if got != project {
			t.Fatalf("forwarded path %q, want %q", got, project)
		}
	default:
		t.Fatal("running instance did not receive the open request")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "instance.json")); err != nil {
		t.Fatalf("instance handoff metadata was not published: %v", err)
	}
}

func TestInstanceOpenWaitsForStartupAndInitialProject(t *testing.T) {
	for _, test := range []struct {
		name, initialPath string
		ready, loading    bool
		want              bool
	}{
		{name: "before UI ready", initialPath: "", ready: false, loading: false, want: false},
		{name: "initial file not opened", initialPath: "startup.vibereal", ready: true, loading: false, want: false},
		{name: "default project loading", initialPath: "", ready: true, loading: true, want: false},
		{name: "editor ready", initialPath: "", ready: true, loading: false, want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := canEnableInstanceOpen(test.ready, test.initialPath, test.loading); got != test.want {
				t.Fatalf("canEnableInstanceOpen(%v, %q, %v) = %v, want %v", test.ready, test.initialPath, test.loading, got, test.want)
			}
		})
	}
}

func TestInstanceOpenHandoffRejectsUnauthorizedAndInvalidRequests(t *testing.T) {
	server, err := startInstanceOpenServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer server.Close()

	for _, test := range []struct {
		name, token, body string
		wantStatus        int
	}{
		{name: "bad token", token: strings.Repeat("x", len(server.token)), body: `{"path":"project.vibereal"}`, wantStatus: 401},
		{name: "wrong extension", token: server.token, body: `{"path":"project.json"}`, wantStatus: 400},
		{name: "extra field", token: server.token, body: `{"path":"project.vibereal","other":true}`, wantStatus: 400},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := httptest.NewRequest("POST", "/open", strings.NewReader(test.body))
			request.Header.Set("Authorization", "Bearer "+test.token)
			request.Header.Set("Content-Type", "application/json")
			response := httptest.NewRecorder()
			server.server.Handler.ServeHTTP(response, request)
			if response.Code != test.wantStatus {
				t.Fatalf("status %d, want %d: %s", response.Code, test.wantStatus, response.Body.String())
			}
		})
	}
	if len(server.requests) != 0 {
		t.Fatal("rejected request was queued for the running editor")
	}
}

func TestInstanceOpenHandoffCloseRemovesOnlyItsMetadata(t *testing.T) {
	dataDir := t.TempDir()
	server, err := startInstanceOpenServer(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	other := instance{OpenURL: "http://127.0.0.1:1234/open", OpenToken: "another instance"}
	if err := writeJSONFile(filepath.Join(dataDir, "instance.json"), other); err != nil {
		t.Fatal(err)
	}
	if err := server.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dataDir, "instance.json"))
	if err != nil {
		t.Fatalf("close removed another instance's metadata: %v", err)
	}
	var got instance
	if err := json.Unmarshal(data, &got); err != nil || got.OpenToken != other.OpenToken {
		t.Fatalf("replacement instance metadata changed: %+v, %v", got, err)
	}
}
