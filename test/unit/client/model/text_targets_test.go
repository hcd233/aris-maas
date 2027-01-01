package model_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/bytedance/sonic"
	"github.com/pelletier/go-toml/v2"

	"github.com/hcd233/aris-maas/internal/client/model"
)

func TestClaudeCodeWrite_EnvAndOneMSuffix(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	target := model.ClaudeCodeTarget{}
	if err := target.Write(path, "https://aris.example.com", "sk-test", fixtureModels); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{"ANTHROPIC_BASE_URL", "ANTHROPIC_AUTH_TOKEN", "sonnet[1m]"} {
		if !strings.Contains(s, want) {
			t.Fatalf("claude settings.json missing %s:\n%s", want, s)
		}
	}
	// gpt-4o context=128K 不加 [1m]
	if strings.Contains(s, "gpt-4o[1m]") {
		t.Fatalf("1M suffix must only apply to >=1M context models:\n%s", s)
	}
	// base URL 必须带 Anthropic 协议分区前缀，且不能带 /v1：Claude Code 会在 base 之后
	// 再追加 /v1/messages，缺前缀会打到不存在的 {host}/v1/messages，多一段则打到
	// {host}/api/anthropic/v1/v1/messages（均实测 404）。
	var cfg map[string]any
	if err := sonic.Unmarshal(data, &cfg); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	env, ok := cfg["env"].(map[string]any)
	if !ok {
		t.Fatalf("settings.json missing env block:\n%s", s)
	}
	if got := env["ANTHROPIC_BASE_URL"]; got != "https://aris.example.com/api/anthropic" {
		t.Fatalf("ANTHROPIC_BASE_URL must be host + /api/anthropic (Claude Code appends /v1/messages), got %v", got)
	}
}

func TestClaudeCodeWrite_MergesExistingEnv(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	existing := `{"permissions":{"allow":["Bash"]},"env":{"ANTROPIC_BASE_URL":"https://old"}}`
	if err := os.WriteFile(path, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}
	target := model.ClaudeCodeTarget{}
	if err := target.Write(path, "https://aris.example.com", "sk-test", fixtureModels); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	s := string(data)
	if !strings.Contains(s, `"allow"`) || !strings.Contains(s, "aris.example.com") {
		t.Fatalf("existing settings must be preserved with env merged:\n%s", s)
	}
}

func TestCodexWritePreservesProjectTables(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.toml")
	const old = `["model_providers".'aris-mass'] # obsolete
name = 'Old'
notes = """
[profiles.fake]
model = "obsolete"
"""
`
	const project = `[projects."/Users/test/demo [1]"] # keep
trust_level = "trusted"
instructions = '''
[model_providers.aris-proxy]
model = "keep"
'''

[[tools.'custom/path']]
enabled = true`
	putConfig(t, path, old+project)
	if err := (model.CodexTarget{}).Write(path, gateway, "test-key", fixtureModels[:1]); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || !strings.Contains(string(data), project) || strings.Contains(string(data), "obsolete") {
		t.Fatalf("provider rewrite damaged adjacent tables: %v\n%s", err, data)
	}
}

func TestCodexWritePreservesEscapedModel(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.toml")
	putConfig(t, path, `model = 'team\model' # local
[memories]
generate_memories = true`)
	if err := (model.CodexTarget{}).Write(path, gateway, "test-key", fixtureModels[:1]); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Memories struct {
			ExtractModel string `toml:"extract_model"`
		} `toml:"memories"`
	}
	if err := toml.Unmarshal(data, &cfg); err != nil || cfg.Memories.ExtractModel != `team\model` {
		t.Fatalf("invalid exported memory model: %v\n%s", err, data)
	}
}

func TestCodexWriteMigratesQuotedProfileValues(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.toml")
	putConfig(t, path, `[model_providers."aris-mass"]
name = "Old"
[profiles.work]
model_provider = """aris-mass""" # keep
[profiles.local]
"model_provider" = "aris-\u0070roxy" # escaped
[profiles.remote]
model_provider = """
aris-mass""" # multiline
notes = "aris-mass"`)
	if err := (model.CodexTarget{}).Write(path, gateway, "test-key", fixtureModels[:1]); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cfg struct {
		Profiles map[string]struct {
			Provider string `toml:"model_provider"`
		}
	}
	if err := toml.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"work", "local", "remote"} {
		if cfg.Profiles[name].Provider != "aris-maas" {
			t.Fatalf("profile %s still refers to an old provider:\n%s", name, data)
		}
	}
	for _, want := range []string{"# keep", "# escaped", "# multiline", `notes = "aris-mass"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("lost %q in profile migration:\n%s", want, data)
		}
	}
}

func TestCodexWriteRejectsConflictingInlineProvider(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.toml")
	const inline = `model_providers = { "aris-maas" = { name = "Mine" } }`
	putConfig(t, path, inline)
	if err := (model.CodexTarget{}).Write(path, gateway, "test-key", fixtureModels[:1]); err == nil {
		t.Fatal("export must not reopen an inline provider table")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != inline {
		t.Fatal("conflicting inline provider should remain unchanged")
	}
}

func TestCodexWriteRejectsBrokenTable(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.toml")
	const broken = `[model_providers.'aris-mass']
name = 'Old'
[projects."/Users/test/demo]
trust_level = "trusted"`
	putConfig(t, path, broken)
	if err := (model.CodexTarget{}).Write(path, gateway, "test-key", fixtureModels[:1]); err == nil {
		t.Fatal("expected malformed TOML to abort export")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != broken {
		t.Fatal("malformed configuration should remain unchanged")
	}
}

func TestCodexWrite_RootAndProviderBlocks(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	stale := "model = \"old-model\"\nmodel_provider = \"old\"\n\n[model_providers.\"aris-maas\"]\nname = \"Old\"\nbase_url = \"https://old\"\n"
	if err := os.WriteFile(path, []byte(stale), 0o600); err != nil {
		t.Fatal(err)
	}
	target := model.CodexTarget{}
	if err := target.Write(path, "https://aris.example.com", "sk-test", fixtureModels[:1]); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	for _, want := range []string{
		`[model_providers."aris-maas"]`,
		`wire_api = "responses"`,
		`experimental_bearer_token`,
		`model_context_window`,
		// base URL 必须带 OpenAI 协议分区前缀：Codex 会在 base 之后追加 /responses，
		// 缺前缀会打到不存在的 {host}/responses。
		`base_url = "https://aris.example.com/api/openai/v1"`,
	} {
		if !strings.Contains(s, want) {
			t.Fatalf("codex config.toml missing %q:\n%s", want, s)
		}
	}
	if strings.Contains(s, `model = "old-model"`) || strings.Contains(s, `model_provider = "old"`) {
		t.Fatalf("codex stale root model keys not cleaned:\n%s", s)
	}
	// 旧同名 provider 段应被清理
	count := strings.Count(s, `[model_providers."aris-maas"]`)
	if count != 1 {
		t.Fatalf("expected exactly one aris-maas provider block, got %d:\n%s", count, s)
	}
}

func TestCodexWrite_RepairsNestedRootKeysAndDuplicatedMemories(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	// 回放故障现场：root 键被旧版写进了 [model_providers."deepseek"] 段，[memories] 表头逐次导出累积。
	// Codex 读取时报 `duplicate key`，整份配置不可用。
	broken := strings.Join([]string{
		`notify = ["x"]`,
		`model_reasoning_effort = "max"`,
		"",
		"[features]",
		"memories = true",
		"",
		`[model_providers."deepseek"]`,
		`name = "DeepSeek"`,
		`model = "gpt-4o"`,
		`model_provider = "stale-provider"`,
		"",
		"[memories]",
		"[memories]",
		"generate_memories = true",
		`extract_model = "gpt-4o"`,
		`consolidation_model = "gpt-4o"`,
		"",
		`[model_providers."aris-maas"]`,
		`name = "Old"`,
		"",
	}, "\n")
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}

	target := model.CodexTarget{}
	outputs := make([]string, 0, 3)
	for range 3 { // 反复导出必须稳定：旧实现每导一次就多一个 [memories] 表头和一个 root 块
		if err := target.Write(path, "https://aris.example.com", "sk-test", fixtureModels[:1]); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		outputs = append(outputs, string(data))
	}
	for i, got := range outputs[1:] {
		if got != outputs[0] {
			t.Fatalf("write #%d differs from #1:\n--- #1 ---\n%s\n--- #%d ---\n%s", i+2, outputs[0], i+2, got)
		}
	}

	got := outputs[0]
	if n := strings.Count(got, "[memories]"); n != 1 {
		t.Fatalf("expected exactly one [memories] table, got %d:\n%s", n, got)
	}
	if n := strings.Count(got, `[model_providers."aris-maas"]`); n != 1 {
		t.Fatalf("expected exactly one aris-maas provider block, got %d:\n%s", n, got)
	}
	if !strings.Contains(got, `name = "DeepSeek"`) || !strings.Contains(got, "generate_memories = true") {
		t.Fatalf("unrelated config must be preserved:\n%s", got)
	}
	// root 键必须唯一且位于首个表头之前，否则 TOML 会把它们归入上一个表（旧实现正是落进了 provider 段）
	lines := strings.Split(got, "\n")
	firstTable := len(lines)
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "[") {
			firstTable = i
			break
		}
	}
	for _, key := range []string{"model", "model_provider", "model_context_window"} {
		n := 0
		for i, line := range lines {
			if !strings.HasPrefix(strings.TrimSpace(line), key+" = ") {
				continue
			}
			n++
			if i > firstTable {
				t.Fatalf("root key %s must precede the first table header (line %d):\n%s", key, i, got)
			}
		}
		if n != 1 {
			t.Fatalf("expected exactly one root key %s, got %d:\n%s", key, n, got)
		}
	}
}

// 回放：旧版把 root 块写进「最后一张非 provider 表」（这里是 [features]），连导两次后表内有两份
// 同名键。只清理 model_providers.* 的实现会漏掉这类布局，Codex 依旧报 duplicate key。
func TestCodexWrite_RepairsRootKeysInForeignTailTable(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	broken := strings.Join([]string{
		`notify = ["x"]`,
		"",
		"[features]",
		"memories = true",
		`model = "stale-model"`,
		`model_provider = "stale-provider"`,
		"model_context_window = 100000",
		"",
		`model = "stale-model"`,
		`model_provider = "stale-provider"`,
		"model_context_window = 100000",
		"",
		`[model_providers."aris-maas"]`,
		`name = "Old"`,
	}, "\n")
	if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
		t.Fatal(err)
	}

	target := model.CodexTarget{}
	outputs := make([]string, 0, 3)
	for range 3 {
		if err := target.Write(path, "https://aris.example.com", "sk-test", fixtureModels[:1]); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		outputs = append(outputs, string(data))
	}
	for i, got := range outputs[1:] {
		if got != outputs[0] {
			t.Fatalf("write #%d differs from #1:\n--- #1 ---\n%s\n--- #%d ---\n%s", i+2, outputs[0], i+2, got)
		}
	}

	got := outputs[0]
	if strings.Contains(got, "stale-model") || strings.Contains(got, "stale-provider") {
		t.Fatalf("stale root keys must be dropped from every non-profiles table:\n%s", got)
	}
	if !strings.Contains(got, "memories = true") || !strings.Contains(got, `notify = ["x"]`) {
		t.Fatalf("unrelated config must be preserved:\n%s", got)
	}
	if n := strings.Count(got, `[model_providers."aris-maas"]`); n != 1 {
		t.Fatalf("expected exactly one aris-maas provider block, got %d:\n%s", n, got)
	}
}

// [profiles.*] 内的 model / model_provider 是 Codex 的合法用法，必须原样保留。
func TestCodexWrite_KeepsProfileModelKeys(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	existing := strings.Join([]string{
		`model = "old-model"`,
		"",
		"[profiles.work]",
		`model = "gpt-5"`,
		`model_provider = "openai"`,
		"",
		"[features]",
		"memories = true",
	}, "\n")
	if err := os.WriteFile(path, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}

	target := model.CodexTarget{}
	if err := target.Write(path, "https://aris.example.com", "sk-test", fixtureModels[:1]); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{`model = "gpt-5"`, `model_provider = "openai"`, "memories = true"} {
		if !strings.Contains(got, want) {
			t.Fatalf("profile config %q must be preserved:\n%s", want, got)
		}
	}
	if strings.Contains(got, "old-model") {
		t.Fatalf("stale root model key not cleaned:\n%s", got)
	}
}

// 多行字符串里的同形行属于用户文本，不能按配置文件行剔除。
func TestCodexWrite_KeepsRootLikeKeysInsideMultilineString(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	existing := strings.Join([]string{
		`model = "old-model"`,
		"",
		`[model_providers."deepseek"]`,
		`name = "DeepSeek"`,
		`instructions = """`,
		`model = "keep-me"`,
		`model_provider = "keep-me-too"`,
		`"""`,
	}, "\n")
	if err := os.WriteFile(path, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}

	target := model.CodexTarget{}
	if err := target.Write(path, "https://aris.example.com", "sk-test", fixtureModels[:1]); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	for _, want := range []string{`model = "keep-me"`, `model_provider = "keep-me-too"`, `name = "DeepSeek"`} {
		if !strings.Contains(got, want) {
			t.Fatalf("multiline string content %q must be preserved:\n%s", want, got)
		}
	}
	if strings.Contains(got, "old-model") {
		t.Fatalf("stale root model key not cleaned:\n%s", got)
	}
}

// 表头带尾注释的旧 provider 段同样要识别并替换，不能重复追加。
func TestCodexWrite_ReplacesProviderBlockWithTrailingComment(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	existing := strings.Join([]string{
		`[model_providers."aris-maas"] # 我加的`,
		`name = "Old"`,
		`base_url = "https://old"`,
	}, "\n")
	if err := os.WriteFile(path, []byte(existing), 0o600); err != nil {
		t.Fatal(err)
	}

	target := model.CodexTarget{}
	if err := target.Write(path, "https://aris.example.com", "sk-test", fixtureModels[:1]); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if n := strings.Count(got, `[model_providers."aris-maas"]`); n != 1 {
		t.Fatalf("expected exactly one aris-maas provider block, got %d:\n%s", n, got)
	}
	if strings.Contains(got, `name = "Old"`) {
		t.Fatalf("stale provider block not replaced:\n%s", got)
	}
}

// 品牌升级：旧 [model_providers."aris-proxy"] 段必须在导出时清理，只留新段。
func TestCodexWrite_MigratesLegacyProvider(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "config.toml")
	legacy := `notify = ["x"]
[model_providers."aris-proxy"]
name = "Old"
[model_providers.aris-mass]
name = "Previous"
[profiles.work]
model_provider = "aris-mass" # keep
[profiles.home]
"model_provider" = 'aris-mass'
`
	if err := os.WriteFile(path, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (model.CodexTarget{}).Write(path, "https://aris.example.com", "sk-test", fixtureModels[:1]); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	if strings.Contains(s, `[model_providers."aris-proxy"]`) || strings.Contains(s, "aris-mass") {
		t.Fatalf("legacy provider block must be removed:\n%s", s)
	}
	if got := strings.Count(s, `[model_providers."aris-maas"]`); got != 1 {
		t.Fatalf("expected exactly one aris-maas provider block, got %d:\n%s", got, s)
	}
	if !strings.Contains(s, `model_provider = "aris-maas" # keep`) ||
		!strings.Contains(s, `"model_provider" = 'aris-maas'`) {
		t.Fatal("profile references a retired provider")
	}
	if strings.Count(s, `model_provider = "aris-maas"`) != 2 {
		t.Fatalf("root model_provider must point at the new id:\n%s", s)
	}
	if !strings.Contains(s, `notify = ["x"]`) {
		t.Fatalf("unmanaged root keys must be preserved:\n%s", s)
	}
}
