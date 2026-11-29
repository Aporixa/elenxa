package server

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDigestSkillDirectoryIncludesSupportingFiles(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "test-skill")
	if err := os.MkdirAll(filepath.Join(dir, "references"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("procedure"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "references", "proof.md"), []byte("first"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := digestSkillDirectory(root, "test-skill")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "references", "proof.md"), []byte("second"), 0o644); err != nil {
		t.Fatal(err)
	}
	after, err := digestSkillDirectory(root, "test-skill")
	if err != nil {
		t.Fatal(err)
	}
	if before == after {
		t.Fatal("supporting reference change did not change skill digest")
	}
}

func TestDigestSkillDirectoryRejectsEscape(t *testing.T) {
	if _, err := digestSkillDirectory(t.TempDir(), "../escape"); err == nil {
		t.Fatal("path escape accepted")
	}
}
