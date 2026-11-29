package server

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Aporixa/elenxa/knowledge"
)

type benchmarkRuntimeManifest struct {
	PromptDigests     map[string]string `json:"prompt_digests"`
	EnabledSkills     []string          `json:"enabled_skills"`
	SkillDigests      map[string]string `json:"skill_digests"`
	EnabledTools      []string          `json:"enabled_tools"`
	ToolDigests       map[string]string `json:"tool_digests"`
	EnabledMCPs       []string          `json:"enabled_mcps"`
	MCPDigests        map[string]string `json:"mcp_digests"`
	BuildVersion      string            `json:"build_version"`
	KnowledgeVersion  string            `json:"knowledge_version"`
	KnowledgeDigest   string            `json:"knowledge_digest"`
	WorkerConcurrency int               `json:"worker_concurrency"`
}

func (s *Server) benchmarkManifest(w http.ResponseWriter, _ *http.Request) {
	manifest := benchmarkRuntimeManifest{BuildVersion: BuildVersion, PromptDigests: map[string]string{}, EnabledSkills: []string{}, SkillDigests: map[string]string{}, EnabledTools: []string{}, ToolDigests: map[string]string{}, EnabledMCPs: []string{}, MCPDigests: map[string]string{}}
	if s.m == nil || s.m.pg == nil {
		writeErr(w, http.StatusServiceUnavailable, "runtime database unavailable")
		return
	}
	agents, err := s.m.pg.ListAgents()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	for _, a := range agents {
		if !a.Enabled {
			continue
		}
		prompt, err := s.m.pg.CurrentPrompt(a.ID)
		if err != nil {
			writeErr(w, 500, err.Error())
			return
		}
		digest := sha256.Sum256([]byte(prompt))
		manifest.PromptDigests[a.Key] = "sha256:" + hex.EncodeToString(digest[:])
		if a.Key == "worker" {
			manifest.EnabledSkills, _ = s.m.pg.AgentSkillNames(a.ID)
		}
	}
	for _, name := range manifest.EnabledSkills {
		digest, err := digestSkillDirectory(s.skillDir, name)
		if err != nil {
			writeErr(w, 500, fmt.Sprintf("digest skill %s: %v", name, err))
			return
		}
		manifest.SkillDigests[name] = digest
	}
	catalog, err := knowledge.Builtin()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	manifest.KnowledgeVersion, manifest.KnowledgeDigest = catalog.Identity()
	tools, err := s.m.pg.ListTools()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	for _, tool := range tools {
		if tool.Enabled {
			manifest.EnabledTools = append(manifest.EnabledTools, tool.Key)
			manifest.ToolDigests[tool.Key] = digestJSON(map[string]any{"description": tool.Description, "schema": tool.Schema, "agents": tool.Agents, "kind": tool.Kind, "exec": tool.Exec, "deferred": tool.Deferred})
		}
	}
	mcps, err := s.m.pg.ListMCP()
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	for _, mcp := range mcps {
		if !mcp.Enabled {
			continue
		}
		manifest.EnabledMCPs = append(manifest.EnabledMCPs, mcp.Name)
		manifest.MCPDigests[mcp.Name] = digestJSON(map[string]any{"transport": mcp.Transport, "command": mcp.Command, "args": mcp.Args, "env": mcp.Env, "url": mcp.URL, "insecure": mcp.Insecure, "tools": mcp.Tools})
	}
	sort.Strings(manifest.EnabledSkills)
	sort.Strings(manifest.EnabledTools)
	sort.Strings(manifest.EnabledMCPs)
	manifest.WorkerConcurrency = s.m.Workers()
	writeJSON(w, 200, manifest)
}

func digestJSON(value any) string {
	raw, _ := json.Marshal(value)
	digest := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(digest[:])
}

func digestSkillDirectory(root, name string) (string, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return "", err
	}
	dir, err := filepath.Abs(filepath.Join(root, name))
	if err != nil {
		return "", err
	}
	if dir != root && !strings.HasPrefix(dir, root+string(filepath.Separator)) {
		return "", fmt.Errorf("skill path escapes root")
	}
	h := sha256.New()
	files := 0
	err = filepath.WalkDir(dir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(h, filepath.ToSlash(rel)+"\x00"); err != nil {
			return err
		}
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(h, f)
		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
		_, _ = h.Write([]byte{0})
		files++
		return nil
	})
	if err != nil {
		return "", err
	}
	if files == 0 {
		return "", fmt.Errorf("skill directory contains no regular files")
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil)), nil
}
