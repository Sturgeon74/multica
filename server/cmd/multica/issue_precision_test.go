package main

import (
	"encoding/json"
	"testing"
)

func TestIssueRevisionPrecision(t *testing.T) {
	var page issuePageRead
	if err := json.Unmarshal([]byte(`{"issues":[{"revision":9007199254740993,"description_revision":9007199254740995}]}`), &page); err != nil {
		t.Fatal(err)
	}
	if page.Issues[0]["revision"] != int64(9007199254740993) || page.Issues[0]["description_revision"] != int64(9007199254740995) {
		t.Fatal("lost revision precision")
	}
}
