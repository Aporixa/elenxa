package agent

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Aporixa/elenxa/db"
)

func isTargetFacingTool(name string) bool {
	switch name {
	case "Bash", "shell_open", "shell_send", "WebFetch", "import_scanner_results",
		"traffic_search", "traffic_get", "traffic_blob":
		return true
	}
	return strings.HasPrefix(name, "mcp__browser__") || strings.HasPrefix(name, "browser_")
}

func validateCompletionEvidence(node *db.Node) error {
	var payload struct {
		Evidence   json.RawMessage `json:"evidence"`
		Confidence string          `json:"confidence"`
	}
	if err := json.Unmarshal(node.Payload, &payload); err != nil {
		return fmt.Errorf("invalid evidence payload")
	}
	switch node.Kind {
	case db.KindFact:
		var evidence string
		if json.Unmarshal(payload.Evidence, &evidence) != nil || strings.TrimSpace(evidence) == "" {
			return fmt.Errorf("fact evidence is empty or invalid")
		}
		if payload.Confidence != "observed" {
			return fmt.Errorf("fact confidence must be observed, got %q", payload.Confidence)
		}
	case db.KindFinding:
		var evidence struct {
			PoC string `json:"poc"`
		}
		if json.Unmarshal(payload.Evidence, &evidence) != nil || strings.TrimSpace(evidence.PoC) == "" {
			return fmt.Errorf("finding proof is empty or invalid")
		}
	default:
		return fmt.Errorf("unsupported evidence node kind %q", node.Kind)
	}
	return nil
}

func workerIntentSummary(node *db.Node) string {
	if node == nil {
		return ""
	}
	var payload struct {
		Summary string `json:"summary"`
	}
	_ = json.Unmarshal(node.Payload, &payload)
	return strings.TrimSpace(payload.Summary)
}
