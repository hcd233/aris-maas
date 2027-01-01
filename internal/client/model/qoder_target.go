package model

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/samber/lo"

	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

// clientModelQoderEffortLevels Qoder 思考能力支持显式 effort 的推理档位
var clientModelQoderEffortLevels = []string{
	enum.ReasoningEffortLow, enum.ReasoningEffortMedium, enum.ReasoningEffortHigh,
	enum.ReasoningEffortXHigh, enum.ReasoningEffortMax,
}

// qoderModel Qoder settings.json providers.<id>.models 单模型配置
type qoderModel struct {
	Model           string            `json:"model"`
	DisplayName     string            `json:"displayName"`
	ContextWindow   int               `json:"contextWindow"`
	MaxOutputTokens int               `json:"maxOutputTokens"`
	Capabilities    qoderCapabilities `json:"capabilities"`
}

// qoderCapabilities Qoder 模型能力块
type qoderCapabilities struct {
	Vision   bool           `json:"vision"`
	Thinking *qoderThinking `json:"thinking,omitempty"`
}

// qoderThinking Qoder 模型思考能力
type qoderThinking struct {
	Modes                 []string `json:"modes"`
	SupportsEffort        bool     `json:"supportsEffort"`
	SupportedEffortLevels []string `json:"supportedEffortLevels"`
}

// QoderTarget 写入 Qoder 桌面端 settings.json 的 providers 块
type QoderTarget struct{}

func (QoderTarget) Key() string   { return constant.ClientModelTargetQoder }
func (QoderTarget) Label() string { return constant.ClientModelLabelQoder }

// ConfigPaths 返回已存在的 Qoder settings：国际版（~/.qoder）与国内版（~/.qoder-cn）。
// 两个客户端都初始化过时两个都写，避免只配置了用户没在用的那个；
// 都不存在时回落国内版路径，由 Write 提示先启动一次 Qoder。
func (QoderTarget) ConfigPaths(home string) []string {
	domestic := filepath.Join(home, constant.ClientModelQoderCNPath)
	existing := lo.Filter([]string{
		filepath.Join(home, constant.ClientModelQoderPath),
		domestic,
	}, func(path string, _ int) bool {
		_, err := os.Stat(path)
		return err == nil
	})
	if len(existing) == constant.ClientEmptyLength {
		return []string{domestic}
	}
	return existing
}

// Write 幂等 patch providers：按 baseUrl 匹配已指向本网关的 provider 原地刷新，
// 未命中时新建 qoder-custom-<uuid>；其余配置与用户自加模型原样保留。
func (QoderTarget) Write(path, host, apiKey string, models []api.ClientModel) error {
	return writeDefault(QoderTarget{}, path, host, apiKey, models)
}

func (b *batch) prepareQoder() error {
	models := b.models
	if _, err := os.Stat(b.conn.Path); err != nil {
		if os.IsNotExist(err) {
			return ierr.New(ierr.ErrValidation, i18n.T(constant.ModelMsgQoderSettingsMissing))
		}
		return ierr.Wrap(ierr.ErrInternal, err, i18n.T(constant.ModelMsgStatQoderSettings))
	}
	return b.editJSON(func(cfg map[string]any) error {
		providers := childMap(cfg, constant.ClientModelKeyProviders)
		provider := childMap(providers, b.conn.ID)
		provider[constant.ClientModelKeyBaseUrl] = b.conn.baseURL(b.protocol)
		provider[constant.ClientModelKeyAPIKey] = b.apiKey
		provider[constant.ClientModelKeyType] = constant.ClientModelQoderProviderType
		provider[constant.ClientModelKeyProtocol] = b.conn.adapter(b.protocol)
		provider[constant.ClientModelKeyAuthType] = constant.ClientModelQoderAuthType
		if b.protocol == constant.ClientModelApiMessages {
			provider[constant.ClientModelKeyAuthType] = constant.ClientModelQoderAPIKey
		}

		rawModels, _ := provider[constant.ClientModelKeyModels].([]any)
		// 服务端列表内的同名条目整体刷新，用户自加模型原样保留
		rawModels, index := upsertModelEntries(rawModels, models, constant.ClientModelKeyModel, true, newQoderModel)
		provider[constant.ClientModelKeyModels] = rawModels
		provider[constant.ClientModelKeyModel] = qoderDefaultModel(provider, index, models)
		return nil
	})
}

// newQoderModel 服务端模型 → Qoder 模型条目：长度缺失回落默认值，思考能力只保留 Qoder 支持的档位。
func newQoderModel(m api.ClientModel) qoderModel {
	return qoderModel{
		Model:           m.Alias,
		DisplayName:     m.Alias,
		ContextWindow:   positiveOr(m.ContextLength, constant.ClientModelDefaultContext),
		MaxOutputTokens: positiveOr(m.MaxOutputTokens, constant.ClientModelQoderDefaultOutput),
		Capabilities: qoderCapabilities{
			Vision:   slices.Contains(m.Capabilities, enum.InputModalityImage),
			Thinking: toQoderThinking(m.ReasoningEfforts),
		},
	}
}

// toQoderThinking 推理档位 → Qoder thinking：仅保留 low/medium/high/xhigh/max，
// 过滤后为空（未配置或只支持 none/minimal）时整体省略，避免声明模型不具备的能力。
func toQoderThinking(efforts []string) *qoderThinking {
	levels := lo.Filter(efforts, func(effort string, _ int) bool {
		return slices.Contains(clientModelQoderEffortLevels, effort)
	})
	if len(levels) == constant.ClientEmptyLength {
		return nil
	}
	return &qoderThinking{
		Modes:                 []string{constant.ClientModelQoderThinkingMode},
		SupportsEffort:        true,
		SupportedEffortLevels: levels,
	}
}

// qoderDefaultModel 顶层默认模型：既有值仍在最终列表内则保留，否则回落第一个选中别名。
func qoderDefaultModel(provider map[string]any, index map[string]int, models []api.ClientModel) string {
	existing, _ := provider[constant.ClientModelKeyModel].(string)
	if _, found := index[existing]; existing != constant.EmptyString && found {
		return existing
	}
	if len(models) > constant.ClientEmptyLength {
		return models[constant.ClientFirstIndex].Alias
	}
	return existing
}
