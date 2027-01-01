package skills

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode"

	"github.com/samber/lo"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

// Options 对应安装参数。Project 为项目根，Dir 为不附加工具路径的技能目录。
type Options struct {
	Interactive, JSON               bool
	Names, Agents                   []string
	Project, Dir                    string
	All, Global, Yes, DryRun, Force bool
}

type agent struct {
	id, label, command, project, global string
}

type change struct {
	path string
	data []byte
	info fs.FileInfo
	same bool
}

func invalidSelection() error {
	return ierr.New(ierr.ErrValidation, i18n.T(constant.SkillsMsgInvalidSelection))
}

func (o Options) validate() error {
	if o.Dir != constant.EmptyString &&
		(len(o.Agents) != constant.SkillNone || o.Project != constant.EmptyString || o.Global) ||
		o.Global && o.Project != constant.EmptyString {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.SkillsMsgInvalidScope))
	}
	if o.All && len(o.Names) != constant.SkillNone {
		return invalidSelection()
	}
	return nil
}

func (o Options) destination() (root string, dirs []string, err error) {
	base := cmp.Or(o.Dir, o.Project, constant.SkillCurrentDir)
	if o.Global || base == constant.SkillHomeAlias || strings.HasPrefix(base, constant.SkillHomeAlias+constant.SkillSeparator) {
		home, err := os.UserHomeDir()
		if err != nil {
			return constant.EmptyString, nil, err
		}
		base = filepath.Join(home, strings.TrimPrefix(base, constant.SkillHomeAlias))
	}
	root, err = filepath.Abs(base)
	if err != nil || strings.TrimSpace(base) == constant.EmptyString || strings.IndexFunc(root, unicode.IsControl) >= constant.SkillNone {
		return constant.EmptyString, nil, invalidSelection()
	}
	if o.Dir != constant.EmptyString {
		return root, []string{constant.SkillCurrentDir}, nil
	}
	for _, id := range o.Agents {
		a, found := lo.Find(agents, func(a agent) bool { return a.id == id })
		if !found {
			return constant.EmptyString, nil, invalidSelection()
		}
		dirs = append(dirs, lo.Ternary(o.Global, a.global, a.project))
	}
	if len(dirs) == constant.SkillNone {
		return constant.EmptyString, nil, invalidSelection()
	}
	return root, lo.Uniq(dirs), nil
}

func (o Options) selectSkills(c catalog) ([]skill, error) {
	if o.All {
		return c.Skills, nil
	}
	var picked []skill
	for _, name := range lo.Uniq(o.Names) {
		s, found := lo.Find(c.Skills, func(s skill) bool { return s.Name == name })
		if !found {
			return nil, invalidSelection()
		}
		picked = append(picked, s)
	}
	if len(picked) == constant.SkillNone {
		return nil, invalidSelection()
	}
	return picked, nil
}

// Install 共用交互和脚本的预检，任何文件冲突都在创建目录前报告。
func Install(ctx context.Context, in io.Reader, out io.Writer, requested, build string, o Options) error {
	if err := o.validate(); err != nil {
		return err
	}
	w := wizard{in: in, out: out, requested: requested}
	if o.Interactive && (!w.interactive() || o.Yes) {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.SkillsMsgTTYRequired))
	}
	if !o.Interactive && ((!o.All && len(o.Names) == constant.SkillNone) || (len(o.Agents) == constant.SkillNone && o.Dir == constant.EmptyString)) {
		return invalidSelection()
	}
	c, err := load(ctx, requested, build)
	if err != nil {
		return err
	}
	if o.Interactive {
		if err := w.choose(ctx, c, &o); err != nil {
			return err
		}
	}
	picked, err := o.selectSkills(c)
	if err != nil {
		return err
	}
	base, dirs, err := o.destination()
	if err != nil {
		return err
	}
	root, subdir, err := openDestination(base)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() //nolint:errcheck // 文件已在提交前关闭
	changes, err := plan(root, subdir, dirs, picked)
	if err != nil {
		return err
	}
	return w.install(ctx, root, changes, o, c.Version)
}

func (w wizard) install(ctx context.Context, root *os.Root, changes []change, o Options, version string) error {
	report := installReport{Version: version, DryRun: o.DryRun}
	for _, item := range changes {
		action := constant.SkillActionCreate
		switch {
		case item.same:
			action = constant.SkillActionSame
		case item.info != nil:
			action = constant.SkillActionReplace
		}
		report.Changes = append(report.Changes, installChange{Path: filepath.Join(root.Name(), item.path), Action: action})
	}
	if o.Interactive {
		if err := report.preview(w.out, true); err != nil {
			return err
		}
	}
	if !o.DryRun {
		if err := w.commit(ctx, root, changes, o); err != nil {
			return err
		}
	}
	if o.JSON {
		return ui.JSONEncoder(w.out).Encode(report)
	}
	if !o.Interactive {
		if err := report.preview(w.out, false); err != nil {
			return err
		}
	}
	if o.DryRun {
		return nil
	}
	written := lo.CountBy(changes, func(item change) bool { return !item.same })
	_, err := fmt.Fprintln(w.out, constant.NewlineLF+fmt.Sprintf(i18n.T(constant.SkillsMsgDone), written, len(changes)-written))
	return err
}

func (w wizard) commit(ctx context.Context, root *os.Root, changes []change, o Options) error {
	if !o.Force && slices.ContainsFunc(changes, func(item change) bool { return item.info != nil && !item.same }) {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.SkillsMsgConflict))
	}
	if o.Interactive {
		if err := w.confirm(ctx); err != nil {
			return err
		}
	}
	return apply(ctx, root, changes)
}

type installChange struct {
	Path   string `json:"path"`
	Action string `json:"action"`
}

type installReport struct {
	Version string          `json:"version"`
	DryRun  bool            `json:"dryRun"`
	Changes []installChange `json:"changes"`
}

func (r installReport) preview(out io.Writer, interactive bool) error {
	var doc strings.Builder
	title := constant.SkillPackageLabel + r.Version
	if r.DryRun {
		title += constant.ClientGap + i18n.T(constant.SkillsMsgPreview)
	}
	if interactive {
		title = ui.SectionTitle(title)
	} else {
		title = constant.SkillHeading + title + constant.NewlineLF
	}
	fmt.Fprintln(&doc, title)
	for _, item := range r.Changes {
		action := i18n.T(constant.SkillsMsgNew)
		switch item.Action {
		case constant.SkillActionSame:
			action = i18n.T(constant.SkillsMsgSame)
		case constant.SkillActionReplace:
			action = i18n.T(constant.SkillsMsgReplace)
		}
		path := item.Path
		if !interactive {
			action = constant.SkillItemPrefix + action
			path = ui.Code(path)
		}
		fmt.Fprintln(&doc, action+constant.ClientGap+path)
	}
	_, err := fmt.Fprint(out, doc.String())
	return err
}

func targetError(file string) error {
	return ierr.Newf(ierr.ErrValidation, i18n.T(constant.SkillsMsgInvalidTarget), file)
}

// 锁定最近的已有目录。预览和写入复用同一目录句柄，缺失的后缀留到确认后创建。
func openDestination(base string) (root *os.Root, subdir string, err error) {
	anchor := base
	for {
		info, statErr := os.Stat(anchor)
		if !errors.Is(statErr, fs.ErrNotExist) {
			if statErr != nil || !info.IsDir() {
				return nil, constant.EmptyString, targetError(base)
			}
			break
		}
		anchor = filepath.Dir(anchor)
	}
	root, err = os.OpenRoot(anchor)
	if err != nil {
		return nil, constant.EmptyString, targetError(base)
	}
	subdir, err = filepath.Rel(anchor, base)
	if err != nil || !stableRoot(root) {
		_ = root.Close() //nolint:errcheck // 预检失败
		return nil, constant.EmptyString, targetError(base)
	}
	return root, subdir, nil
}

func stableRoot(root *os.Root) bool {
	path := root.Name()
	resolved, err := filepath.EvalSymlinks(path)
	// macOS 的 /var 和 /tmp 是系统级 /private 别名。
	systemAlias := runtime.GOOS == constant.ClientDarwin && resolved == constant.SkillPrivatePrefix+path
	if err != nil || resolved != path && !systemAlias {
		return false
	}
	pinned, err := root.Stat(constant.SkillCurrentDir)
	if err != nil {
		return false
	}
	current, err := os.Stat(path)
	return err == nil && os.SameFile(pinned, current)
}

func plan(root *os.Root, subdir string, dirs []string, picked []skill) ([]change, error) {
	var changes []change
	for _, dir := range dirs {
		for _, s := range picked {
			item := change{path: filepath.Join(subdir, dir, s.Name, constant.SkillFile), data: s.data}
			if err := item.inspect(root); err != nil {
				return nil, targetError(filepath.Join(root.Name(), item.path))
			}
			changes = append(changes, item)
		}
	}
	return changes, nil
}

func (item *change) inspect(root *os.Root) error {
	for dir := filepath.Dir(item.path); dir != constant.SkillCurrentDir; dir = filepath.Dir(dir) {
		st, err := root.Lstat(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil || !st.IsDir() {
			return fs.ErrInvalid
		}
	}
	st, err := root.Lstat(item.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil || !st.Mode().IsRegular() {
		return fs.ErrInvalid
	}
	item.info = st
	if st.Size() != int64(len(item.data)) {
		return nil
	}
	data, err := root.ReadFile(item.path)
	item.same = bytes.Equal(data, item.data)
	return err
}

func (item change) stable(root *os.Root) bool {
	check := change{path: item.path, data: item.data}
	if err := check.inspect(root); err != nil || item.same != check.same {
		return false
	}
	if item.info == nil || check.info == nil {
		return item.info == check.info
	}
	return os.SameFile(item.info, check.info) && item.info.Size() == check.info.Size() && item.info.ModTime().Equal(check.info.ModTime())
}

func apply(ctx context.Context, root *os.Root, changes []change) error {
	if !stableRoot(root) || slices.ContainsFunc(changes, func(item change) bool { return !item.stable(root) }) {
		return ierr.New(ierr.ErrValidation, i18n.T(constant.SkillsMsgChanged))
	}
	for _, item := range changes {
		if err := ctx.Err(); err != nil {
			return err
		}
		if item.same {
			continue
		}
		if err := item.write(root); err != nil {
			return targetError(filepath.Join(root.Name(), item.path))
		}
	}
	return nil
}

func (item change) write(root *os.Root) error {
	dir := filepath.Dir(item.path)
	if err := root.MkdirAll(dir, constant.SkillFolderMode); err != nil {
		return err
	}
	tmp := filepath.Join(dir, constant.SkillTempPrefix+rand.Text())
	file, err := root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, constant.SkillFileMode)
	if err != nil {
		return err
	}
	defer func() { _ = root.Remove(tmp) }() //nolint:errcheck // 提交后清理临时文件
	_, writeErr := file.Write(item.data)
	if err := file.Close(); err != nil {
		return err
	}
	if writeErr != nil {
		return writeErr
	}
	if item.info != nil {
		return root.Rename(tmp, item.path)
	}
	// 新装用 Link 原子提交，预检后出现的同名文件也不会被覆盖。
	return root.Link(tmp, item.path)
}
