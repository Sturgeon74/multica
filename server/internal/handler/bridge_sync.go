package handler

import (
	"encoding/json"
	"errors"
	"github.com/multica-ai/multica/server/internal/issueguard"
	"io"
	"net/http"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/issueposition"
	"github.com/multica-ai/multica/server/internal/issueworkflow"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// A separate resource is essential: older update endpoints ignore unknown
// JSON preconditions. Never send a conditional request to those endpoints.
type bridgeRequest struct {
	Project     string `json:"project"`
	Issue       string `json:"issue"`
	Revision    int64  `json:"revision"`
	Suppress    bool   `json:"suppress_run"`
	Status      string `json:"status"`
	Source      string `json:"source"`
	Key         string `json:"key"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Priority    string `json:"priority"`
}

func (h *Handler) BridgeSync(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	ws := h.resolveWorkspaceID(r)
	if _, ok := h.requireWorkspaceMember(w, r, ws, "workspace not found"); !ok {
		return
	}
	actor, id := h.resolveActor(r, requestUserID(r), ws)
	user, err := util.ParseUUID(id)
	if err != nil || actor != "member" {
		writeError(w, 403, "member required")
		return
	}
	if r.Method == http.MethodGet {
		writeJSON(w, 200, map[string]any{"protocol": 1, "workspace": ws, "features": []string{"conditional_status", "idle_guard", "suppress_run", "conflicts", "mirror"}})
		return
	}
	var b bridgeRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512<<10))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&b) != nil || decoder.Decode(new(any)) != io.EOF || !b.Suppress {
		writeError(w, 400, "invalid bridge request")
		return
	}
	project, ok := parseUUIDOrBadRequest(w, b.Project, "project")
	if !ok || !h.requireProjectVisible(w, r, ws, project, 404, "project not found") {
		return
	}
	workspace := util.MustParseUUID(ws)
	conflict := func(code string) { writeJSON(w, 409, map[string]string{"conflict": code}) }
	fail := func() { writeError(w, 500, "bridge transaction failed") }
	mirror := b.Source != ""
	create := b.Issue == ""
	if (!create && mirror && b.Status != "") || (!create && b.Revision < 1) || (create && (!mirror || b.Revision != 0)) || (!mirror && (b.Title != "" || b.Description != "" || b.Priority != "" || b.Key != "")) || b.Status == "duplicate" || b.Status == "duplicated" {
		writeError(w, 400, "invalid mutation")
		return
	}
	tx, err := h.beginWakeupWrite(ctx)
	if err != nil {
		fail()
		return
	}
	defer tx.Rollback(ctx)
	q := h.Queries.WithTx(tx)
	if err = q.LockIssueStatusCatalogShared(ctx, workspace); err != nil {
		fail()
		return
	}
	if err = q.LockIssueBlockerGraph(ctx, workspace); err != nil {
		fail()
		return
	}
	var activeProject bool
	if err = tx.QueryRow(ctx, "SELECT archived_at IS NULL FROM project WHERE workspace_id=$1 AND id=$2 FOR SHARE", workspace, project).Scan(&activeProject); err != nil || !activeProject {
		conflict("project")
		return
	}

	if _, err = tx.Exec(ctx, "SELECT id FROM issue_workflow WHERE workspace_id=$1 ORDER BY id FOR SHARE", workspace); err != nil {
		fail()
		return
	}
	def, _, err := issueworkflow.ForProject(ctx, q, workspace, project)
	if err != nil || def == nil {
		conflict("workflow")
		return
	}
	if b.Status != "" {
		step, found := def.Step(b.Status)
		if !found || step.Handler.Type != issueworkflow.HandlerNone || assertIssueStatusStillActive(ctx, q, workspace, b.Status) != nil {
			conflict("workflow")
			return
		}
	} else if create || !mirror {
		conflict("workflow")
		return
	}
	var current, issue db.Issue
	if !create {
		iid, ok := parseUUIDOrBadRequest(w, b.Issue, "issue")
		if !ok {
			return
		}
		current, err = q.LockIssueForDescriptionUpdate(ctx, db.LockIssueForDescriptionUpdateParams{ID: iid, WorkspaceID: workspace})
		if err != nil || current.ProjectID != project || current.TriageState.Valid || current.DuplicateOfIssueID.Valid {
			conflict("association")
			return
		}
		if current.Revision != b.Revision {
			conflict("revision")
			return
		}
		// Task admission takes FOR KEY SHARE on this issue. This separate
		// statement sees enqueues that committed while FOR UPDATE waited.
		var busy, wakeup, blocker bool
		err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM agent_task_queue WHERE issue_id=$1 AND status NOT IN ('completed','failed','cancelled'))
, EXISTS(SELECT 1 FROM issue_wakeup WHERE issue_id=$1 AND enabled)
, EXISTS(SELECT 1 FROM effective_issue_blocker WHERE blocker_issue_id=$1 OR issue_id=$1)`, iid).Scan(&busy, &wakeup, &blocker)
		if err != nil {
			fail()
			return
		}
		if wakeup {
			conflict("wakeup")
			return
		}
		if blocker {
			conflict("blocker")
			return
		}
		if busy {
			conflict("execution")
			return
		}
	}
	text := func(v string) pgtype.Text { return pgtype.Text{String: v, Valid: v != ""} }
	var props []byte
	var property string
	if mirror {
		if !regexp.MustCompile(`^[a-z0-9-]+[.]atlassian[.]net/[0-9]+$`).MatchString(b.Source) || !regexp.MustCompile(`^[A-Z][A-Z0-9_]*-[0-9]+$`).MatchString(b.Key) || strings.TrimSpace(b.Title) == "" || len(b.Title) > 500 || len(b.Description) > 200000 || !strings.HasPrefix(b.Description, "<!-- jira-bridge-source: "+b.Source+" -->\n") {
			writeError(w, 400, "invalid mirror identity or content")
			return
		}
		switch b.Priority {
		case "none", "low", "medium", "high", "urgent":
		default:
			writeError(w, 400, "invalid priority")
			return
		}
		err = tx.QueryRow(ctx, `SELECT id::text FROM issue_property WHERE workspace_id=$1 AND lower(name)='jira source' AND type='text' AND archived_at IS NULL FOR SHARE`, workspace).Scan(&property)
		if err != nil {
			conflict("property")
			return
		}
		marker := "<!-- jira-bridge-source: " + b.Source + " -->"
		err = issueguard.CheckJiraSource(ctx, tx, workspace, current.ID, b.Source, b.Key)
		if errors.Is(err, issueguard.ErrJiraAssociation) {
			conflict("association")
			return
		}
		if err != nil {
			fail()
			return
		}
		if !create {
			var data map[string]json.RawMessage
			var source string
			if json.Unmarshal(current.Metadata, &data) != nil || json.Unmarshal(data["jira_bridge_source"], &source) != nil || source != b.Source {
				conflict("association")
				return
			}
		}
		if !create && !strings.HasPrefix(current.Description.String, marker+"\n") {
			conflict("association")
			return
		}
		values := map[string]json.RawMessage{}
		if len(current.Properties) > 0 && (json.Unmarshal(current.Properties, &values) != nil || values == nil) {
			conflict("property")
			return
		}
		values[property], _ = json.Marshal(b.Key)
		props, _ = json.Marshal(values)
	}
	if create {
		number, e := q.IncrementIssueCounter(ctx, workspace)
		if e != nil {
			fail()
			return
		}
		position, e := issueposition.NextTopPosition(ctx, tx, workspace, b.Status)
		if e != nil {
			fail()
			return
		}
		issue, err = q.CreateIssue(ctx, db.CreateIssueParams{WorkspaceID: workspace, ProjectID: project, Title: b.Title, Description: text(b.Description), Status: b.Status, Priority: b.Priority, CreatorType: actor, CreatorID: user, Number: number, Position: position, Properties: props})
	} else {
		params := db.UpdateIssueParams{ID: current.ID, ExpectedRevision: pgtype.Int8{Int64: b.Revision, Valid: true}, Status: text(b.Status)}
		refreshUntouchedNullableIssueParams(&params, current, nil, false)
		if mirror {
			params.Title = text(b.Title)
			params.Description = text(b.Description)
			params.Priority = text(b.Priority)
		}
		issue, err = q.UpdateIssue(ctx, params)
		if err == nil && mirror {
			value, _ := json.Marshal(b.Key)
			issue, err = q.SetIssuePropertyValue(ctx, db.SetIssuePropertyValueParams{ID: current.ID, WorkspaceID: workspace, Key: property, Value: value})
		}
	}
	if err != nil {
		fail()
		return
	}
	if create {
		value, _ := json.Marshal(b.Source)
		row, e := q.SetIssueMetadataKey(ctx, db.SetIssueMetadataKeyParams{ID: issue.ID, WorkspaceID: workspace, Key: "jira_bridge_source", Value: value})
		if e != nil {
			fail()
			return
		}
		issue.Revision = row.Revision
	}
	if issue.AssigneeID != current.AssigneeID || issue.AssigneeType != current.AssigneeType || issue.ProjectID != project {
		conflict("association")
		return
	}
	if err = tx.Commit(ctx); err != nil {
		fail()
		return
	}
	writeJSON(w, 200, map[string]any{"id": uuidToString(issue.ID), "revision": issue.Revision, "status": issue.Status, "suppressed": true})
}
