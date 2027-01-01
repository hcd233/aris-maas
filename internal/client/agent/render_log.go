package agent

import (
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/enum"
	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

var (
	plainLogEncoder = newLogEncoder(false)
	colorLogEncoder = newLogEncoder(true)
)

func newLogEncoder(color bool) zapcore.Encoder {
	cfg := zap.NewDevelopmentEncoderConfig()
	cfg.SkipLineEnding = true // 命令行统一写换行并检查输出错误。
	if color {
		cfg.EncodeLevel = zapcore.CapitalColorLevelEncoder
	}
	return zapcore.NewConsoleEncoder(cfg)
}

// Log 用原始事件时间和事件码回放日志，窄屏也保持每个事件一行。
func (r Renderer) Log(e LogEntry) string {
	if !e.valid() {
		return constant.EmptyString
	}
	if r.Markdown {
		return e.markdown()
	}
	encoder := plainLogEncoder
	if _, off := os.LookupEnv(constant.ClientNoColorEnv); r.Color && !off {
		encoder = colorLogEncoder
	}
	level, err := zapcore.ParseLevel(e.Level)
	if err != nil {
		return constant.EmptyString
	}
	buf, err := encoder.EncodeEntry(zapcore.Entry{
		Time: e.Time.Local(), Level: level, LoggerName: constant.AgentLogName, Message: e.Event,
	}, e.fields())
	if err != nil {
		return constant.EmptyString
	}
	defer buf.Free()
	return buf.String()
}

func (e LogEntry) markdown() string {
	parts := []string{
		constant.ClientMarkdownItem + ui.Code(e.Time.Local().Format(time.RFC3339Nano)),
		constant.AgentMarkdownBold + strings.ToUpper(e.Level) + constant.AgentMarkdownBold,
		ui.Code(e.Event),
	}
	for _, field := range e.fields() {
		var value string
		switch field.Type {
		case zapcore.StringType:
			value = field.String
		case zapcore.DurationType:
			value = time.Duration(field.Integer).String()
		default:
			value = strconv.FormatInt(field.Integer, constant.DecimalBase)
		}
		parts = append(parts, ui.Code(field.Key+constant.AgentEnvSeparator+value))
	}
	return strings.Join(parts, constant.ClientSpace)
}

func (e LogEntry) fields() []zap.Field {
	fields := []zap.Field{}
	if e.PID != constant.CLIPendingPID {
		fields = append(fields, zap.Int(constant.AgentLogPID, e.PID))
	}
	if e.Tool != constant.AgentLogEmpty {
		fields = append(fields, zap.String(constant.AgentLogTool, e.Tool))
	}
	if e.Action != constant.AgentLogEmpty {
		fields = append(fields, zap.String(constant.AgentLogAction, e.Action))
	}
	if e.Reason != constant.AgentLogEmpty {
		fields = append(fields, zap.String(constant.AgentLogReason, e.Reason))
	}
	if e.TraceID != constant.AgentLogEmpty {
		fields = append(fields, zap.String(constant.AgentLogTraceID, e.TraceID))
	}
	if e.Duration > constant.AgentLogNoCount {
		fields = append(fields, zap.Duration(constant.AgentLogDuration, e.Duration))
	}
	// 扫描中断时只有跳过数，不能把未测量的目录和会话显示成零。
	if e.Event == enum.AgentLogToolReady || e.Workspaces != constant.AgentLogNoCount || e.Sessions != constant.AgentLogNoCount {
		fields = append(fields, zap.Int(constant.AgentLogWorkspaces, e.Workspaces), zap.Int(constant.AgentLogSessions, e.Sessions))
	}
	if e.Event == enum.AgentLogToolReady || e.Event == enum.AgentLogToolDegraded {
		fields = append(fields, zap.Int(constant.AgentLogSkipped, e.Skipped))
	}
	return fields
}
