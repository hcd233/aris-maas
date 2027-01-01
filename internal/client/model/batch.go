package model

import (
	"slices"
	"strings"

	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

// ExportPlan 在确认完成后才接收密钥；空协议表示每条连接各自沿用。
type ExportPlan struct {
	Connections []Connection
	Models      []api.ClientModel
	Protocol    string
}

type pendingFile struct {
	path       string
	before     fileStamp
	data       []byte
	privateDir bool
}

type batch struct {
	conn     Connection
	protocol string
	apiKey   string
	models   []api.ClientModel
	files    []pendingFile
}

func (b *batch) add(data []byte) error {
	key := b.conn.key
	b.files = append(b.files, pendingFile{
		path:       b.conn.Path,
		before:     b.conn.config,
		data:       data,
		privateDir: key == constant.ClientModelTargetPi || key == constant.ClientModelTargetOpenCode,
	})
	return nil
}

// editJSON 读取 JSON 对象、执行内存修改并交给 b.add 暂存；修改回调报错时不落盘，沿用统一错误。
func (b *batch) editJSON(fn func(map[string]any) error) error {
	cfg, err := readJSONObject(b.conn.Path)
	if err != nil {
		return err
	}
	if err := fn(cfg); err != nil {
		return err
	}
	data, err := sonicMarshal(cfg)
	if err != nil {
		return err
	}
	return b.add(data)
}

func writeDefault(target Target, path, host, apiKey string, models []api.ClientModel) error {
	choices, err := inspectPath(target.Key(), path, host)
	if err != nil {
		return err
	}
	if target.Key() == constant.ClientModelTargetMiniMaxCode {
		choices = slices.DeleteFunc(choices, func(c Connection) bool { return c.requiresChoice })
	}
	if len(choices) != constant.ClientModelSingleChoice {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgChooseProvider))
	}
	plan := ExportPlan{Connections: choices, Models: models}
	_, err = plan.Apply(apiKey)
	return err
}

func (plan ExportPlan) Apply(apiKey string) ([]string, error) {
	return plan.apply(apiKey, false)
}

func (plan ExportPlan) apply(apiKey string, dryRun bool) ([]string, error) {
	if len(plan.Connections) == constant.ClientEmptyLength {
		return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgMissingExportConnection))
	}
	if err := checkDuplicateDestinations(plan.Connections); err != nil {
		return nil, err
	}
	b := batch{models: plan.Models, apiKey: apiKey}
	backups := []string{}
	for _, c := range plan.Connections {
		b.conn = c
		b.protocol = c.Changes(plan.Models, plan.Protocol).Protocol
		if !slices.Contains(c.protocols(), b.protocol) {
			return nil, ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgUnsupportedProtocol))
		}
		if err := b.prepare(); err != nil {
			return nil, err
		}
	}
	for _, file := range b.files {
		if file.before.exists {
			backups = append(backups, file.path+constant.ClientModelBackupSuffix)
		}
	}
	// 预览同样检查所有配置的解析和合并，但不创建目录、探测文件或备份。
	if dryRun {
		return backups, nil
	}
	if err := commitFiles(b.files); err != nil {
		return nil, err
	}
	return backups, nil
}

func (b *batch) prepare() error {
	switch b.conn.key {
	case constant.ClientModelTargetOpenCode:
		return b.prepareOpenCode()
	case constant.ClientModelTargetPi:
		return b.preparePi()
	case constant.ClientModelTargetMiniMaxCode:
		return b.prepareMiniMaxCode()
	case constant.ClientModelTargetQoder:
		return b.prepareQoder()
	case constant.ClientModelTargetDSH:
		return b.prepareDSH()
	case constant.ClientModelTargetCodex:
		return b.prepareCodex()
	case constant.ClientModelTargetClaudeCode:
		return b.prepareClaudeCode()
	default:
		return ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgUnknownTarget))
	}
}

func (b *batch) configureOpenCode(provider map[string]any) {
	provider[constant.ClientModelKeyName] = constant.ProjectName
	optionKey, packageKey := constant.ClientModelKeyOptions, constant.ClientModelKeyNPM
	if b.conn.isModern {
		optionKey, packageKey = constant.ClientModelOpenCodeSettings, constant.ClientModelOpenCodePackage
	}
	provider[packageKey] = b.conn.adapter(b.protocol)
	options := childMap(provider, optionKey)
	options[constant.ClientModelKeyBaseURL] = b.conn.baseURL(b.protocol)
	owner := options
	if b.conn.isModern {
		owner = provider
	}
	headers := childMap(owner, constant.ClientModelKeyHeaders)
	for k := range headers {
		if strings.EqualFold(k, constant.HTTPHeaderAuthorization) || strings.EqualFold(k, constant.ClientModelHeaderAPIKey) {
			delete(headers, k)
		}
	}
	if b.conn.isModern || b.protocol != constant.ClientModelAPIOpenAI {
		options[constant.ClientModelKeyAPIKey] = b.apiKey
		if len(headers) == constant.ClientEmptyLength {
			delete(owner, constant.ClientModelKeyHeaders)
		}
	} else {
		delete(options, constant.ClientModelKeyAPIKey)
		headers[constant.HTTPHeaderAuthorization] = constant.ClientModelAuthBearer + b.apiKey
	}
}

// 新版 OpenCode 的模型字段与旧版不同，不能把 modalities、tool_call 等写到顶层。
func modernModel(entry opencodeModel, m api.ClientModel) map[string]any {
	caps := map[string]any{
		constant.ClientModelKeyTools:       true,
		constant.ClientModelKeyTemperature: true,
		constant.ClientModelKeyInput:       entry.Modalities.Input,
		constant.ClientModelKeyOutput:      entry.Modalities.Output,
	}
	if entry.Reasoning {
		caps[constant.ClientModelKeyReasoning] = map[string]any{constant.ClientModelKeySupported: true, constant.ClientModelKeyEffort: m.ReasoningEfforts}
	}
	out := map[string]any{constant.ClientModelKeyName: entry.Name, constant.ClientModelKeyLimit: entry.Limit, constant.ClientModelKeyCapabilities: caps}
	if cost := m.Cost; cost != nil {
		out[constant.ClientModelKeyCost] = map[string]any{
			constant.ClientModelKeyInput:  cost.Input,
			constant.ClientModelKeyOutput: cost.Output,
			constant.ClientModelKeyCache: map[string]float64{
				constant.ClientModelKeyRead:  cost.CacheRead,
				constant.ClientModelKeyWrite: cost.CacheWrite,
			},
		}
	}
	return out
}
