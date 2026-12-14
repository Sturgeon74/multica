package main

import "encoding/json"

// Preserve optimistic concurrency tokens when the rest of the CLI response
// uses map[string]any (whose default JSON number type is float64).
type issueRead map[string]any

func (v *issueRead) UnmarshalJSON(data []byte) error {
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	var revisions struct {
		Revision    *int64 `json:"revision"`
		Description *int64 `json:"description_revision"`
	}
	if err := json.Unmarshal(data, &revisions); err != nil {
		return err
	}
	if revisions.Revision != nil {
		fields["revision"] = *revisions.Revision
	}
	if revisions.Description != nil {
		fields["description_revision"] = *revisions.Description
	}
	*v = fields
	return nil
}

type issuePageRead struct {
	Issues []issueRead `json:"issues"`
	Total  any         `json:"total"`
}
