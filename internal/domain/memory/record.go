// Package memory defines personal project memory and publication rules.
package memory

import (
	"strings"
	"unicode/utf8"

	"github.com/hcd233/aris-maas/internal/common/constant"
	"github.com/hcd233/aris-maas/internal/common/ierr"
	view "github.com/hcd233/aris-maas/internal/common/memoryview"
)

func clean(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(s, windowsNewline, newline), carriageReturn, newline))
}

func valid(s string, limit int) bool {
	return s != "" && utf8.ValidString(s) && !strings.ContainsRune(s, 0) && (limit == 0 || utf8.RuneCountInString(s) <= limit)
}

func ProjectName(s string) (string, error) {
	s = strings.TrimSpace(s)
	if !valid(s, constant.MemoryProjectNameLimit) || strings.ContainsAny(s, windowsNewline) {
		return "", ierr.New(ierr.ErrBadRequest, "invalid project name")
	}
	return s, nil
}

func NormalizeProject(name, description string) (view.Project, error) {
	name, err := ProjectName(name)
	if err != nil {
		return view.Project{}, err
	}
	description = clean(description)
	if !valid(description, constant.MemoryProjectDescriptionLimit) {
		return view.Project{}, ierr.New(ierr.ErrBadRequest, "invalid project description")
	}
	return view.Project{Name: name, Description: description}, nil
}

func NormalizeText(t view.Text) (view.Text, error) {
	t = view.Text{Title: clean(t.Title), Description: clean(t.Description), Body: clean(t.Body)}
	if !valid(t.Title, constant.MemoryTitleLimit) || !valid(t.Description, constant.MemoryDescriptionLimit) || !valid(t.Body, 0) {
		return view.Text{}, ierr.New(ierr.ErrBadRequest, "invalid memory fields")
	}
	return t, nil
}

func NormalizePreference(s string) (string, error) {
	s = clean(s)
	if !valid(s, constant.MemoryPreferenceLimit) {
		return "", ierr.New(ierr.ErrBadRequest, "invalid preference")
	}
	return s, nil
}
