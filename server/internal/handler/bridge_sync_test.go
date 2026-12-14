package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/multica-ai/multica/server/internal/testutil"
)

func TestBridgeSync(t *testing.T) {
	if testHandler == nil {
		t.Skip("database unavailable")
	}
	project := createWorkflowTestProject(t, "Bridge isolation")
	dbfx.Exec(t, `INSERT INTO issue_property(workspace_id,name,type) VALUES($1,'Jira source','text')`, testWorkspaceID)
	t.Cleanup(func() {
		testPool.Exec(context.Background(), `DELETE FROM issue_property WHERE workspace_id=$1 AND name='Jira source'`, testWorkspaceID)
	})
	call := func(b bridgeRequest, code int) map[string]any {
		t.Helper()
		w := httptest.NewRecorder()
		testHandler.BridgeSync(w, newRequest("POST", "/api/issues/bridge-sync", b))
		if w.Code != code {
			t.Fatalf("wanted %d, got %d %s", code, w.Code, w.Body.String())
		}
		var result map[string]any
		if json.Unmarshal(w.Body.Bytes(), &result) != nil {
			t.Fatal("non JSON response")
		}
		return result
	}
	b := bridgeRequest{Project: project, Status: "backlog", Source: "example.atlassian.net/101", Key: "DEMO-1", Title: "Test mirror", Description: "<!-- jira-bridge-source: example.atlassian.net/101 -->\nJira: https://example.atlassian.net/browse/DEMO-1\nJira issue ID: 101", Priority: "medium", Suppress: true}
	first := call(b, 200)
	renamed := b
	renamed.Key = "DEMO-99"
	if call(renamed, 409)["conflict"] != "association" {
		t.Fatal("key change duplicated issue")
	}
	if call(b, 409)["conflict"] != "association" {
		t.Fatal("duplicate create")
	}
	id := first["id"].(string)
	// A dispatcher that searched just before the mirror committed cannot
	// create a second copy, even though its title convention differs.
	duplicate := newRequest("POST", "/api/issues", map[string]any{
		"title": "DEMO-1 — Test mirror", "description": "Jira: https://example.atlassian.net/browse/DEMO-1\nJira issue ID: 101",
		"status": "backlog", "project_id": project,
	})
	testutil.Call(t, testHandler.CreateIssue, duplicate).Want(http.StatusConflict)
	var idle bool
	dbfx.QueryRow(t, `SELECT assignee_id IS NULL AND properties::text LIKE '%DEMO-1%' AND NOT EXISTS(SELECT 1 FROM agent_task_queue WHERE issue_id=$1) FROM issue WHERE id=$1`, id).Scan(&idle)
	if !idle {
		t.Fatal("unexpected execution or missing reference")
	}
	// Exercise the two project searches used before dispatch. The second
	// lookup must survive a display key change.
	for _, query := range []string{"DEMO-1", "Jira issue ID: 101"} {
		path := "/api/issues/search?include_closed=true&project_id=" + project + "&q=" + url.QueryEscape(query)
		response := testutil.Call(t, testHandler.SearchIssues, newRequest("GET", path, nil)).Want(http.StatusOK)
		var page struct {
			Issues []IssueResponse `json:"issues"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &page); err != nil || len(page.Issues) != 1 || page.Issues[0].ID != id {
			t.Fatalf("dispatch search failed for %q: %v, %d results", query, err, len(page.Issues))
		}
	}
	b.Issue = id
	b.Revision = int64(first["revision"].(float64))
	b.Title = "Edited"
	call(b, 400)
	b.Status = ""
	edit := call(b, 200)
	change := bridgeRequest{Project: project, Issue: id, Revision: int64(edit["revision"].(float64)), Status: "in_progress", Suppress: true}
	applied := call(change, 200)
	if call(change, 409)["conflict"] != "revision" {
		t.Fatal("stale replay")
	}
	change.Status = "done"
	change.Revision = int64(applied["revision"].(float64))
	runtimeID := dbfx.Runtime(t, "Idle guard")
	agent := dbfx.Agent(t, "Idle guard", runtimeID)
	for _, state := range []string{"queued", "running", "deferred"} {
		task := dbfx.Task(t, agent, testutil.Cols{"runtime_id": runtimeID, "issue_id": id, "status": state})
		if call(change, 409)["conflict"] != "execution" {
			t.Fatal(state)
		}
		dbfx.Exec(t, "DELETE FROM agent_task_queue WHERE id=$1", task)
	}
	// Hold the actual admission fence while the sync transaction arrives.
	ctx := t.Context()
	tx, err := testPool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	var locked bool
	if err = tx.QueryRow(ctx, "SELECT lock_task_owner_rows($1,$2,$3)", agent, id, runtimeID).Scan(&locked); err != nil || !locked {
		t.Fatal("admission fence", err)
	}
	req := newRequest("POST", "/api/issues/bridge-sync", change)
	w := httptest.NewRecorder()
	finished := make(chan struct{})
	go func() { testHandler.BridgeSync(w, req); close(finished) }()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if time.Now().After(deadline) {
			t.Fatal("admission lock did not block mutation")
		}
		var waiting bool
		if err = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM pg_locks WHERE NOT granted AND pg_backend_pid()=ANY(pg_blocking_pids(pid)))").Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting {
			break
		}
		select {
		case <-finished:
			t.Fatal("write passed admission lock")
		case <-time.After(10 * time.Millisecond):
		}
	}
	if _, err = tx.Exec(ctx, "INSERT INTO agent_task_queue(agent_id,issue_id,runtime_id,status,priority) VALUES($1,$2,$3,'queued',0)", agent, id, runtimeID); err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	<-finished
	if w.Code != 409 || !bytes.Contains(w.Body.Bytes(), []byte("execution")) {
		t.Fatal("missed concurrent admission", w.Body.String())
	}
	dbfx.Exec(t, "DELETE FROM agent_task_queue WHERE issue_id=$1", id)

	if binary := os.Getenv("BRIDGE_TEST_CLI"); binary != "" {
		// Use real CLI serialization and HTTP transport with fixture authentication.
		routes := chi.NewRouter()
		routes.Get("/api/issues/bridge-sync", testHandler.BridgeSync)
		routes.Post("/api/issues/bridge-sync", testHandler.BridgeSync)
		routes.Get("/api/me", testHandler.GetMe)
		routes.Get("/api/workspaces", testHandler.ListWorkspaces)
		routes.Get("/api/issues", testHandler.ListIssues)
		routes.Get("/api/projects", testHandler.ListProjects)
		routes.Get("/api/agents", testHandler.ListAgents)
		routes.Get("/api/squads", testHandler.ListSquads)
		routes.Get("/api/properties", testHandler.ListProperties)
		routes.Get("/api/issues/{id}", testHandler.GetIssue)
		routes.Get("/api/issues/{id}/task-runs", testHandler.ListTasksByIssue)
		routes.Get("/api/projects/{id}", testHandler.GetProject)
		routes.Get("/api/issue-statuses", testHandler.ListIssueStatuses)
		routes.Get("/api/issue-workflows", testHandler.ListIssueWorkflows)
		routes.Get("/api/issue-workflows/{id}", testHandler.GetIssueWorkflow)
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/api/me" && r.URL.Path != "/api/workspaces" && r.Header.Get("X-Workspace-ID") != testWorkspaceID {
				http.NotFound(w, r)
				return
			}
			r.Header.Set("X-User-ID", testUserID)
			routes.ServeHTTP(w, r)
		}))
		defer server.Close()
		if probe := os.Getenv("BRIDGE_PROVIDER_PROBE"); probe != "" {
			cmd := exec.CommandContext(ctx, probe, binary, server.URL, testWorkspaceID, project)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("provider: %v %.500s", err, out)
			}
			t.Logf("%s", out)
		}
		for _, action := range []string{"capabilities", "apply", "apply"} {
			cli := exec.CommandContext(ctx, binary, "--server-url", server.URL, "--workspace-id", testWorkspaceID, "issue", "bridge", action, "--output", "json")
			cli.Env = []string{"HOME=" + t.TempDir(), "MULTICA_TOKEN=fixture"}
			body, _ := json.Marshal(change)
			cli.Stdin = bytes.NewReader(body)
			out, err := cli.CombinedOutput()
			if err != nil || !json.Valid(out) {
				t.Fatalf("CLI %s: %v %s", action, err, out)
			}
			if action == "apply" && !bytes.Contains(out, []byte(`"suppressed":true`)) && !bytes.Contains(out, []byte(`"conflict":"revision"`)) {
				t.Fatal("invalid CLI response")
			}
			t.Logf("CLI %s: %s", action, out)
		}
	} else {
		call(change, 200)
	}
	var done bool
	dbfx.QueryRow(t, `SELECT title='Edited' AND status='done' AND assignee_id IS NULL AND NOT EXISTS(SELECT 1 FROM agent_task_queue WHERE issue_id=$1) FROM issue WHERE id=$1`, id).Scan(&done)
	if !done {
		t.Fatal("read-back failed")
	}

	// Reuse the mirrored card through the ordinary no-start assignment path.
	assign := newRequest("PUT", "/api/issues/"+id, map[string]any{
		"status": "backlog", "assignee_type": "agent", "assignee_id": agent, "suppress_run": true,
	})
	testutil.Call(t, testHandler.UpdateIssue, withURLParam(assign, "id", id)).Want(http.StatusOK)
	var reused bool
	dbfx.QueryRow(t, `SELECT assignee_id=$2 AND status='backlog' AND NOT EXISTS(SELECT 1 FROM agent_task_queue WHERE issue_id=$1) FROM issue WHERE id=$1`, id, agent).Scan(&reused)
	if !reused {
		t.Fatal("dispatch did not reuse the idle card")
	}
}
