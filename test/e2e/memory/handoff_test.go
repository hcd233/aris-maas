//go:build !windows

package memory_test

import (
	"context"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/bytedance/sonic"
	"github.com/google/uuid"
	"github.com/hcd233/aris-maas/internal/client/api"
	"github.com/hcd233/aris-maas/internal/client/config"
	"github.com/hcd233/aris-maas/internal/client/memory"
	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	"github.com/hcd233/aris-maas/internal/dto"
	"github.com/hcd233/aris-maas/internal/infrastructure/database/model"
)

func TestMemoryCrossDeviceHandoff(t *testing.T) {
	t.Parallel()
	db := databaseFor(t)
	a := actor(t, db)
	b := model.ProxyAPIKey{UserID: a.UserID, Name: "reader", Key: uuid.NewString()}
	must(t, db.Create(&b).Error)
	other := actor(t, db)
	app := appFor(t, db)
	l, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	must(t, err)
	go func() {
		if err := app.Listener(l); err != nil {
			t.Error(err)
		}
	}()
	t.Cleanup(func() { must(t, app.Shutdown()) })
	binary := filepath.Join(t.TempDir(), "aris")
	build := exec.CommandContext(t.Context(), "go", "build", "-buildvcs=false")
	build.Args = append(build.Args, "-o", binary, "./cmd/client")
	build.Dir = "../../.."
	if data, err := build.CombinedOutput(); err != nil {
		t.Fatal(err, string(data))
	}
	host := "http://" + l.Addr().String()
	device := func(key string) string {
		home := t.TempDir()
		must(t, config.NewStore(config.Paths{Root: filepath.Join(home, ".aris")}).Save(t.Context(), config.Config{Host: host, APIKey: key}))
		return home
	}
	writer, reader, outsider := device(secret(t, db, a)), device(b.Key), device(secret(t, db, other))
	run := func(home string, ok bool, args ...string) string {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
		defer cancel()
		var cmd *exec.Cmd
		interactive := slices.Contains(args, "--interactive")
		if interactive {
			cmd = exec.CommandContext(ctx, "python3", "fixtures/memory_pty.py")
			cmd.Args = append(cmd.Args, binary)
		} else {
			cmd = exec.CommandContext(ctx, binary)
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		}
		cmd.Args = append(cmd.Args, args...)
		if !interactive {
			cmd.Args = append(cmd.Args, "--json")
		}
		cmd.Env = append(os.Environ(), "HOME="+home, "ARIS_LANG=en")
		data, e := cmd.CombinedOutput()
		if (e == nil) != ok || (!interactive && !sonic.Valid(data)) || (!ok && strings.Contains(string(data), "私有正文")) {
			t.Fatalf("%v: %v %s", args, e, data)
		}
		return string(data)
	}
	for _, home := range []string{writer, outsider} {
		run(home, true, "project", "create", "demo", "--description", "跨设备")
	}
	if res := run(writer, false, "memory", "publish", "--project", "demo", "--kind", "task", "--interactive"); !strings.Contains(res, "canceled") {
		t.Fatal(res)
	}
	var drafts int64
	must(t, db.Model(&model.ProjectMemory{}).Count(&drafts).Error)
	if drafts != 0 {
		t.Fatal("a paste must not confirm its own publication")
	}
	entries := map[string]string{}
	for _, kind := range []string{"knowledge", "task", "experience"} {
		var item m.EntryMeta
		data := run(writer, true, "memory", "publish", "--project", "demo", "--kind", kind, "--title", "连接排查", "--description", "超时", "--text", "私有正文"+kind)
		must(t, sonic.UnmarshalString(data, &item))
		if item.ID == "" || item.Version != 1 || strings.Contains(data, "私有正文") || strings.Contains(data, "超时") {
			t.Fatal(data)
		}
		entries[kind] = item.ID
	}
	// 旧版凭证未绑定草稿，不能替本次写入报成功，也不能重复发布。
	var prior model.ProjectMemory
	must(t, db.Where("user_id = ? AND kind = ?", a.UserID, "task").First(&prior).Error)
	legacy, err := sonic.Marshal(memory.Pending{
		Host: host, UserID: a.UserID, Project: "demo", Operation: "memory", RequestID: prior.RequestID,
	})
	must(t, err)
	path := filepath.Join(writer, ".aris", "memory-"+prior.RequestID+".pending")
	must(t, os.WriteFile(path, legacy, 0o600))
	msg := run(writer, false, "memory", "publish", "--project", "demo", "--kind", "experience",
		"--title", "新条目", "--description", "描述", "--text", "私有正文")
	if !strings.Contains(msg, "pending_request_mismatch") || !strings.Contains(msg, entries["task"]) {
		t.Fatal(msg)
	}
	list := func() m.EntryMeta {
		t.Helper()
		data := run(reader, true, "memory", "list", "--project", "demo", "--kind", "experience")
		var page m.EntryPage
		must(t, sonic.UnmarshalString(data, &page))
		if len(page.Items) != 1 || page.Items[0].ID != entries["experience"] || strings.Contains(data, "私有正文") || strings.Contains(data, `"body"`) {
			t.Fatal(data)
		}
		return page.Items[0]
	}
	before := list()
	get := []string{"memory", "get", before.ID, "--project", "demo", "--if-version", "1"}
	run(outsider, false, get...)
	// CLI 删除前会先读预览，直接发 DELETE 才能覆盖服务端的跨账号写入检查。
	foreign := api.New(host, secret(t, db, other), nil)
	_, err = foreign.MemoryDelete(t.Context(), &dto.MemoryDeleteReq{
		Project: "demo", ID: before.ID, ExpectedVersion: before.Version,
	})
	if failure, ok := errors.AsType[*api.MemoryError](err); !ok || failure.Reason != "memory_not_found" {
		t.Fatalf("cross-account delete: %v", err)
	}
	if !strings.Contains(run(reader, true, get...), "私有正文experience") {
		t.Fatal("missing body")
	}
	run(writer, true, "memory", "update", before.ID, "--project", "demo", "--description", "串读", "--if-version", "1")
	if data := run(reader, false, get...); !strings.Contains(data, "version_conflict") {
		t.Fatal(data)
	}
	after := list()
	if after.Version != 2 || after.Description != "串读" || !after.UpdatedAt.After(before.UpdatedAt) {
		t.Fatal(after)
	}
	run(writer, true, "memory", "update", entries["task"], "--project", "demo", "--status", "done", "--if-version", "1")
	if res := run(writer, true, "preference", "set", "--if-version", "0", "--text", "中文"); strings.Contains(res, "中文") {
		t.Fatal("preference body in receipt")
	}
	var prefs dto.MemoryGetPreferenceRsp
	must(t, sonic.UnmarshalString(run(reader, true, "preference", "get"), &prefs))
	if prefs.Body != "中文" || prefs.UsedChars != 2 || prefs.MaxChars != 10000 {
		t.Fatal("missing preference")
	}
	run(writer, true, "preference", "clear", "--if-version", "1", "--yes")
	stale := run(reader, false, "memory", "delete", after.ID, "--project", "demo", "--if-version", "1", "--yes")
	if !strings.Contains(stale, "version_conflict") {
		t.Fatal(stale)
	}
	run(reader, true, "memory", "delete", after.ID, "--project", "demo", "--if-version", "2", "--yes")
	run(writer, false, "memory", "get", after.ID, "--project", "demo")
	var project m.Project
	must(t, sonic.UnmarshalString(run(reader, true, "project", "get", "demo"), &project))
	must(t, sonic.UnmarshalString(run(writer, true, "project", "update", "demo", "--name", "新 项目", "--if-version", strconv.FormatInt(project.Version, 10)), &project))
	run(reader, false, "project", "get", "demo")
	run(writer, true, "project", "delete", "新 项目", "--if-version", strconv.FormatInt(project.Version, 10), "--interactive")
	run(reader, false, "project", "get", "新 项目")
	must(t, db.Model(&b).Update("deleted_at", 1).Error)
	run(reader, false, "project", "list")
	run(writer, true, "project", "list")
	must(t, sonic.UnmarshalString(run(outsider, true, "project", "get", "demo"), &project))
	run(outsider, true, "project", "delete", "demo", "--if-version", strconv.FormatInt(project.Version, 10), "--yes")
	run(outsider, false, "project", "get", "demo")
}
