package model_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/client/model"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

func piProviderModels(t *testing.T, path string) (provider map[string]any, models []any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var root map[string]any
	if err := sonic.Unmarshal(data, &root); err != nil {
		t.Fatalf("invalid models.json: %v", err)
	}
	providers, ok := root["providers"].(map[string]any)
	if !ok {
		t.Fatalf("missing providers: %v", root)
	}
	provider, ok = providers[constant.ProjectName].(map[string]any)
	if !ok {
		t.Fatalf("missing %s provider: %v", constant.ProjectName, providers)
	}
	models, ok = provider["models"].([]any)
	if !ok {
		t.Fatalf("missing models list: %v", provider)
	}
	return provider, models
}

func TestPiUpsertDuplicateSemantics(t *testing.T) {
	t.Parallel()

	t.Run("existing duplicate ids replace last occurrence only", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "models.json")
		putConfig(t, path, `{"providers":{"aris-maas":{"baseUrl":"https://old.example.com","models":[
			{"id":"mine","name":"UserMine","custom":"keep"},
			{"id":"dup","name":"first-stale"},
			{"id":"other","name":"other-stale"},
			{"id":"dup","name":"last-stale"}
		]}}}`)
		models := []api.ClientModel{
			{Alias: "dup", ContextLength: 64000, MaxOutputTokens: 8192, Capabilities: []string{"text"}},
		}
		if err := (model.PiTarget{}).Write(path, gateway, "sk-test", models); err != nil {
			t.Fatal(err)
		}
		provider, entries := piProviderModels(t, path)
		if provider["baseUrl"] != gateway+"/api/openai/v1" {
			t.Fatalf("baseUrl not refreshed: %v", provider["baseUrl"])
		}
		if len(entries) != 4 {
			t.Fatalf("expected 4 entries, got %d: %v", len(entries), entries)
		}
		mine := entries[0].(map[string]any)
		firstDup := entries[1].(map[string]any)
		lastDup := entries[3].(map[string]any)
		if mine["name"] != "UserMine" || mine["custom"] != "keep" {
			t.Fatalf("user model fields not preserved: %v", mine)
		}
		if firstDup["name"] != "first-stale" {
			t.Fatalf("first duplicate must be untouched when last index wins: %v", firstDup)
		}
		if lastDup["contextWindow"] != float64(64000) || lastDup["maxTokens"] != float64(8192) {
			t.Fatalf("last duplicate must be refreshed in place: %v", lastDup)
		}
	})

	t.Run("absent selected duplicate aliases append twice", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "models.json")
		putConfig(t, path, `{"providers":{"aris-maas":{"models":[{"id":"mine","name":"UserMine"}]}}}`)
		models := []api.ClientModel{
			{Alias: "new", ContextLength: 100000},
			{Alias: "new", ContextLength: 200000},
		}
		if err := (model.PiTarget{}).Write(path, gateway, "sk-test", models); err != nil {
			t.Fatal(err)
		}
		_, entries := piProviderModels(t, path)
		if len(entries) != 3 {
			t.Fatalf("Pi must append both new duplicates without updating index, got %d: %v", len(entries), entries)
		}
		first := entries[1].(map[string]any)
		second := entries[2].(map[string]any)
		if first["id"] != "new" || first["contextWindow"] != float64(100000) ||
			second["id"] != "new" || second["contextWindow"] != float64(200000) {
			t.Fatalf("appended order or values mismatch: %v", entries)
		}
	})
}

func TestQoderUpsertDuplicateSemantics(t *testing.T) {
	t.Parallel()
	baseURL := gateway + "/api/openai/v1"

	t.Run("existing duplicate model names replace last occurrence only", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "settings.json")
		putConfig(t, path, `{"providers":{"qoder-custom-dup":{"baseUrl":"`+baseURL+`","model":"mine","models":[
			{"model":"mine","displayName":"UserMine"},
			{"model":"dup","displayName":"first-stale"},
			{"model":"dup","displayName":"last-stale"}
		]}}}`)
		models := []api.ClientModel{
			{Alias: "dup", ContextLength: 64000, MaxOutputTokens: 8192, Capabilities: []string{"text"}},
		}
		if err := (model.QoderTarget{}).Write(path, gateway, "sk-test", models); err != nil {
			t.Fatal(err)
		}
		root := readQoderSettings(t, path)
		_, provider := findQoderProvider(t, root["providers"].(map[string]any))
		entries := provider["models"].([]any)
		if len(entries) != 3 {
			t.Fatalf("expected 3 entries, got %d: %v", len(entries), entries)
		}
		if entries[0].(map[string]any)["displayName"] != "UserMine" ||
			entries[1].(map[string]any)["displayName"] != "first-stale" {
			t.Fatalf("earlier entries must remain untouched: %v", entries)
		}
		if entries[2].(map[string]any)["contextWindow"] != float64(64000) {
			t.Fatalf("last duplicate must be refreshed: %v", entries[2])
		}
		if provider["model"] != "mine" {
			t.Fatalf("existing default model must be preserved: %v", provider["model"])
		}
	})

	t.Run("appended duplicate updates index and default model membership", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "settings.json")
		putConfig(t, path, `{"providers":{"qoder-custom-dup":{"baseUrl":"`+baseURL+`","model":"fresh","models":[
			{"model":"mine","displayName":"UserMine"}
		]}}}`)
		models := []api.ClientModel{
			{Alias: "other", ContextLength: 128000},
			{Alias: "fresh", ContextLength: 100000},
			{Alias: "fresh", ContextLength: 200000},
		}
		if err := (model.QoderTarget{}).Write(path, gateway, "sk-test", models); err != nil {
			t.Fatal(err)
		}
		root := readQoderSettings(t, path)
		_, provider := findQoderProvider(t, root["providers"].(map[string]any))
		entries := provider["models"].([]any)
		if len(entries) != 3 {
			t.Fatalf("Qoder must record appended index so duplicate replaces in place, got %d: %v", len(entries), entries)
		}
		last := entries[2].(map[string]any)
		if last["model"] != "fresh" || last["contextWindow"] != float64(200000) {
			t.Fatalf("second duplicate must overwrite the appended entry: %v", last)
		}
		if provider["model"] != "fresh" {
			t.Fatalf("default model must see appended alias via updated index, got %v", provider["model"])
		}
	})
}

func TestModelEditJSONRootAndErrorEdges(t *testing.T) {
	t.Parallel()

	targets := []struct {
		name   string
		target model.Target
	}{
		{"pi", model.PiTarget{}},
		{"opencode", model.OpenCodeTarget{}},
		{"qoder", model.QoderTarget{}},
		{"claude-code", model.ClaudeCodeTarget{}},
	}

	for _, tc := range targets {
		t.Run(tc.name+" invalid or non-object root fails without writing", func(t *testing.T) {
			t.Parallel()
			for _, bad := range []string{"[1,2]", `"plain"`, "{broken"} {
				home := t.TempDir()
				path := tc.target.ConfigPaths(home)[0]
				putConfig(t, path, "{}")
				choices, err := model.InspectTarget(tc.target, home, gateway)
				if err != nil || len(choices) != 1 {
					t.Fatalf("inspect: %v (%d)", err, len(choices))
				}
				putConfig(t, path, bad)
				plan := model.ExportPlan{Connections: choices, Models: fixtureModels}
				if _, err := plan.Apply("sk-test"); !errors.Is(err, ierr.ErrDTOUnmarshal) {
					t.Fatalf("input %q: expected ErrDTOUnmarshal, got %v", bad, err)
				}
				if got := string(mustReadFile(t, path)); got != bad {
					t.Fatalf("failed prepare must not touch file: %q", got)
				}
			}
		})

		t.Run(tc.name+" null root becomes empty object", func(t *testing.T) {
			t.Parallel()
			home := t.TempDir()
			path := tc.target.ConfigPaths(home)[0]
			putConfig(t, path, "null")
			choices, err := model.InspectTarget(tc.target, home, gateway)
			if err != nil || len(choices) != 1 {
				t.Fatalf("inspect: %v (%d)", err, len(choices))
			}
			plan := model.ExportPlan{Connections: choices, Models: fixtureModels}
			if _, err := plan.Apply("sk-test"); err != nil {
				t.Fatalf("null root should be treated as empty object: %v", err)
			}
			var cfg map[string]any
			if err := sonic.Unmarshal(mustReadFile(t, path), &cfg); err != nil || cfg == nil {
				t.Fatalf("written config must be JSON object: %v %v", cfg, err)
			}
		})
	}
}

func mustReadFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestLegacyBrandMigrationWithRefactoredUpsert(t *testing.T) {
	t.Parallel()

	t.Run("pi legacy provider migrates then upserts without losing user models", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "models.json")
		putConfig(t, path, `{"providers":{"aris-mass":{"models":[
			{"id":"keep","name":"KeepMe","custom":"yes"},
			{"id":"dup","name":"old"}
		]}}}`)
		models := []api.ClientModel{
			{Alias: "dup", ContextLength: 123456, MaxOutputTokens: 4096, Capabilities: []string{"text"}},
		}
		if err := (model.PiTarget{}).Write(path, gateway, "sk-test", models); err != nil {
			t.Fatal(err)
		}
		data := mustReadFile(t, path)
		var root map[string]any
		if err := sonic.Unmarshal(data, &root); err != nil {
			t.Fatal(err)
		}
		providers := root["providers"].(map[string]any)
		if _, exists := providers[constant.LegacyProjectName]; exists {
			t.Fatalf("legacy provider key must be migrated away: %v", providers)
		}
		provider := providers[constant.ProjectName].(map[string]any)
		entries := provider["models"].([]any)
		if len(entries) != 2 {
			t.Fatalf("expected keep + refreshed dup (2 entries), got %d: %v", len(entries), entries)
		}
		keep := entries[0].(map[string]any)
		dup := entries[1].(map[string]any)
		if keep["id"] != "keep" || keep["custom"] != "yes" {
			t.Fatalf("migrated user model must keep custom fields: %v", keep)
		}
		if dup["id"] != "dup" || dup["contextWindow"] != float64(123456) {
			t.Fatalf("dup model must be refreshed in place after migration: %v", dup)
		}
	})

	t.Run("opencode legacy provider and top-level model prefixes migrate before upsert", func(t *testing.T) {
		t.Parallel()
		path := filepath.Join(t.TempDir(), "opencode.json")
		putConfig(t, path, `{"model":"aris-mass/keep","small_model":"aris-mass/keep","providers":{"aris-mass":{"models":{
			"keep":{"name":"Keep"}
		}}}}`)
		models := []api.ClientModel{
			{Alias: "keep", ContextLength: 50000, MaxOutputTokens: 2048, Capabilities: []string{"text"}},
		}
		if err := (model.OpenCodeTarget{}).Write(path, gateway, "sk-test", models); err != nil {
			t.Fatal(err)
		}
		var cfg map[string]any
		if err := sonic.Unmarshal(mustReadFile(t, path), &cfg); err != nil {
			t.Fatal(err)
		}
		wantModel := constant.ProjectName + "/keep"
		if cfg["model"] != wantModel || cfg["small_model"] != wantModel {
			t.Fatalf("top-level model refs must rewrite legacy prefix: %v %v", cfg["model"], cfg["small_model"])
		}
		providers := cfg["providers"].(map[string]any)
		if _, exists := providers[constant.LegacyProjectName]; exists {
			t.Fatalf("legacy opencode provider key must be removed: %v", providers)
		}
		provider := providers[constant.ProjectName].(map[string]any)
		if _, ok := provider["models"].(map[string]any)["keep"]; !ok {
			t.Fatalf("migrated opencode model keep must exist: %v", provider["models"])
		}
	})
}
