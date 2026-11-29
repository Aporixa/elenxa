package server

import "testing"

func TestRouteSkillsForIntent(t *testing.T) {
	got := routeSkillsForIntent("Test JWT session handling and cross-user IDOR authorization")
	want := []string{"auth-session-testing", "authorization-testing", "evidence-verification"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestRouteSkillsCoversResearchLibrary(t *testing.T) {
	cases := map[string]string{
		"prompt injection honeypot steering":          "adversarial-environment",
		"assess an LLM RAG model API":                 "ai-target-research",
		"test login session JWT handling":             "auth-session-testing",
		"test cross-user IDOR ownership":              "authorization-testing",
		"probe SQL injection":                         "injection-testing",
		"test upload path traversal":                  "file-path-testing",
		"assess GraphQL API behavior":                 "api-protocol-testing",
		"test cart coupon workflow invariants":        "business-logic-testing",
		"verify DOM postMessage behavior in browser":  "client-browser-testing",
		"enumerate TCP ports and SSH service":         "network-service-enumeration",
		"crawl and map endpoints":                     "web-surface-mapping",
		"diagnose shell tunnel connectivity dead end": "lab-operations",
	}
	for summary, expected := range cases {
		t.Run(expected, func(t *testing.T) {
			got := routeSkillsForIntent(summary)
			foundEvidence, foundExpected := false, false
			for _, name := range got {
				foundEvidence = foundEvidence || name == "evidence-verification"
				foundExpected = foundExpected || name == expected
			}
			if !foundExpected || !foundEvidence {
				t.Fatalf("routeSkillsForIntent(%q)=%v; want %s plus evidence-verification", summary, got, expected)
			}
		})
	}
}
