package agent

import (
	"encoding/json"
	"testing"

	"github.com/Aporixa/elenxa/db"
)

func TestTargetEvidenceRequiresCompletedToolResult(t *testing.T) {
	ts := NewToolSet(nil, "worker")
	ts.recordTargetCall()
	if got := ts.targetEvidence(); len(got) != 0 {
		t.Fatalf("tool use alone created evidence provenance: %v", got)
	}
	ts.recordTargetEvidence("call-1")
	ts.recordTargetEvidence("call-1")
	if got := ts.targetEvidence(); len(got) != 1 || got[0] != "call-1" {
		t.Fatalf("completed target provenance = %v", got)
	}
	if !ts.Writes().HasExecution() {
		t.Fatal("target-facing tool use was not counted as execution")
	}
}

func TestValidateCompletionEvidenceRepresentations(t *testing.T) {
	cases := []struct {
		name    string
		node    *db.Node
		wantErr bool
	}{
		{"observed fact", &db.Node{Kind: db.KindFact, Payload: json.RawMessage(`{"evidence":"HTTP 200 with marker","confidence":"observed"}`)}, false},
		{"inferred fact", &db.Node{Kind: db.KindFact, Payload: json.RawMessage(`{"evidence":"looks likely","confidence":"inferred"}`)}, true},
		{"finding proof", &db.Node{Kind: db.KindFinding, Payload: json.RawMessage(`{"evidence":{"by":"worker-1","poc":"baseline 403; proof 200"}}`)}, false},
		{"empty finding proof", &db.Node{Kind: db.KindFinding, Payload: json.RawMessage(`{"evidence":{"by":"worker-1","poc":""}}`)}, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateCompletionEvidence(tc.node)
			if (err != nil) != tc.wantErr {
				t.Fatalf("error=%v wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestTargetFacingToolClassification(t *testing.T) {
	for _, name := range []string{"Bash", "shell_send", "WebFetch", "import_scanner_results", "mcp__browser__navigate"} {
		if !isTargetFacingTool(name) {
			t.Errorf("%s should be target-facing", name)
		}
	}
	for _, name := range []string{"record_fact", "search_research_knowledge", "runtime_tool_inventory"} {
		if isTargetFacingTool(name) {
			t.Errorf("%s should not be target-facing", name)
		}
	}
}

func TestRecordFactKeepsConfidenceOutOfNodeState(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	task, err := d.CreateTask("fact state", "fixture", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	store := d.Exploration(task.ExplorationID)
	intentID, err := store.AddIntent(map[string]any{"summary": "check endpoint"}, 1, nil, "planner")
	if err != nil {
		t.Fatal(err)
	}
	ts := NewToolSet(store, "worker")
	ts.ownerNode = intentID
	ts.recordTargetEvidence("tool-result-1")
	id, err := ts.recordOneFact(factItem{Summary: "endpoint result", Evidence: "curl returned 503", Confidence: "inferred"}, intentID)
	if err != nil {
		t.Fatal(err)
	}
	node, err := store.GetNode(id)
	if err != nil || node == nil {
		t.Fatalf("fact missing: node=%+v err=%v", node, err)
	}
	if node.State != "confirmed" {
		t.Fatalf("fact node state=%q; confidence must remain in payload", node.State)
	}
	var payload struct {
		Confidence string `json:"confidence"`
	}
	if err := json.Unmarshal(node.Payload, &payload); err != nil || payload.Confidence != "inferred" {
		t.Fatalf("confidence payload=%q err=%v", payload.Confidence, err)
	}
}
