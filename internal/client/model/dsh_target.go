package model

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/samber/lo"
	"gopkg.in/yaml.v3"

	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

// dshEntry DSH profile patch 的单个条目：DSH 只认 id / name / config 三个键
type dshEntry struct {
	ID     string         `yaml:"id"`
	Name   string         `yaml:"name"`
	Config map[string]any `yaml:"config"`
}

// dshRawEntry 在解码 config 前保留有序的 YAML 节点。
type dshRawEntry struct {
	ID     string    `yaml:"id"`
	Name   string    `yaml:"name"`
	Config yaml.Node `yaml:"config"`
}

// dshPlainScalar 可安全作为 YAML 裸标量写出的字符集（凭证值走这里判断是否需要加引号）
var dshPlainScalar = regexp.MustCompile(constant.ClientModelDshPlainScalarPattern)

// DSHTarget 写入 ~/.dsh/profiles/<profile>/cordis.patch.yml 与 ~/.dsh/.credentials.yaml
type DSHTarget struct{}

func (DSHTarget) Key() string   { return constant.ClientModelTargetDSH }
func (DSHTarget) Label() string { return constant.ClientModelLabelDSH }

// ConfigPaths DSH profile 的补丁层路径
func (DSHTarget) ConfigPaths(home string) []string {
	return []string{filepath.Join(
		home,
		constant.ClientModelDSHProfilesPath,
		dshProfileName(home),
		constant.ClientModelDSHPatchFile,
	)}
}

// Write 把模型写进 llm-pi-ai 条目，并把 API Key 写进凭证文件的 refs 引用
func (DSHTarget) Write(path, host, apiKey string, models []api.ClientModel) error {
	return writeDefault(DSHTarget{}, path, host, apiKey, models)
}

func (b *batch) prepareDSH() error {
	path, apiKey := b.conn.Path, b.apiKey
	if _, statErr := os.Stat(filepath.Dir(path)); statErr != nil {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgDshProfileMissing))
	}
	content, readErr := os.ReadFile(path)
	if readErr != nil && !errors.Is(readErr, fs.ErrNotExist) {
		return ierr.Wrap(ierr.ErrInternal, readErr, i18n.T(constant.ModelMsgReadDSHPatch))
	}
	entry, ok, parseErr := parseDSHEntry(string(content))
	if parseErr != nil {
		return parseErr
	}
	if !ok {
		entry = dshEntry{ID: constant.ClientModelDSHEntryID, Name: constant.ClientModelDSHEntryName}
	}
	if entry.Name == constant.EmptyString {
		entry.Name = constant.ClientModelDSHEntryName
	}
	b.mergeDSHProvider(&entry)

	block, marshalErr := marshalDSHEntry(entry)
	if marshalErr != nil {
		return marshalErr
	}
	if err := b.prepareCredentials(dshCredentialsPath(path), apiKey); err != nil {
		return err
	}
	return b.add([]byte(spliceDSHEntry(string(content), block)))
}

// dshProfileName 选择 profile：优先 desktop，其次唯一的 profile，否则字典序第一个
func dshProfileName(home string) string {
	entries, err := os.ReadDir(filepath.Join(home, constant.ClientModelDSHProfilesPath))
	if err != nil {
		return constant.ClientModelDSHDefaultProfile
	}
	names := lo.FilterMap(entries, func(entry os.DirEntry, _ int) (string, bool) {
		return entry.Name(), entry.IsDir()
	})
	if len(names) == constant.ClientEmptyLength {
		return constant.ClientModelDSHDefaultProfile
	}
	if slices.Contains(names, constant.ClientModelDSHDefaultProfile) {
		return constant.ClientModelDSHDefaultProfile
	}
	// ponytail: 多 profile 取字典序第一个；需要指定 profile 时再加 DSH_PROFILE 开关
	return slices.Min(names)
}

// dshCredentialsPath 由补丁层路径反推 DSH home 下的凭证文件
func dshCredentialsPath(patchPath string) string {
	dshHome := filepath.Dir(filepath.Dir(filepath.Dir(patchPath)))
	return filepath.Join(dshHome, constant.ClientModelDSHCredentialsFile)
}

// parseDSHEntry 从 patch 文本中取出 llm-pi-ai 条目；content 为空或条目缺失时 ok=false
func parseDSHEntry(content string) (dshEntry, bool, error) {
	block, _, _, found := splitDSHEntry(content)
	if !found {
		return dshEntry{}, false, nil
	}
	var entries []dshRawEntry
	if err := yaml.Unmarshal([]byte(block), &entries); err != nil {
		return dshEntry{}, false, ierr.New(ierr.ErrInternal, i18n.T(constant.ModelMsgParseDSHEntry))
	}
	if len(entries) == constant.ClientEmptyLength {
		return dshEntry{}, false, nil
	}
	raw := entries[constant.ClientFirstIndex]
	entry := dshEntry{ID: raw.ID, Name: raw.Name}
	if err := raw.Config.Decode(&entry.Config); err != nil {
		return dshEntry{}, false, ierr.New(ierr.ErrInternal, i18n.T(constant.ModelMsgDecodeDSHConfig))
	}
	preserveDSHEffortOrder(&raw.Config, entry.Config)
	return entry, true, nil
}

// preserveDSHEffortOrder 保留手写档位的映射顺序，不依赖重新导出时可能消失的锚点。
func preserveDSHEffortOrder(node *yaml.Node, decoded any) {
	switch value := decoded.(type) {
	case map[string]any:
		if node.Kind != yaml.MappingNode {
			return
		}
		for i := constant.ClientFirstIndex; i < len(node.Content); i += constant.ClientModelYAMLPairSize {
			key, child := node.Content[i].Value, node.Content[i+constant.ClientModelYAMLValueOffset]
			if child.Kind == yaml.AliasNode {
				child = child.Alias
			}
			if key == constant.ClientModelKeyReasoningEfforts && child.Kind == yaml.MappingNode {
				value[key] = standaloneDSHEffortNode(child)
				continue
			}
			preserveDSHEffortOrder(child, value[key])
		}
	case []any:
		if node.Kind != yaml.SequenceNode || len(value) != len(node.Content) {
			return
		}
		for i, child := range node.Content {
			preserveDSHEffortOrder(child, value[i])
		}
	}
}

// standaloneDSHEffortNode 展开档位中的别名，即使原锚点所在的模型被移除也能独立解析。
func standaloneDSHEffortNode(node *yaml.Node) *yaml.Node {
	if node.Kind == yaml.AliasNode {
		node = node.Alias
	}
	result := *node
	result.Anchor = constant.EmptyString
	result.Content = slices.Clone(node.Content)
	for i, child := range result.Content {
		result.Content[i] = standaloneDSHEffortNode(child)
	}
	return &result
}

// splitDSHEntry 按行切出 llm-pi-ai 条目：条目从 `- id: llm-pi-ai` 起，到下一个顶层条目止。
// 注释与其余条目原样保留，重写只影响本条目。
func splitDSHEntry(content string) (block, before, after string, found bool) {
	lines := strings.SplitAfter(content, constant.NewlineLF)
	start := constant.ClientModelMissingLine
	for i, line := range lines {
		if strings.TrimSpace(line) == constant.ClientModelDSHPatchEntryPrefix+constant.ClientModelDSHEntryID {
			start = i
			break
		}
	}
	if start == constant.ClientModelMissingLine {
		return constant.EmptyString, content, constant.EmptyString, false
	}
	end := len(lines)
	for i := start + constant.ClientModelIndexStep; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], constant.ClientModelYAMLListItemPrefix) {
			end = i
			break
		}
	}
	// 条目尾部的空行与注释属于下一个条目，留在 after 里，不参与重写
	for end > start+constant.ClientModelIndexStep {
		trimmed := strings.TrimSpace(lines[end-constant.ClientModelIndexStep])
		if trimmed != constant.EmptyString && !strings.HasPrefix(trimmed, constant.ClientModelYAMLCommentPrefix) {
			break
		}
		end--
	}
	block = strings.Join(lines[start:end], constant.EmptyString)
	before = strings.Join(lines[:start], constant.EmptyString)
	after = strings.Join(lines[end:], constant.EmptyString)
	return block, before, after, true
}

// spliceDSHEntry 把新条目塞回原文：有旧条目则原位替换，没有则追加到文件末尾
func spliceDSHEntry(content, block string) string {
	_, before, after, found := splitDSHEntry(content)
	if found {
		return before + block + constant.NewlineLF + after
	}
	if content == constant.EmptyString {
		return block + constant.NewlineLF
	}
	if !strings.HasSuffix(content, constant.NewlineLF) {
		content += constant.NewlineLF
	}
	return content + constant.NewlineLF + block + constant.NewlineLF
}

// mergeDSHProvider 只覆盖本工具管理的字段，provider 上其余手改字段原样保留
func (b *batch) mergeDSHProvider(entry *dshEntry) {
	models := b.models
	if entry.Config == nil {
		entry.Config = map[string]any{}
	}
	provider := childMap(childMap(entry.Config, constant.ClientModelKeyProviders), constant.ClientModelDSHProviderID)
	if _, ok := provider[constant.ClientModelKeyDisplayName].(string); !ok {
		provider[constant.ClientModelKeyDisplayName] = constant.ClientModelDSHProviderDisplayName
	}
	provider[constant.ClientModelKeyAPI] = b.protocol
	provider[constant.ClientModelKeyAPIKeyEnv] = constant.ClientModelDSHCredentialRef
	provider[constant.ClientModelKeyBaseURL] = b.conn.baseURL(b.protocol)
	provider[constant.ClientModelKeyModels] = mergeDSHModels(provider[constant.ClientModelKeyModels], models)
}

// mergeDSHModels 以服务端列表为准重排模型：同名条目保留手写字段（reasoningEfforts 等），
// 只刷新服务端下发的规格；name 缺失或仍是上次写下的 alias 时按展示名刷新；未选中的条目被移除。
func mergeDSHModels(existing any, models []api.ClientModel) []any {
	previous := map[string]map[string]any{}
	rawModels, _ := existing.([]any)
	for _, raw := range rawModels {
		spec, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		if id, ok := spec[constant.ClientModelKeyID].(string); ok {
			previous[id] = spec
		}
	}
	merged := make([]any, constant.ClientEmptyLength, len(models))
	for _, m := range models {
		spec := previous[m.Alias]
		if spec == nil {
			spec = map[string]any{}
		}
		spec[constant.ClientModelKeyID] = m.Alias
		if specName, _ := spec[constant.ClientModelKeyName].(string); specName == constant.EmptyString || specName == m.Alias {
			spec[constant.ClientModelKeyName] = dshModelDisplayName(m.Alias)
		}
		spec[constant.ClientModelKeyContextWindow] = positiveOr(m.ContextLength, constant.ClientModelDefaultContext)
		spec[constant.ClientModelKeyMaxTokens] = positiveOr(m.MaxOutputTokens, constant.ClientModelPiDefaultMaxTokens)
		spec[constant.ClientModelKeyInput] = piInputModalities(m.Capabilities)
		// 服务端配置了档位才覆盖；未配置时保留手写的 reasoningEfforts
		if len(m.ReasoningEfforts) > constant.ClientEmptyLength {
			spec[constant.ClientModelKeyReasoningEfforts] = dshReasoningEfforts(m.ReasoningEfforts)
		}
		merged = append(merged, spec)
	}
	return merged
}

// dshReasoningEfforts 推理强度档位 → DSH reasoningEfforts 映射（有序 YAML 节点，保持由弱到强的展示顺序）：
// off 恒在首位，模型支持 none 时值为 none，否则为 null（不传推理参数）；其余档位同名透传。
func dshReasoningEfforts(efforts []string) *yaml.Node {
	node := &yaml.Node{Kind: yaml.MappingNode}
	off := &yaml.Node{Kind: yaml.ScalarNode, Tag: constant.ClientModelYAMLNullTag, Value: constant.NullJSONLiteral}
	if slices.Contains(efforts, enum.ReasoningEffortNone) {
		off = &yaml.Node{Kind: yaml.ScalarNode, Value: enum.ReasoningEffortNone}
	}
	node.Content = append(node.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: constant.ClientModelThinkingLevelOff}, off)
	for _, e := range efforts {
		if e == enum.ReasoningEffortNone {
			continue
		}
		node.Content = append(node.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Value: e},
			&yaml.Node{Kind: yaml.ScalarNode, Value: e})
	}
	return node
}

// dshModelDisplayName 由 alias 派生对外展示名：按 `-` 分词逐词首字母大写，
// 品牌惯例写法（deepseek → DeepSeek）查表覆盖。
func dshModelDisplayName(alias string) string {
	words := strings.Split(alias, constant.ClientModelDSHNameWordSep)
	for i, word := range words {
		if brand, isBrand := constant.ClientModelDisplayNameBrands[strings.ToLower(word)]; isBrand {
			words[i] = brand
			continue
		}
		words[i] = upperFirst(word)
	}
	return strings.Join(words, constant.ClientModelDSHNameWordSep)
}

// marshalDSHEntry 按 2 空格缩进序列化单条目（与 DSH profile 既有风格一致）
func marshalDSHEntry(entry dshEntry) (string, error) {
	var buf bytes.Buffer
	encoder := yaml.NewEncoder(&buf)
	encoder.SetIndent(len(constant.ClientModelYAMLIndent))
	if err := encoder.Encode([]dshEntry{entry}); err != nil {
		return constant.EmptyString, ierr.New(ierr.ErrInternal, i18n.T(constant.ModelMsgEncodeDSHEntry))
	}
	if err := encoder.Close(); err != nil {
		return constant.EmptyString, ierr.New(ierr.ErrInternal, i18n.T(constant.ModelMsgCloseDSHEncoder))
	}
	return strings.TrimRight(buf.String(), constant.NewlineLF), nil
}

// 先生成凭据补丁，所有配置校验完成后才提交。
func (b *batch) prepareCredentials(path, secret string) error {
	content, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return ierr.Wrap(ierr.ErrInternal, err, i18n.T(constant.ModelMsgReadDSHCredentials))
	}
	if errors.Is(err, fs.ErrNotExist) {
		content = []byte(constant.ClientModelDSHCredentialsHeader)
	}
	updated := upsertYAMLRef(string(content), constant.ClientModelDSHCredentialRef, secret)
	b.files = append(b.files, pendingFile{path: path, data: []byte(updated), before: b.conn.credentials})
	return nil
}

// upsertYAMLRef 在顶层 refs 块内更新或追加一个引用，块外内容不动
func upsertYAMLRef(content, ref, secret string) string {
	entry := constant.ClientModelYAMLIndent + ref + constant.ClientModelYAMLKeySep + yamlScalar(secret)
	lines := strings.Split(strings.TrimRight(content, constant.NewlineLF), constant.NewlineLF)
	refsAt := constant.ClientModelMissingLine
	for i, line := range lines {
		if strings.HasPrefix(line, constant.ClientModelYAMLRefsHeader) {
			refsAt = i
			break
		}
	}
	if refsAt == constant.ClientModelMissingLine {
		return strings.Join(append(lines, constant.ClientModelYAMLRefsHeader, entry), constant.NewlineLF) + constant.NewlineLF
	}
	lines[refsAt] = constant.ClientModelYAMLRefsHeader

	end := len(lines)
	for i := refsAt + constant.ClientModelIndexStep; i < len(lines); i++ {
		if lines[i] != constant.EmptyString && !strings.HasPrefix(lines[i], constant.ClientModelYAMLIndentPrefix) {
			end = i
			break
		}
	}
	for i := refsAt + constant.ClientModelIndexStep; i < end; i++ {
		if strings.HasPrefix(lines[i], constant.ClientModelYAMLIndent+ref+constant.ClientModelYAMLKeySuffix) {
			lines[i] = entry
			return strings.Join(lines, constant.NewlineLF) + constant.NewlineLF
		}
	}
	insertAt := end
	for insertAt > refsAt+constant.ClientModelIndexStep && lines[insertAt-constant.ClientModelIndexStep] == constant.EmptyString {
		insertAt--
	}
	return strings.Join(slices.Insert(lines, insertAt, entry), constant.NewlineLF) + constant.NewlineLF
}

// yamlScalar 凭证值按需加引号，避免 key 里的特殊字符改变 YAML 语义
func yamlScalar(value string) string {
	if dshPlainScalar.MatchString(value) {
		return value
	}
	return strconv.Quote(value)
}
