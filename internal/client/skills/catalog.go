// Package skills 为 aris 客户端提供官方 Skill 目录与安装向导。
package skills

import (
	"archive/tar"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/hcd233/aris-maas/internal/client/i18n"
	"github.com/hcd233/aris-maas/internal/client/ui"
	"github.com/hcd233/aris-maas/internal/client/update"
	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
)

//go:embed catalog/aris-*/SKILL.md
var bundled embed.FS

var validName = regexp.MustCompile(constant.SkillNamePattern)

type skill struct {
	Name        string `json:"name" yaml:"name"`
	Description string `json:"description" yaml:"description"`
	data        []byte
}
type catalog struct {
	Version string   `json:"version"`
	Skills  []skill  `json:"skills"`
	Agents  []string `json:"agents"`
}

func load(ctx context.Context, requested, build string) (catalog, error) {
	c := catalog{Version: build}
	var err error
	if requested == constant.SkillBundledVersion {
		err = c.loadBundled()
	} else {
		data, tag, downloadErr := update.DownloadSkills(ctx, requested)
		if downloadErr != nil {
			return catalog{}, downloadErr
		}
		c.Version = tag
		err = c.loadRelease(data)
	}
	if err != nil || len(c.Skills) == constant.SkillNone {
		return catalog{}, invalidPackage()
	}
	slices.SortFunc(c.Skills, func(a, b skill) int { return cmp.Compare(a.Name, b.Name) })
	for _, a := range agents {
		c.Agents = append(c.Agents, a.id)
	}
	return c, nil
}

func invalidPackage() error {
	return ierr.New(ierr.ErrValidation, i18n.T(constant.SkillsMsgBadPackage))
}

func (c *catalog) loadBundled() error {
	paths, err := fs.Glob(bundled, constant.SkillBundlePattern)
	if err != nil {
		return err
	}
	for _, file := range paths {
		data, err := bundled.ReadFile(file)
		if err != nil {
			return err
		}
		if err := c.add(strings.TrimPrefix(file, constant.SkillBundlePrefix), data); err != nil {
			return err
		}
	}
	return nil
}

func (c *catalog) loadRelease(data []byte) error {
	gz, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		return err
	}
	// 先限制整个解压流（包括 tar 扩展头）并读到 gzip 末尾，确保 CRC 也通过。
	raw, readErr := io.ReadAll(io.LimitReader(gz, constant.SkillMaxExpanded+constant.SkillProbeByte))
	if err := gz.Close(); err != nil || readErr != nil || len(raw) > constant.SkillMaxExpanded {
		return invalidPackage()
	}
	tr := tar.NewReader(bytes.NewReader(raw))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil || h.Typeflag != tar.TypeReg || h.Size > constant.SkillMaxDocument {
			return invalidPackage()
		}
		doc, err := io.ReadAll(tr)
		if err != nil {
			return err
		}
		if err := c.add(h.Name, doc); err != nil {
			return err
		}
	}
}

func (c *catalog) add(file string, data []byte) error {
	name, leaf, ok := strings.Cut(file, constant.SkillSeparator)
	if !ok || leaf != constant.SkillFile || len(name) > constant.SkillMaxName || !validName.MatchString(name) || !utf8.Valid(data) || len(data) > constant.SkillMaxDocument {
		return invalidPackage()
	}
	if slices.ContainsFunc(c.Skills, func(s skill) bool { return s.Name == name }) {
		return invalidPackage()
	}
	doc, ok := bytes.CutPrefix(data, []byte(constant.SkillHeaderStart))
	header, body, closed := bytes.Cut(doc, []byte(constant.SkillHeaderEnd))
	if !ok || !closed || len(bytes.TrimSpace(body)) == constant.SkillNone {
		return invalidPackage()
	}
	var s skill
	if err := yaml.Unmarshal(header, &s); err != nil || s.Name != name || strings.TrimSpace(s.Description) == constant.EmptyString ||
		len(s.Description) > constant.SkillMaxDescription || strings.IndexFunc(s.Description, unicode.IsControl) >= constant.SkillNone {
		return invalidPackage()
	}
	s.data = data
	c.Skills = append(c.Skills, s)
	return nil
}

// List 只输出目录元数据，供人或脚本选择。
func List(ctx context.Context, out io.Writer, requested, build string, json bool) error {
	c, err := load(ctx, requested, build)
	if err != nil {
		return err
	}
	if json {
		return ui.JSONEncoder(out).Encode(c)
	}
	var doc strings.Builder
	fmt.Fprintln(&doc, constant.SkillHeading+constant.SkillPackageLabel+c.Version+constant.NewlineLF)
	for _, s := range c.Skills {
		fmt.Fprintln(&doc, constant.SkillItemPrefix+ui.Code(s.Name)+constant.ClientGap+s.description(requested))
	}
	fmt.Fprintln(&doc, constant.NewlineLF+constant.SkillSection+i18n.T(constant.SkillsMsgAgents)+constant.NewlineLF)
	_, err = fmt.Fprintln(out, doc.String()+strings.Join(c.Agents, constant.CommaSpaceSeparator))
	return err
}

// 随包发布的技能可本地化，远端归档中的说明按原文展示。
func (s skill) description(requested string) string {
	if requested == constant.SkillBundledVersion {
		switch s.Name {
		case constant.SkillCLISkill:
			return i18n.T(constant.SkillsMsgCLI)
		case constant.SkillMemorySkill:
			return i18n.T(constant.SkillsMsgMemory)
		}
	}
	return s.Description
}
