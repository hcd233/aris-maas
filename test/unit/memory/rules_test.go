package memory_test

import (
	"errors"
	"strings"
	"testing"

	m "github.com/hcd233/aris-maas/internal/common/memoryview"
	rules "github.com/hcd233/aris-maas/internal/domain/memory"
)

func TestTextRules(t *testing.T) {
	t.Parallel()
	x, err := rules.NormalizeText(m.Text{Title: " A ", Description: "é", Body: "甲\r\n乙"})
	if err != nil || x.Chars() != 6 || x.Body != "甲\n乙" {
		t.Fatal(x, err)
	}
	for _, d := range []string{" ", strings.Repeat("界", 121), "\xff"} {
		x.Description = d
		if _, e := rules.NormalizeText(x); e == nil {
			t.Fatal(len(d))
		}
	}
	for n := range 2 {
		_, e := rules.NormalizeProject(" 项目 ", strings.Repeat("甲", 200+n))
		if (e == nil) != (n == 0) {
			t.Fatal(e)
		}
	}
}

func TestQuotaDelta(t *testing.T) {
	t.Parallel()
	note := func(n int) *m.Text { return &m.Text{Title: "A", Description: "B", Body: strings.Repeat("中", n-2)} }
	for _, l := range rules.Limits() {
		if l.PerItem != 5000 {
			t.Fatal(l)
		}
		full := m.Usage{Count: l.Count}
		var v *m.QuotaViolation
		if _, e := rules.CheckQuota(l.Kind, full, nil, note(5)); !errors.As(e, &v) || v.Dimension != "count" || v.OverBy != 1 {
			t.Fatal(l, e, v)
		}
		if _, e := rules.CheckQuota(l.Kind, full, note(4), note(3)); e != nil {
			t.Fatal(l, e)
		}
		if _, e := rules.CheckQuota(l.Kind, m.Usage{}, nil, note(l.PerItem+1)); !errors.As(e, &v) || v.Dimension != "itemChars" || v.OverBy != 1 {
			t.Fatal(l, e, v)
		}
		if _, e := rules.CheckQuota(l.Kind, m.Usage{}, nil, note(l.PerItem)); e != nil {
			t.Fatal(l, e)
		}
	}
	for n := range 2 {
		_, e := rules.NormalizePreference(strings.Repeat("甲", 10000+n))
		if (e == nil) != (n == 0) {
			t.Fatal(e)
		}
	}
}
