// Package native 隔离本机工具句柄与对外发布的元数据。
package native

import (
	"context"
	"os"
	"time"

	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
)

type Adapter interface {
	// 启动目录丢失或变更时 cwd 为空，扫描只能使用安全的本机工作目录。
	Scan(ctx context.Context, cwd string) (Snapshot, error)
	// Run 通过 emit 发送不带序号的事件，回调出错时停止生成。
	Run(ctx context.Context, target Target, in wire.TaskInput, emit func(wire.Event) error) error
}

// GrantedAdapter 由设备本机显式授权。GrantID 绑定宿主账号/配置和授权批次，失效时为空。
// Run 必须在宿主受理时复核同一身份并排他写入，不能依赖扫描时的空闲状态。
type GrantedAdapter interface {
	Adapter
	GrantID() string
	// 授权失效时先使 GrantID 返回空串，再关闭固定的通知通道；重新授权需新批次。
	Revoked() <-chan struct{}
}

// Snapshot 只在本机使用。扫描中断返回错误，候选记录全部损坏用 degraded，缺少工具用 missing。
type Snapshot struct {
	Status         string
	Version        string
	Binary         string `json:"-"`
	Capabilities   []string
	ModelSelection bool
	Models         []Model   `json:"-"`
	Sessions       []Session `json:"-"`
	Skipped        int       `json:"-"` // 本轮跳过的损坏记录数，不包含正常筛除的条目。
}

// Session 只接收显式标题与已探测的能力。Pi 需附读取头部的同一文件身份。
type Session struct {
	ID       string `json:"-"`
	CWD      string
	File     string      `json:"-"`
	FileInfo os.FileInfo `json:"-"`
	Title    string
	// 仅上报原生会话已确认的设置，不填充全局默认。
	ModelKey     string
	Effort       string
	UpdatedAt    time.Time
	Busy         bool
	Capabilities []string
}
