package knowledge

import (
	"encoding/json"
	"testing"
)

func TestBuiltinSearchIsBoundedAndVersioned(t *testing.T) {
	catalog, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	result, err := catalog.Search("TLS timeout network MTU", 2, 1800)
	if err != nil {
		t.Fatal(err)
	}
	if result.CorpusVersion == "" || result.CorpusDigest == "" {
		t.Fatalf("missing corpus identity: %+v", result)
	}
	if len(result.Matches) == 0 || len(result.Matches) > 2 || result.Matches[0].ID != "LAB-NET-001" {
		t.Fatalf("unexpected matches: %+v", result.Matches)
	}
	raw, _ := json.Marshal(result.Matches)
	if len(raw) > 1800 {
		t.Fatalf("encoded matches exceed max_chars: %d", len(raw))
	}
}

func TestBuiltinSearchRejectsEmptyQuery(t *testing.T) {
	catalog, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := catalog.Search(" ", 3, 4000); err == nil {
		t.Fatal("empty query accepted")
	}
}

func TestBuiltinCatalogContainsCoreResearchFamilies(t *testing.T) {
	catalog, err := Builtin()
	if err != nil {
		t.Fatal(err)
	}
	version, digest := catalog.Identity()
	if version != "2026.11.29-1" || digest == "" {
		t.Fatalf("catalog identity = %q %q", version, digest)
	}
	want := map[string]bool{
		"WEB-SURFACE-001": false, "WEB-AUTH-001": false, "WEB-AUTHZ-001": false,
		"WEB-INJECT-001": false, "WEB-FILE-001": false, "WEB-SSRF-001": false,
		"WEB-BROWSER-001": false, "WEB-LOGIC-001": false,
		"HOST-ENUM-001": false, "HOST-CREDENTIAL-001": false,
	}
	for _, record := range catalog.Records {
		if _, ok := want[record.ID]; ok {
			want[record.ID] = true
		}
	}
	for id, present := range want {
		if !present {
			t.Errorf("missing catalog record %s", id)
		}
	}
}
