package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/Aporixa/elenxa/db"
)

func TestProveGoalRequiresDirectedObservedLineage(t *testing.T) {
	d := testDB(t)
	expID, err := d.CreateExploration("completion-lineage", "verify explicit lineage")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM explorations WHERE id=$1`, expID) })
	store := d.Exploration(expID)
	goalID, err := store.AddGoal(map[string]any{"text": "verify marker"}, "human")
	if err != nil {
		t.Fatal(err)
	}
	tools := NewToolSet(store, "planner")
	intentID, err := tools.addOneIntent(intentItem{Summary: "request the marker and verify it", GoalIDs: []json.RawMessage{json.RawMessage(fmt.Sprint(goalID))}})
	if err != nil {
		t.Fatal(err)
	}
	factID, err := store.AddNode(db.KindFact, map[string]any{"summary": "marker observed", "evidence": "HTTP 200 marker=ok", "confidence": "observed"}, 5, "observed", "worker", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Link(intentID, db.RelYields, factID); err != nil {
		t.Fatal(err)
	}
	input := json.RawMessage(fmt.Sprintf(`{"goal_id":%d,"evidence_id":%d,"reason":"The target returned the required marker."}`, goalID, factID))
	result, err := tools.proveGoal().Call(context.Background(), input, nil)
	if err != nil || result.IsError {
		t.Fatalf("prove_goal failed: result=%q err=%v", result.Flatten(), err)
	}

	otherGoal, err := store.AddGoal(map[string]any{"text": "unrelated"}, "human")
	if err != nil {
		t.Fatal(err)
	}
	input = json.RawMessage(fmt.Sprintf(`{"goal_id":%d,"evidence_id":%d,"reason":"Unrelated evidence."}`, otherGoal, factID))
	result, err = tools.proveGoal().Call(context.Background(), input, nil)
	if err != nil || !result.IsError {
		t.Fatalf("unrelated evidence accepted: result=%q err=%v", result.Flatten(), err)
	}
}
