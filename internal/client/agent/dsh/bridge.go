// Package dsh 通过桌面 Host 的本机私有端点访问已登记的项目。
package dsh

import (
	"bufio"
	"cmp"
	"context"
	"net"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/client/agent/native"
	"github.com/hcd233/aris-maas/internal/client/config"
	wire "github.com/hcd233/aris-maas/internal/common/agentwire"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
)

type adapter struct {
	socket string
	root   string
}

// NewDesktop 只在已注册的守护进程内使用。首次扫描时才接入桌面配置。
func NewDesktop(root string) native.Adapter {
	return &adapter{root: root, socket: socketPath(root)}
}

// New 留空时使用当前用户的 Aris 目录，不探测 PATH。
func New(socket string) native.Adapter {
	if socket == constant.EmptyString {
		socket = defaultSocket()
	}
	return &adapter{socket: socket}
}

func defaultSocket() string {
	paths, err := config.DefaultPaths()
	if err != nil {
		return constant.EmptyString
	}
	return socketPath(paths.Root)
}

func socketPath(root string) string {
	return filepath.Join(root, constant.AgentDirName, enum.AgentHarnessDSH, constant.DSHSocket)
}

func (a *adapter) SessionRoot() string { return filepath.Dir(a.socket) }

type command struct {
	Action    string `json:"action"`
	Before    string `json:"before,omitempty"`
	CWD       string `json:"cwd,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
	TaskID    string `json:"taskId,omitempty"`
	Text      string `json:"text,omitempty"`
}

type session struct {
	ID        string `json:"id"`
	CWD       string `json:"cwd"`
	Title     string `json:"title"`
	UpdatedAt int64  `json:"updatedAt"`
	Busy      bool   `json:"busy"`
}

type frame struct {
	More       bool           `json:"more"`
	Type       string         `json:"type"`
	Reason     string         `json:"reason"`
	Version    string         `json:"version"`
	Workspaces []string       `json:"workspaces"`
	Sessions   []session      `json:"sessions"`
	SessionID  string         `json:"sessionId"`
	Messages   []wire.Message `json:"messages"`
	Message    wire.Message   `json:"message"`
	Busy       bool           `json:"busy"`
}

type bridge struct {
	conn   net.Conn
	reader *bufio.Scanner
	stop   func() bool
}

func (b *bridge) disconnect() {
	_ = b.conn.Close() //nolint:errcheck // 取消读写，不复用本次连接。
}

func (b *bridge) close() {
	b.stop()
	b.disconnect()
}

// 每次操作单独连接。连接前后都核实清单锁定的端点，失败时绝不重发。
func (a *adapter) connect(ctx context.Context, before os.FileInfo, req command) (*bridge, error) {
	info, err := native.PrivateSocket(a.socket)
	if err != nil || !os.SameFile(before, info) {
		return nil, native.ErrTargetChanged
	}
	var dial net.Dialer
	conn, err := dial.DialContext(ctx, constant.DSHNetwork, a.socket)
	if err != nil {
		return nil, cmp.Or(ctx.Err(), native.ErrNative)
	}
	b := &bridge{conn: conn, reader: bufio.NewScanner(conn)}
	b.reader.Buffer(nil, constant.AgentMaxLine)
	// EOF 不是帧边界。宿主没有写完换行时，不能将残留数据认作完成回执。
	b.reader.Split(func(data []byte, _ bool) (advance int, token []byte, err error) {
		return bufio.ScanLines(data, false)
	})
	b.stop = context.AfterFunc(ctx, b.disconnect)
	info, err = native.PrivateSocket(a.socket)
	if err != nil || !os.SameFile(before, info) {
		b.close()
		return nil, native.ErrTargetChanged
	}
	raw, err := sonic.Marshal(req)
	if err != nil {
		b.close()
		return nil, native.ErrNative
	}
	if err := native.WriteLine(ctx, conn, raw, b.disconnect); err != nil {
		b.close()
		return nil, err
	}
	return b, nil
}

func (b *bridge) read(ctx context.Context) (frame, error) {
	var out frame
	if !b.reader.Scan() || !utf8.Valid(b.reader.Bytes()) || sonic.Unmarshal(b.reader.Bytes(), &out) != nil {
		return frame{}, cmp.Or(ctx.Err(), native.ErrNative)
	}
	if out.Type != enum.AgentEventError {
		return out, ctx.Err()
	}
	switch out.Reason {
	case enum.AgentReasonApprovalRequired:
		return frame{}, native.ErrApprovalRequired
	case enum.AgentReasonHistoryChanged:
		return frame{}, native.ErrHistoryChanged
	case enum.AgentReasonBusy:
		return frame{}, native.ErrBusy
	case enum.AgentReasonUnsupported:
		return frame{}, native.ErrUnsupported
	case enum.AgentReasonTargetChanged:
		return frame{}, native.ErrTargetChanged
	case enum.AgentReasonOutputLimit:
		return frame{}, native.ErrOutputLimit
	default:
		return frame{}, native.ErrNative
	}
}
