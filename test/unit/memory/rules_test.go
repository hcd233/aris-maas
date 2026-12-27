package memory_test

import (
	"errors"
	"strings"
	"testing"

	m "github.com/hcd233/aris-mass/internal/common/memoryview"
	rules "github.com/hcd233/aris-mass/internal/domain/memory"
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
	u := m.Usage{Count: 9, Chars: 11200}
	_, e := rules.CheckQuota("task", u, nil, note(950))
	var v *m.QuotaViolation
	if !errors.As(e, &v) || v.OverBy != 150 || v.Remaining != 800 {
		t.Fatal(e)
	}
	r, e := rules.CheckQuota("task", u, note(1000), note(1500))
	if e != nil || r.Chars != 11700 {
		t.Fatal(r, e)
	}
	for _, l := range rules.Limits() {
		full := m.Usage{Count: l.Count, Chars: l.Chars}
		if _, e := rules.CheckQuota(l.Kind, full, nil, note(5)); e == nil {
			t.Fatal(l)
		}
		if _, e := rules.CheckQuota(l.Kind, full, note(4), note(3)); e != nil {
			t.Fatal(e)
		}
		if _, e := rules.CheckQuota(l.Kind, full, note(3), note(4)); e == nil {
			t.Fatal(l)
		}
		if _, e := rules.CheckQuota(l.Kind, m.Usage{}, nil, note(l.PerItem+1)); e == nil {
			t.Fatal(l)
		}
		if _, e := rules.CheckQuota(l.Kind, m.Usage{}, nil, note(l.PerItem)); e != nil {
			t.Fatal(e)
		}
	}
}
