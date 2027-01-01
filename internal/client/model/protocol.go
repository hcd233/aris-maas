package model

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/samber/lo"

	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

// Connection 只携带预览所需信息和文件指纹，不把凭据带进终端模型。
type Connection struct {
	requiresChoice bool
	Path           string
	ID             string
	Current        string
	key            string
	host           string
	models         []string
	isModern       bool
	config         fileStamp
	credentials    fileStamp
}

type fileStamp struct {
	exists    bool
	sum       [sha256.Size]byte
	hadBackup bool
	backupSum [sha256.Size]byte
}

func readSnapshot(path string) ([]byte, fileStamp, error) {
	data, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return nil, fileStamp{}, nil
	}
	if err != nil {
		return nil, fileStamp{}, ierr.Wrap(ierr.ErrInternal, err, i18n.T(constant.ModelMsgReadExportFile))
	}
	stamp := fileStamp{exists: true, sum: sha256.Sum256(data)}
	backup := path + constant.ClientModelBackupSuffix
	stamp.hadBackup, err = backupExists(backup)
	if err != nil {
		return nil, fileStamp{}, err
	}
	if stamp.hadBackup {
		previous, readErr := os.ReadFile(filepath.Clean(backup))
		if readErr != nil {
			return nil, fileStamp{}, ierr.Wrap(ierr.ErrInternal, readErr, i18n.T(constant.ModelMsgReadPreviousBackup))
		}
		stamp.backupSum = sha256.Sum256(previous)
	}
	return data, stamp, nil
}

// Change 区分跟随连接切换的模型和 DSH 会删除的模型。
type Change struct {
	Protocol string
	Affected []string
	Removed  []string
	switched bool
}

func (ch Change) NeedsReview() bool {
	return ch.switched || len(ch.Removed) > constant.ClientEmptyLength
}

func (c Connection) Changes(selected []api.ClientModel, requested string) Change {
	protocol := cmp.Or(requested, c.Current, constant.ClientModelAPIOpenAI)
	ch := Change{Protocol: protocol, switched: c.Current != constant.ClientModelUnsetProtocol && protocol != c.Current}
	chosen := lo.KeyBy(selected, func(m api.ClientModel) string { return m.Alias })
	for _, id := range c.models {
		if _, ok := chosen[id]; ok {
			continue
		}
		switch {
		case c.key == constant.ClientModelTargetDSH:
			ch.Removed = append(ch.Removed, id)
		case ch.switched:
			ch.Affected = append(ch.Affected, id)
		}
	}
	return ch
}

func (c Connection) protocols() []string {
	switch c.key {
	case constant.ClientModelTargetClaudeCode:
		return []string{constant.ClientModelApiMessages}
	case constant.ClientModelTargetCodex:
		return []string{constant.ClientModelApiResponses}
	}
	return []string{constant.ClientModelAPIOpenAI, constant.ClientModelApiResponses, constant.ClientModelApiMessages}
}

func (c Connection) baseURL(protocol string) string {
	if protocol != constant.ClientModelApiMessages {
		return c.host + constant.OpenAIProxyPrefix
	}
	if c.key == constant.ClientModelTargetOpenCode {
		return c.host + constant.AnthropicProxyPrefix
	}
	return c.host + constant.AnthropicProxyZonePrefix
}

// InspectTarget 单一路径可有多个候选，须按文件明确选择，不能依赖 map 顺序。
func InspectTarget(target Target, home, host string) ([]Connection, error) {
	result := []Connection{}
	for _, path := range target.ConfigPaths(home) {
		choices, err := inspectPath(target.Key(), path, host)
		if err != nil {
			return nil, err
		}
		result = append(result, choices...)
	}
	return result, nil
}

func inspectPath(key, path, host string) ([]Connection, error) {
	data, stamp, err := readSnapshot(path)
	if err != nil {
		return nil, err
	}
	c := Connection{
		Path:   path,
		ID:     constant.ProjectName,
		key:    key,
		host:   strings.TrimRight(host, constant.ClientModelURLPathSeparator),
		config: stamp,
	}
	switch key {
	case constant.ClientModelTargetCodex, constant.ClientModelTargetClaudeCode:
		c.Current = c.protocols()[constant.ClientFirstIndex]
		return []Connection{c}, nil
	case constant.ClientModelTargetDSH:
		if _, err := os.Stat(filepath.Dir(path)); err != nil {
			return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgDshProfileMissing))
		}
		c.ID = constant.ClientModelDSHProviderID
		_, c.credentials, err = readSnapshot(dshCredentialsPath(path))
		if err != nil {
			return nil, err
		}
		entry, _, err := parseDSHEntry(string(data))
		if err != nil {
			return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgInvalidDSHPatch))
		}
		return c.identify(entry.Config)
	case constant.ClientModelTargetMiniMaxCode:
		root, err := readMiniMaxConfig(path)
		if err != nil {
			return nil, err
		}
		var cfg miniMaxConfig
		if err := root.Decode(&cfg); err != nil {
			return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgInvalidMiniMaxProvider))
		}
		return c.miniMaxConnections(cfg.Providers)
	case constant.ClientModelTargetQoder:
		if !stamp.exists {
			return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgQoderSettingsMissing))
		}
	}
	cfg := map[string]any{}
	if len(data) > constant.ClientEmptyLength && sonicUnmarshal(data, &cfg) != nil {
		return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgInvalidJSON))
	}
	return c.identify(cfg)
}

func (c Connection) identify(cfg map[string]any) ([]Connection, error) {
	key := constant.ClientModelKeyProviders
	if c.key == constant.ClientModelTargetOpenCode {
		_, modern := cfg[constant.ClientModelKeyProviders]
		_, legacy := cfg[constant.ClientModelKeyProvider]
		if modern && legacy {
			return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgConflictingOpenCodeFormats))
		}
		c.isModern = modern
		if !modern {
			key = constant.ClientModelKeyProvider
		}
	}
	providers, ok := cfg[key].(map[string]any)
	if !ok && cfg[key] != nil {
		return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgInvalidProviders))
	}
	if c.key == constant.ClientModelTargetQoder {
		return c.qoderConnections(providers)
	}
	if c.key != constant.ClientModelTargetDSH {
		if err := c.migrateLegacyProviders(providers); err != nil {
			return nil, err
		}
	}
	value, found := providers[c.ID]
	if !found {
		return []Connection{c}, nil
	}
	provider, ok := value.(map[string]any)
	if !ok {
		return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgInvalidProvider))
	}
	protocol, err := c.providerProtocol(provider)
	if err != nil {
		return nil, err
	}
	c.Current = protocol
	if err := c.collectModels(provider[constant.ClientModelKeyModels]); err != nil {
		return nil, err
	}
	return []Connection{c}, nil
}

func (c Connection) providerProtocol(p map[string]any) (string, error) {
	field := constant.ClientModelKeyAPI
	if c.key == constant.ClientModelTargetQoder {
		field = constant.ClientModelKeyProtocol
	}
	if c.key == constant.ClientModelTargetOpenCode {
		field = constant.ClientModelKeyNPM
		wrongAdapter, wrongOptions := constant.ClientModelOpenCodePackage, constant.ClientModelOpenCodeSettings
		if c.isModern {
			field, wrongAdapter = wrongAdapter, field
			wrongOptions = constant.ClientModelKeyOptions
		}
		_, mixedAdapter := p[wrongAdapter]
		_, mixedOptions := p[wrongOptions]
		if mixedAdapter || mixedOptions {
			return constant.ClientModelUnsetProtocol, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgMixedAdapters))
		}
	}
	raw, present := p[field]
	if !present {
		return constant.ClientModelAPIOpenAI, nil
	}
	for _, protocol := range c.protocols() {
		if raw == c.adapter(protocol) {
			return protocol, nil
		}
	}
	return constant.ClientModelUnsetProtocol, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgUnknownProtocol))
}

func (c Connection) adapter(protocol string) string {
	if c.key == constant.ClientModelTargetQoder {
		switch protocol {
		case constant.ClientModelApiMessages:
			return constant.ClientModelQoderAnthropic
		case constant.ClientModelApiResponses:
			return constant.ClientModelApiResponses
		default:
			return constant.ClientModelQoderProtocol
		}
	}
	if c.key != constant.ClientModelTargetOpenCode {
		return protocol
	}
	if c.isModern {
		switch protocol {
		case constant.ClientModelApiMessages:
			return constant.ClientModelModernMessages
		case constant.ClientModelApiResponses:
			return constant.ClientModelModernResponses
		default:
			return constant.ClientModelModernChat
		}
	}
	switch protocol {
	case constant.ClientModelApiMessages:
		return constant.ClientModelSdkMessages
	case constant.ClientModelApiResponses:
		return constant.ClientModelSdkResponses
	default:
		return constant.ClientModelOpenCodeNPM
	}
}

func validateModelEntry(id string, entry any) error {
	m, ok := entry.(map[string]any)
	if !ok || strings.TrimSpace(id) == constant.EmptyString {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgInvalidProviderModel))
	}
	for _, key := range []string{
		constant.ClientModelKeyAPI, constant.ClientModelKeyBaseUrl, constant.ClientModelKeyBaseURL,
		constant.ClientModelKeyProvider, constant.ClientModelOpenCodePackage, constant.ClientModelKeyProtocol,
	} {
		if _, found := m[key]; found {
			return ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgModelOverride))
		}
	}
	return nil
}

func (c *Connection) collectModels(raw any) error {
	if raw == nil {
		return nil
	}
	names := map[string]bool{}
	switch c.key {
	case constant.ClientModelTargetOpenCode:
		entries, ok := raw.(map[string]any)
		if !ok {
			return ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgInvalidOpenCodeModels))
		}
		for id, m := range entries {
			if err := validateModelEntry(id, m); err != nil {
				return err
			}
			names[id] = true
		}
	default:
		entries, ok := raw.([]any)
		if !ok {
			return ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgInvalidProviderModels))
		}
		field := constant.ClientModelKeyID
		if c.key == constant.ClientModelTargetQoder {
			field = constant.ClientModelKeyModel
		}
		for _, entry := range entries {
			m, _ := entry.(map[string]any)
			id, _ := m[field].(string)
			if err := validateModelEntry(id, entry); err != nil {
				return err
			}
			names[id] = true
		}
	}
	c.models = slices.Sorted(maps.Keys(names))
	return nil
}

func (c Connection) miniMaxConnections(providers map[string]miniMaxProvider) ([]Connection, error) {
	choices := []Connection{}
	for _, id := range slices.Sorted(maps.Keys(providers)) {
		p := providers[id]
		base := strings.TrimRight(p.Options.BaseURL, constant.ClientModelURLPathSeparator)
		if base != c.baseURL(constant.ClientModelAPIOpenAI) && base != c.baseURL(constant.ClientModelApiMessages) {
			continue
		}
		if !slices.Contains(c.protocols(), p.API) || strings.TrimSpace(id) == constant.EmptyString || base != c.baseURL(p.API) {
			return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgInvalidMiniMaxProtocol))
		}
		match := c
		// 旧 ID 可能被默认模型引用；同址的存量连接原位更新，不改用户的模型选择。
		managed := id == constant.ProjectName || id == constant.LegacyProjectName
		match.requiresChoice = !managed && p.API != constant.ClientModelAPIOpenAI
		match.ID = id
		match.Current = p.API
		for name, m := range p.Models {
			if err := validateModelEntry(name, m.Overrides); err != nil {
				return nil, err
			}
		}
		match.models = slices.Sorted(maps.Keys(p.Models))
		choices = append(choices, match)
	}
	if len(choices) == constant.ClientEmptyLength {
		if _, occupied := providers[c.ID]; occupied {
			return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgMiniMaxIDTaken))
		}
		return []Connection{c}, nil
	}
	// 兼顾旧配置中的同址自定义 Chat 连接，其他手写协议必须手动选择。
	return choices, nil
}

func (c Connection) qoderConnections(providers map[string]any) ([]Connection, error) {
	choices := []Connection{}
	for _, id := range slices.Sorted(maps.Keys(providers)) {
		p, _ := providers[id].(map[string]any)
		base, _ := p[constant.ClientModelKeyBaseUrl].(string)
		base = strings.TrimRight(base, constant.ClientModelURLPathSeparator)
		if base != c.baseURL(constant.ClientModelAPIOpenAI) && base != c.baseURL(constant.ClientModelApiMessages) {
			continue
		}
		if !strings.HasPrefix(id, constant.ClientModelQoderProviderPrefix) {
			return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgUnknownQoderID))
		}
		protocol, err := c.providerProtocol(p)
		if err != nil || base != c.baseURL(protocol) {
			return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgInvalidQoderProtocol))
		}
		match := c
		match.ID = id
		match.Current = protocol
		if err := match.collectModels(p[constant.ClientModelKeyModels]); err != nil {
			return nil, err
		}
		choices = append(choices, match)
	}
	if len(choices) == constant.ClientEmptyLength {
		c.ID = constant.ClientModelQoderProviderPrefix + uuid.NewString()
		return []Connection{c}, nil
	}
	return choices, nil
}
