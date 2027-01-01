package model

import (
	"bytes"
	"cmp"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
	"github.com/pelletier/go-toml/v2/unstable"

	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

// ─── Claude Code ───

// ClaudeCodeTarget 写入 ~/.claude/settings.json 的 env 块
type ClaudeCodeTarget struct{}

func (ClaudeCodeTarget) Key() string   { return clientModelTargetClaudeCode }
func (ClaudeCodeTarget) Label() string { return clientModelLabelClaudeCode }
func (ClaudeCodeTarget) ConfigPaths(home string) []string {
	return []string{filepath.Join(home, clientModelClaudeCodePath)}
}

// Write merge ANTHROPIC_* env 到 settings.json；context ≥ 1M 的模型 alias 加 [1m] 后缀
func (ClaudeCodeTarget) Write(path, host, apiKey string, models []api.ClientModel) error {
	return writeDefault(ClaudeCodeTarget{}, path, host, apiKey, models)
}

func (b *batch) prepareClaudeCode() error {
	return b.editJSON(func(cfg map[string]any) error {
		host, apiKey, models := b.conn.host, b.apiKey, b.models
		env := childMap(cfg, clientModelKeyEnv)
		// Claude Code 会在 base URL 后追加 /v1/messages，故用不带 /v1 的 ClaudeCodeBaseURLPrefix
		env[claudeEnvBaseURL] = host + constant.ClaudeCodeBaseURLPrefix
		env[claudeEnvAuthToken] = apiKey
		// tier 按 context 由大到小依次分配：opus 最大，sonnet 次之，haiku 最小；模型不足时缺的 tier 不写
		byContext := slices.Clone(models)
		slices.SortStableFunc(byContext, func(a, b api.ClientModel) int { return cmp.Compare(b.ContextLength, a.ContextLength) })
		for tier, key := range constant.ClaudeTierEnvKeys {
			index := slices.Index(constant.ClaudeTierOrder, tier)
			if index < firstIndex || index >= len(byContext) {
				continue
			}
			m := byContext[index]
			alias := m.Alias
			if m.ContextLength >= clientModelOneMContext {
				alias += clientModelClaudeOneMSuffix
			}
			env[key] = alias
		}
		return nil
	})
}

// ─── Codex ───

// CodexTarget 写入 ~/.codex/config.toml（TOML 文本处理）
type CodexTarget struct{}

func (CodexTarget) Key() string   { return clientModelTargetCodex }
func (CodexTarget) Label() string { return clientModelLabelCodex }
func (CodexTarget) ConfigPaths(home string) []string {
	return []string{filepath.Join(home, clientModelCodexPath)}
}

// Write 清理旧 provider/root 配置后写入新的 root 与 provider TOML 块
func (CodexTarget) Write(path, host, apiKey string, models []api.ClientModel) error {
	return writeDefault(CodexTarget{}, path, host, apiKey, models)
}

func (b *batch) prepareCodex() error {
	path, host, apiKey, models := b.conn.Path, b.conn.host, b.apiKey, b.models
	original, err := os.ReadFile(path) //nolint:gosec // path is a fixed config path from caller
	if err != nil && !os.IsNotExist(err) {
		return ierr.Wrap(ierr.ErrInternal, err, i18n.T(msgReadConfigFile))
	}

	var model string
	contextWindow := clientModelDefaultContext
	if len(models) > emptyLength {
		model = models[firstIndex].Alias
		contextWindow = positiveOr(models[firstIndex].ContextLength, clientModelDefaultContext)
	}

	cleaned, err := cleanCodexConfig(original)
	if err != nil {
		return err
	}
	memoryModel := cleaned.memoryModel

	rootBlock := []string{
		tomlModelPrefix + strconv.Quote(model),
		tomlProviderPrefix + strconv.Quote(clientModelProviderID),
		tomlContextPrefix + strconv.Itoa(contextWindow),
	}
	providerBlock := []string{
		tomlProviderStart + strconv.Quote(clientModelProviderID) + tomlTableEnd,
		tomlNamePrefix + strconv.Quote(clientModelLabelArisMaaS),
		tomlBaseURLPrefix + strconv.Quote(host+constant.OpenAIProxyPrefix),
		tomlWireAPI,
		tomlTokenPrefix + strconv.Quote(apiKey),
	}
	memoryBlock := []string{
		tomlExtractPrefix + strconv.Quote(memoryModel),
		tomlConsolidationPrefix + strconv.Quote(memoryModel),
	}

	head := trimTrailingBlank(cleaned.head)
	tail := trimTrailingBlank(cleaned.tail)
	memories := trimTrailingBlank(cleaned.memories)

	var out []string
	// root 键必须写在任何表头之前：TOML 里表头之后的裸键属于该表，写在文件末尾会落进别的表
	out = append(out, head...)
	if len(head) > emptyLength {
		out = append(out, emptyText)
	}
	out = append(out, rootBlock...)
	if len(tail) > emptyLength {
		out = append(out, emptyText)
		out = append(out, tail...)
	}
	if len(memories) > emptyLength {
		out = append(out, emptyText, tomlMemoriesSection)
		out = append(out, memories...)
		out = append(out, memoryBlock...)
	}
	out = append(out, emptyText)
	out = append(out, providerBlock...)

	// 输入可能有待清理的旧重复键，只校验重建结果，避免覆盖内联表等无法重开的配置。
	content := []byte(strings.Join(out, clientModelLF))
	if err := toml.Unmarshal(content, &struct{}{}); err != nil {
		return ierr.New(ierr.ErrDTOUnmarshal, i18n.T(msgDecodeConfigFile))
	}
	return b.add(content)
}

// codexCleanResult 清理后的分区内容
type codexCleanResult struct {
	memoryModel string
	head        []string // 首个表头之前的顶层键行（旧 model* 键已剔除）
	tail        []string // 首个表头起的其余内容（非 profiles 表内的 root 脏键已剔除）
	memories    []string // [memories] 段内容（表头与 extract/consolidation_model 已剔除）
}

// 只移除本工具管理的确切表名，保留路径、数组表和其他 provider。
func codexTable(kind unstable.Kind, keys unstable.Iterator) int {
	if kind != unstable.Table {
		return codexOther
	}
	switch string(keys.Node().Data) {
	case tomlProviders:
		if keys.Next() && keys.IsLast() {
			switch string(keys.Node().Data) {
			case clientModelProviderID, constant.LegacyProjectName, clientModelLegacyProviderID:
				return codexProvider
			}
		}
	case tomlProfiles:
		if !keys.IsLast() {
			return codexProfile
		}
	case tomlMemories:
		if keys.IsLast() {
			return codexMemories
		}
	}
	return codexOther
}

// profile 引用按解码后的值识别，只替换引号内的内容，保留原键名与行尾注释。
func migrateCodexProfile(
	parser *unstable.Parser, key string, value *unstable.Node, lines []string,
) (updated string, endLine int) {
	if key != tomlModelProvider || value.Kind != unstable.String {
		return emptyText, firstIndex
	}
	id := string(value.Data)
	if id != constant.LegacyProjectName && id != clientModelLegacyProviderID {
		return emptyText, firstIndex
	}
	span := parser.Shape(value.Raw)
	raw := string(parser.Raw(value.Raw))
	quotes := raw[:len(raw)-len(strings.TrimLeft(raw, tomlQuotes))]
	prefix := lines[span.Start.Line-indexStep][:span.Start.Column-indexStep]
	suffix := lines[span.End.Line-indexStep][span.End.Column-indexStep:]
	return prefix + quotes + clientModelProviderID + quotes + suffix, span.End.Line
}

// cleanCodexConfig 只解析语法和位置，保留未修改的原文，也允许修复旧版本写入的重复键和表头。
func cleanCodexConfig(data []byte) (codexCleanResult, error) {
	result := codexCleanResult{memoryModel: clientModelDefaultMemoryModel}
	lines := splitLines(string(data))
	section := codexRoot
	cursor := firstIndex
	flush := func(end int) {
		switch section {
		case codexProvider:
			// 整段由导出重建。
		case codexRoot:
			result.head = append(result.head, lines[cursor:end]...)
		case codexMemories:
			result.memories = append(result.memories, lines[cursor:end]...)
		default:
			result.tail = append(result.tail, lines[cursor:end]...)
		}
		cursor = end
	}

	var parser unstable.Parser
	parser.Reset(data)
	var offset uint32
	line := firstIndex
	for parser.NextExpression() {
		expr := parser.Expression()
		keys := expr.Key()
		keys.Next()
		next := keys.Node().Raw.Offset
		line += bytes.Count(data[offset:next], []byte(clientModelLF))
		offset = next
		flush(line)
		if expr.Kind != unstable.KeyValue {
			section = codexTable(expr.Kind, keys)
			if section == codexMemories {
				cursor++ // 重复的 memories 表头统一由导出重建。
			}
			continue
		}
		if !keys.IsLast() || section == codexProvider {
			continue
		}
		key := string(keys.Node().Data)
		if section == codexProfile {
			if updated, end := migrateCodexProfile(&parser, key, expr.Value(), lines); updated != emptyText {
				result.tail = append(result.tail, updated)
				cursor = end
			}
			continue
		}
		if !replacesCodexKey(section, key) {
			continue
		}
		value := expr.Value()
		if key == clientModelKeyModel && result.memoryModel == emptyText {
			result.memoryModel = string(value.Data)
		}
		cursor += indexStep + bytes.Count(parser.Raw(value.Raw), []byte(clientModelLF))
	}
	if parser.Error() != nil {
		return codexCleanResult{}, ierr.New(ierr.ErrDTOUnmarshal, i18n.T(msgDecodeConfigFile))
	}
	flush(len(lines))
	return result, nil
}

// 历史版本曾把 root 键写进最后一张表。除 profile 与 memories 外仍需一并清理。
func replacesCodexKey(section int, key string) bool {
	if section == codexMemories {
		return key == tomlExtractModel || key == tomlConsolidationModel
	}
	return key == clientModelKeyModel || key == tomlModelProvider || key == tomlContextWindow
}

// trimTrailingBlank 移除尾部空行
func trimTrailingBlank(lines []string) []string {
	for len(lines) > emptyLength && strings.TrimSpace(lines[len(lines)-indexStep]) == emptyText {
		lines = lines[:len(lines)-indexStep]
	}
	return lines
}

// splitLines 按行拆分（容忍 \r\n）
func splitLines(s string) []string {
	s = strings.ReplaceAll(s, clientModelCRLF, clientModelLF)
	if s == emptyText {
		return nil
	}
	return strings.Split(s, clientModelLF)
}
