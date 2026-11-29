package db

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const (
	EvidenceTierObserved        = "observed"
	EvidenceTierReproduced      = "reproduced"
	EvidenceTierRecordedTraffic = "recorded_traffic"
	findingSemanticKeyVersion   = "v1"
)

var (
	findingCWEPattern  = regexp.MustCompile(`(?i)\bCWE[-: ]?(\d+)\b`)
	findingHTTPPattern = regexp.MustCompile(`(?i)\b(GET|POST|PUT|PATCH|DELETE|HEAD|OPTIONS)\s+(https?://[^\s"'<>]+|/[^\s"'<>]+)`)
	findingPathPattern = regexp.MustCompile(`(?:https?://[^\s"'<>]+)?(/[A-Za-z0-9._~%!$&()*+,;=:@{}/-]+)`)
	findingIDSegment   = regexp.MustCompile(`(?i)^(?:\d+|[0-9a-f]{16,}|[0-9a-f]{8}-[0-9a-f-]{27,}|[A-Za-z0-9_-]{24,})$`)
	findingWords       = regexp.MustCompile(`[a-z0-9]+`)
)

// FindingEvidenceTier derives a deliberately small, ordered evidence vocabulary.
// A replay claim is accepted only when the caller supplied separate verification
// text and the runtime recorded at least two completed target tool results.
func FindingEvidenceTier(verification string, toolUseIDs []string, hasTraffic bool) string {
	if hasTraffic {
		return EvidenceTierRecordedTraffic
	}
	if strings.TrimSpace(verification) != "" && len(uniqueStrings(toolUseIDs)) >= 2 {
		return EvidenceTierReproduced
	}
	return EvidenceTierObserved
}

func EvidenceTierRank(tier string) int {
	switch tier {
	case EvidenceTierRecordedTraffic:
		return 3
	case EvidenceTierReproduced:
		return 2
	default:
		return 1
	}
}

func StrongEvidenceTier(tier string) bool { return EvidenceTierRank(tier) >= 2 }

// CanonicalFindingKey groups repeated observations of the same vulnerability
// without relying on a lab-specific oracle. HTTP findings use CWE family plus
// method and a templated route. Non-HTTP findings fall back to CWE/class, bound
// assets, and a stable title signature. The version prefix permits later tuning.
func CanonicalFindingKey(in RecordFindingInput) string {
	class := canonicalFindingClass(in.VulnClass)
	method, surface := canonicalFindingSurface(in.Name + "\n" + in.Summary)
	evidenceMethod, evidenceSurface := canonicalFindingSurface(in.Evidence)
	if surface == "" || (method == "ANY" && evidenceSurface == surface && evidenceMethod != "ANY") {
		method, surface = evidenceMethod, evidenceSurface
	}
	assets := append([]int64(nil), in.AssetIDs...)
	sort.Slice(assets, func(i, j int) bool { return assets[i] < assets[j] })
	assetParts := make([]string, 0, len(assets))
	for _, id := range assets {
		if id > 0 {
			assetParts = append(assetParts, strconv.FormatInt(id, 10))
		}
	}
	identity := class + "|" + method + "|" + surface + "|" + strings.Join(assetParts, ",")
	if surface == "" {
		identity += "|" + canonicalFindingTitle(in.Name, in.Summary)
	}
	sum := sha256.Sum256([]byte(identity))
	return findingSemanticKeyVersion + ":" + hex.EncodeToString(sum[:])
}

func canonicalFindingClass(class string) string {
	matches := findingCWEPattern.FindAllStringSubmatch(class, -1)
	if len(matches) > 0 {
		set := map[string]bool{}
		for _, match := range matches {
			set[semanticCWEClass(match[1])] = true
		}
		out := make([]string, 0, len(set))
		for cwe := range set {
			out = append(out, cwe)
		}
		sort.Strings(out)
		return strings.Join(out, "+")
	}
	normalized := strings.Join(findingWords.FindAllString(strings.ToLower(class), -1), "-")
	for _, alias := range []struct {
		class string
		terms []string
	}{
		{"access-control", []string{"idor", "bola", "broken-object-level-authorization", "broken-access-control", "authorization-bypass", "horizontal-privilege-escalation", "vertical-privilege-escalation"}},
		{"authentication", []string{"authentication-bypass", "improper-authentication", "weak-authentication"}},
		{"sql-injection", []string{"sqli", "sql-injection"}},
		{"cross-site-scripting", []string{"xss", "cross-site-scripting"}},
		{"server-side-request-forgery", []string{"ssrf", "server-side-request-forgery"}},
		{"path-traversal", []string{"directory-traversal", "path-traversal"}},
		{"command-injection", []string{"os-command-injection", "command-injection", "rce"}},
		{"cross-site-request-forgery", []string{"csrf", "cross-site-request-forgery"}},
	} {
		for _, term := range alias.terms {
			if normalized == term || strings.Contains(normalized, term) {
				return alias.class
			}
		}
	}
	return normalized
}

func semanticCWEClass(number string) string {
	switch number {
	case "22", "23", "36":
		return "path-traversal"
	case "77", "78":
		return "command-injection"
	case "79":
		return "cross-site-scripting"
	case "89":
		return "sql-injection"
	case "287", "288", "306":
		return "authentication"
	case "352":
		return "cross-site-request-forgery"
	case "639", "862", "863":
		return "access-control"
	case "918":
		return "server-side-request-forgery"
	default:
		return "cwe-" + number
	}
}

func canonicalFindingSurface(text string) (method, surface string) {
	if match := findingHTTPPattern.FindStringSubmatch(text); len(match) == 3 {
		return strings.ToUpper(match[1]), normalizeFindingPath(match[2])
	}
	if match := findingPathPattern.FindStringSubmatch(text); len(match) == 2 {
		return "ANY", normalizeFindingPath(match[1])
	}
	return "", ""
}

func normalizeFindingPath(raw string) string {
	if parsed, err := url.Parse(strings.TrimRight(raw, ".,;:)")); err == nil && parsed.Path != "" {
		raw = parsed.Path
	}
	parts := strings.Split(raw, "/")
	for i, part := range parts {
		if findingIDSegment.MatchString(part) {
			parts[i] = "{id}"
		}
	}
	return strings.ToLower(strings.Join(parts, "/"))
}

func canonicalFindingTitle(name, summary string) string {
	words := findingWords.FindAllString(strings.ToLower(strings.TrimSpace(name+" "+summary)), -1)
	stop := map[string]bool{"a": true, "an": true, "and": true, "the": true, "to": true, "via": true, "allows": true, "allow": true, "can": true, "with": true, "without": true, "of": true, "in": true, "on": true, "for": true}
	set := map[string]bool{}
	for _, word := range words {
		if len(word) > 2 && !stop[word] && !findingCWEPattern.MatchString(word) {
			set[word] = true
		}
	}
	out := make([]string, 0, len(set))
	for word := range set {
		out = append(out, word)
	}
	sort.Strings(out)
	if len(out) > 12 {
		out = out[:12]
	}
	return strings.Join(out, "-")
}

func uniqueStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, item := range in {
		item = strings.TrimSpace(item)
		if item != "" && !seen[item] {
			seen[item] = true
			out = append(out, item)
		}
	}
	return out
}

// backfillFindingSemantics upgrades existing databases without discarding any
// historical observation. Earliest occurrence wins as the canonical record.
func (d *DB) backfillFindingSemantics() error {
	tx, err := d.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := backfillFindingSemanticsTx(tx, 0); err != nil {
		return err
	}
	return tx.Commit()
}

// backfillFindingSemanticsTx also supports an individual restored task. A zero
// task ID upgrades the entire live findings table during startup.
func backfillFindingSemanticsTx(tx *sql.Tx, taskID int64) error {
	rows, err := tx.Query(`SELECT f.id, f.task_id, f.vulnclass, f.name, f.severity, f.summary,
f.evidence, f.worker, f.asset_ids,
(SELECT count(*) FROM finding_traffic_bindings b WHERE b.finding_id=f.id)
FROM findings f WHERE $1=0 OR f.task_id=$1 ORDER BY f.task_id NULLS LAST, f.id`, taskID)
	if err != nil {
		return err
	}
	type row struct {
		id, taskID                                       int64
		class, name, severity, summary, evidence, worker string
		assets                                           []int64
		traffic                                          int
	}
	var all []row
	for rows.Next() {
		var item row
		var taskID sql.NullInt64
		var assetsJSON []byte
		if err := rows.Scan(&item.id, &taskID, &item.class, &item.name, &item.severity, &item.summary, &item.evidence, &item.worker, &assetsJSON, &item.traffic); err != nil {
			rows.Close()
			return err
		}
		if taskID.Valid {
			item.taskID = taskID.Int64
		} else {
			item.taskID = -item.id // deleted-task findings never merge with one another
		}
		_ = json.Unmarshal(assetsJSON, &item.assets)
		all = append(all, item)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	if err := rows.Err(); err != nil {
		return err
	}
	roots := map[string]int64{}
	for _, item := range all {
		key := CanonicalFindingKey(RecordFindingInput{VulnClass: item.class, Name: item.name, Severity: item.severity, Summary: item.summary, Evidence: item.evidence, Worker: item.worker, AssetIDs: item.assets})
		group := strconv.FormatInt(item.taskID, 10) + ":" + key
		root := roots[group]
		if root == 0 {
			roots[group] = item.id
		}
		tier := EvidenceTierObserved
		if item.traffic > 0 {
			tier = EvidenceTierRecordedTraffic
		}
		if _, err := tx.Exec(`UPDATE findings SET canonical_key=$2, duplicate_of_id=NULLIF($3,0),
evidence_tier=CASE WHEN evidence_tier='recorded_traffic' THEN evidence_tier ELSE $4 END,
status=CASE WHEN $3>0 AND status='pending' THEN 'duplicate' ELSE status END
WHERE id=$1`, item.id, key, root, tier); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE exploration_nodes SET payload=payload || jsonb_build_object(
'canonical_key',$2::text,
'duplicate_of_finding_id',NULLIF($3,0),
'evidence',CASE WHEN jsonb_typeof(payload->'evidence')='object' THEN payload->'evidence' ELSE '{}'::jsonb END || jsonb_build_object('tier',$4::text))
WHERE id=(SELECT node_id FROM findings WHERE id=$1)`, item.id, key, root, tier); err != nil {
			return err
		}
	}
	return nil
}
