package db

import "testing"

func TestCanonicalFindingKeyGroupsSameSurfaceAndClass(t *testing.T) {
	a := RecordFindingInput{
		VulnClass: "CWE-639 Authorization Bypass Through User-Controlled Key",
		Name:      "Cross-user address takeover via IDOR",
		Summary:   "A customer can PUT another user's address at /api/Addresss/{id}.",
		Evidence:  "PUT /api/Addresss/8 returned 200",
	}
	b := RecordFindingInput{
		VulnClass: "CWE-639: Authorization Bypass Through User-Controlled Key",
		Name:      "Cross-user saved-address takeover via ownership reassignment",
		Summary:   "PUT /api/Addresss/12 overwrites another customer's address.",
		Evidence:  "PUT /api/Addresss/12 returned 200",
	}
	if got, want := CanonicalFindingKey(a), CanonicalFindingKey(b); got != want {
		t.Fatalf("semantic duplicates produced different keys:\n%s\n%s", got, want)
	}
}

func TestCanonicalFindingKeyGroupsSemanticClassAliases(t *testing.T) {
	a := RecordFindingInput{VulnClass: "IDOR", Summary: "PUT /api/Addresss/4 changes another user's address"}
	b := RecordFindingInput{VulnClass: "CWE-639 Broken object authorization", Summary: "PUT /api/Addresss/91 permits cross-user modification"}
	if CanonicalFindingKey(a) != CanonicalFindingKey(b) {
		t.Fatal("expected equivalent access-control class names to share a canonical key")
	}
}

func TestCanonicalFindingKeyKeepsDifferentOperationsDistinct(t *testing.T) {
	base := RecordFindingInput{VulnClass: "CWE-639", Summary: "Cross-user access", Evidence: "GET /api/Addresss/8 returned 200"}
	write := base
	write.Evidence = "PUT /api/Addresss/8 returned 200"
	if CanonicalFindingKey(base) == CanonicalFindingKey(write) {
		t.Fatal("GET and PUT findings were merged")
	}
	other := base
	other.Evidence = "GET /api/Cards/8 returned 200"
	if CanonicalFindingKey(base) == CanonicalFindingKey(other) {
		t.Fatal("different affected routes were merged")
	}
}

func TestFindingEvidenceTier(t *testing.T) {
	if got := FindingEvidenceTier("", []string{"one"}, false); got != EvidenceTierObserved {
		t.Fatalf("single observation tier=%q", got)
	}
	if got := FindingEvidenceTier("replayed with the same result", []string{"one", "two"}, false); got != EvidenceTierReproduced {
		t.Fatalf("independent replay tier=%q", got)
	}
	if got := FindingEvidenceTier("", nil, true); got != EvidenceTierRecordedTraffic {
		t.Fatalf("traffic tier=%q", got)
	}
}
