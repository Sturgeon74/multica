package issueguard

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var ErrJiraAssociation = errors.New("Jira source already claimed or ambiguous; check the existing card before dispatch")

var jiraIDLine = regexp.MustCompile(`(?mi)^Jira issue ID:[ \t]+([0-9]+)[ \t]*\r?$`)
var dispatchTitle = regexp.MustCompile(`^([A-Z][A-Z0-9_]*-[0-9]+) — `)

// Only the explicit dispatch convention claims an identity on ordinary creates.
// A link in an arbitrary description does not change normal duplicate handling.
func CheckJiraDispatch(ctx context.Context, tx pgx.Tx, workspace pgtype.UUID, title, description string) error {
	key := dispatchTitle.FindStringSubmatch(title)
	if key == nil {
		return nil
	}
	ids := jiraIDLine.FindAllStringSubmatch(description, 2)
	if len(ids) == 0 {
		return nil
	}
	link := regexp.MustCompile(`https://([a-z0-9-]+[.]atlassian[.]net)/browse/` + regexp.QuoteMeta(key[1]) + `(?:[^A-Za-z0-9_-]|$)`)
	sites := link.FindAllStringSubmatch(description, -1)
	if len(ids) != 1 || len(sites) == 0 {
		return ErrJiraAssociation
	}
	for _, site := range sites {
		if site[1] != sites[0][1] {
			return ErrJiraAssociation
		}
	}
	return CheckJiraSource(ctx, tx, workspace, pgtype.UUID{}, sites[0][1]+"/"+ids[0][1], key[1])
}

// Both create paths take this transaction lock before allocating a number.
// Use a second statement so a waiter sees the winning commit at READ COMMITTED.
func CheckJiraSource(ctx context.Context, tx pgx.Tx, workspace, except pgtype.UUID, source, key string) error {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", workspace.String()+"/"+source); err != nil {
		return err
	}
	parts := strings.SplitN(source, "/", 2)
	if len(parts) != 2 {
		return ErrJiraAssociation
	}
	marker := "<!-- jira-bridge-source: " + source + " -->"
	url := "(?im)^(?:jira(?: source| issue)?|source|jira reference):[[:blank:]]+[^\\n]*" + regexp.QuoteMeta("https://"+parts[0]+"/browse/"+key) + "(?:[^A-Z0-9_-]|$)"
	idLine := "(?im)^Jira issue ID:[[:blank:]]+" + regexp.QuoteMeta(parts[1]) + "[[:blank:]]*\\r?$"
	var other bool
	err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM issue i WHERE workspace_id=$1 AND id IS DISTINCT FROM $2 AND
 (EXISTS (SELECT 1 FROM issue_property p WHERE p.workspace_id=i.workspace_id AND lower(p.name)='jira source'
 AND p.type='text' AND i.properties->>p.id::text=$3)
 OR strpos(description,$4)>0 OR description ~ $5 OR description ~ $6 OR metadata->>'jira_bridge_source'=$7))`,
		workspace, except, key, marker, url, idLine, source).Scan(&other)
	if err != nil {
		return err
	}
	if other {
		return ErrJiraAssociation
	}
	return nil
}
