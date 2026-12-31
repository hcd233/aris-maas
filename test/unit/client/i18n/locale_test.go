package i18n_test

import (
	"os"
	"regexp"
	"slices"
	"testing"

	"github.com/bytedance/sonic"

	"github.com/hcd233/aris-maas/internal/client/i18n"
)

func TestResolve(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, override, preferred, all, messages, lang, want string
	}{
		{"c preference", "", "C", "", "", "zh_CN", "en"},
		{"system wins", "", "zh-Hans-CN", "", "", "en_US.UTF-8", "zh"},
		{"japanese system wins", "", "ja-JP", "zh_CN", "", "", "ja"},
		{"japanese messages", "", "", "", "JA_jp.UTF-8", "zh", "ja"},
		{"explicit japanese", " JA ", "zh-CN", "", "", "en", "ja"},
		{"unknown system wins", "", "fr-FR", "zh_CN", "", "", "en"},
		{"lc all wins", "", "", "C", "zh_TW", "zh", "en"},
		{"messages wins", "", "", "", "ZH_TW.UTF-8@variant", "en", "zh"},
		{"traditional", "", "", "", "", "zh_TW", "zh"},
		{"script", "", "", "", "", "zh-Hant-HK", "zh"},
		{"unknown", "", "", "", "", "zhx", "en"},
		{"posix", "", "", "", "POSIX", "zh", "en"},
		{"unset", "", "", "", "", "", "en"},
		{"explicit en", "en", "zh", "zh_CN", "zh", "zh", "en"},
		{"explicit zh", "ZH", "en", "C", "", "", "zh"},
		{"unknown override", "fr", "zh-Hans", "C", "", "", "zh"},
		{"malformed system", "", "(invalid)", "", "", "zh_CN", "zh"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := i18n.Resolve(tc.override, tc.preferred, tc.all, tc.messages, tc.lang); got != tc.want {
				t.Fatalf("Resolve = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestResolveOncePerProcess(t *testing.T) {
	t.Setenv("ARIS_LANG", "zh")
	if got := i18n.English("cli.rootShort"); got != "Aris client" {
		t.Fatalf("unexpected machine diagnostic language: %s", got)
	}
	if got := i18n.T("missing.key"); got != "missing.key" {
		t.Fatalf("missing key = %q", got)
	}
	first := i18n.T("cli.rootShort")
	if first != "Aris 客户端" {
		t.Fatalf("ARIS_LANG ignored: %s", first)
	}
	t.Setenv("ARIS_LANG", "en")
	if second := i18n.T("cli.rootShort"); second != first {
		t.Fatalf("language changed from %s to %s", first, second)
	}
}

func TestCatalogs(t *testing.T) {
	t.Parallel()
	read := func(locale string) map[string]string {
		t.Helper()
		data, err := os.ReadFile("../../../../internal/client/i18n/locales/" + locale + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var messages map[string]string
		if err := sonic.Unmarshal(data, &messages); err != nil {
			t.Fatalf("%s: %v", locale, err)
		}
		return messages
	}
	verbs := regexp.MustCompile("%[^a-zA-Z%]*[a-zA-Z%]")
	english := read("en")
	for _, lang := range []string{"zh", "ja"} {
		localized := read(lang)
		if len(localized) != len(english) {
			t.Errorf("%s has %d keys, want %d", lang, len(localized), len(english))
		}
		for key, source := range english {
			value := localized[key]
			if source == "" || value == "" {
				t.Errorf("%s: missing or empty translation for %q", lang, key)
			} else if !slices.Equal(verbs.FindAllString(source, -1), verbs.FindAllString(value, -1)) {
				t.Errorf("%s: format mismatch for %q: %q vs %q", lang, key, source, value)
			}
		}
	}
}
