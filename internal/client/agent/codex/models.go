package codex

import (
	"context"
	"slices"
	"strings"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

// model/list 的 id 不是 turn/start 的调用标识。只解码本机可执行与展示所需的字段。
type modelEntry struct {
	Model      string   `json:"model"`
	Provider   string   `json:"modelProvider"`
	Name       string   `json:"displayName"`
	Hidden     bool     `json:"hidden"`
	IsDefault  bool     `json:"isDefault"`
	Modalities []string `json:"inputModalities"`
	Default    string   `json:"defaultReasoningEffort"`
	Efforts    []struct {
		Level string `json:"reasoningEffort"`
	} `json:"supportedReasoningEfforts"`
}

func (e modelEntry) binding(provider string) (native.Model, bool) {
	foreign := e.Provider != constant.EmptyString && e.Provider != provider
	if e.Hidden || foreign || e.Modalities != nil && !slices.Contains(e.Modalities, constant.CodexTextType) {
		return native.Model{}, false
	}
	opt := wire.ModelOption{
		Key: native.ModelKey(enum.AgentHarnessCodex, provider, e.Model), Name: e.Name,
		Provider: native.SafeModelName(provider), IsDefault: e.IsDefault, Efforts: []string{},
	}
	for level := range strings.FieldsSeq(constant.CodexEffortOrder) {
		for _, supported := range e.Efforts {
			if level == supported.Level {
				opt.Efforts = append(opt.Efforts, level)
				break
			}
		}
	}
	if slices.Contains(opt.Efforts, e.Default) {
		opt.DefaultEffort = e.Default
	}
	m := native.Model{ID: e.Model, Provider: provider, Option: opt}
	return m, m.Valid(enum.AgentHarnessCodex)
}

func (r *rpc) models(ctx context.Context) ([]native.Model, error) {
	p := parameters{Limit: constant.CodexModelPageSize, IncludeHidden: new(bool)}
	models := []native.Model{}
	cursors, keys := map[string]bool{}, map[string]bool{}
	var total int
	for range constant.AgentMaxParts {
		result, err := r.call(ctx, constant.CodexModelList, p)
		if err != nil {
			return nil, err
		}
		if result.Provider != constant.EmptyString && result.Provider != r.provider {
			return nil, native.ErrTargetChanged
		}
		total += len(result.Data) + len(result.Next)
		if total > constant.AgentMaxCatalogBytes {
			return nil, native.ErrOutputLimit
		}
		var page []modelEntry
		if sonic.Unmarshal(result.Data, &page) != nil || page == nil {
			return nil, native.ErrNative
		}
		for _, entry := range page {
			m, ok := entry.binding(r.provider)
			if !ok {
				continue
			}
			if keys[m.Option.Key] {
				return nil, native.ErrNative
			}
			keys[m.Option.Key] = true
			models = append(models, m)
		}
		if result.Next == constant.EmptyString {
			return models, nil
		}
		if cursors[result.Next] {
			return nil, native.ErrNative
		}
		cursors[result.Next] = true
		p.Cursor = result.Next
	}
	return nil, native.ErrOutputLimit
}

func (s *stream) reroute(id string) {
	if id == constant.EmptyString {
		return
	}
	if i := slices.IndexFunc(s.models, func(m native.Model) bool { return m.ID == id }); i >= constant.ClientFirstIndex {
		s.record(s.models[i].Option.Name)
	} else if name := native.SafeModelName(id); name != constant.EmptyString && wire.ValidSelection(id, constant.EmptyString, false) {
		s.record(name)
	}
}
