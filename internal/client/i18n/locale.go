// Package i18n 只选择客户端展示语言，不参与配置、协议或机器输出。
package i18n

import (
	"cmp"
	"context"
	"embed"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"

	"github.com/bytedance/sonic"
	"github.com/hcd233/aris-maas/internal/common/constant"
)

//go:embed locales/*.json
var catalogs embed.FS

var (
	validTag    = regexp.MustCompile(constant.ClientI18nLanguageTagPattern)
	englishText = sync.OnceValue(func() map[string]string { return load(constant.ClientI18nEnglish) })
	processText = sync.OnceValue(func() map[string]string {
		if locale := detect(); locale != constant.ClientI18nEnglish {
			return load(locale)
		}
		return englishText()
	})
)

func load(locale string) map[string]string {
	data, err := catalogs.ReadFile(constant.ClientI18nCatalogDirectory + locale + constant.ClientI18nCatalogSuffix)
	if err != nil {
		panic(err)
	}
	var messages map[string]string
	if err := sonic.Unmarshal(data, &messages); err != nil {
		panic(err)
	}
	return messages
}

// T 首次调用时确定展示语言，找不到译文时回退到英文，再回退到键名。
func T(key string) string {
	if text := processText()[key]; text != constant.ClientI18nUnset {
		return text
	}
	return English(key)
}

// English 为机器诊断提供与终端语言无关的稳定文案。
func English(key string) string {
	return cmp.Or(englishText()[key], key)
}

// Resolve 按显式语言、系统首选、POSIX locale 的优先级选择语言，未知语言回退英文。
func Resolve(override, preferred, lcAll, lcMessages, lang string) string {
	switch value := strings.ToLower(strings.TrimSpace(override)); value {
	case constant.ClientI18nChinese, constant.ClientI18nEnglish, constant.ClientI18nJapanese:
		return value
	}
	tag := stripLocale(preferred)
	if !validTag.MatchString(tag) {
		tag = stripLocale(cmp.Or(strings.TrimSpace(lcAll), strings.TrimSpace(lcMessages), lang))
	}
	if validTag.MatchString(tag) {
		tag, _, _ = strings.Cut(tag, constant.ClientI18nScriptSeparator)
		tag, _, _ = strings.Cut(tag, constant.ClientI18nRegionSeparator)
		switch tag = strings.ToLower(tag); tag {
		case constant.ClientI18nChinese, constant.ClientI18nJapanese:
			return tag
		}
	}
	return constant.ClientI18nEnglish
}

func stripLocale(value string) string {
	value, _, _ = strings.Cut(strings.TrimSpace(value), constant.ClientI18nEncodingSeparator)
	value, _, _ = strings.Cut(value, constant.ClientI18nModifierSeparator)
	return value
}

func detect() string {
	override := strings.ToLower(strings.TrimSpace(os.Getenv(constant.ClientI18nOverrideEnv)))
	var preferred string
	if runtime.GOOS == constant.ClientDarwin && override != constant.ClientI18nEnglish && override != constant.ClientI18nChinese && override != constant.ClientI18nJapanese {
		preferred = macOSLanguage()
	}
	return Resolve(
		override,
		preferred,
		os.Getenv(constant.ClientI18nAllEnv),
		os.Getenv(constant.ClientI18nMessagesEnv),
		os.Getenv(constant.ClientI18nLangEnv),
	)
}

func macOSLanguage() string {
	ctx, cancel := context.WithTimeout(context.Background(), constant.ClientI18nPreferenceTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, constant.ClientI18nDefaultsPath, constant.ClientI18nReadPreference, constant.ClientI18nGlobalDomain, constant.ClientI18nLanguagesKey).Output()
	if err != nil {
		return constant.ClientI18nUnset
	}
	// defaults 的数组格式为 ("zh-Hans-CN", en)，仅取第一项，绝不执行输出内容。
	list, opened := strings.CutPrefix(strings.TrimSpace(string(out)), constant.ClientI18nListStart)
	list, closed := strings.CutSuffix(list, constant.ClientI18nListEnd)
	if !opened || !closed {
		return constant.ClientI18nUnset
	}
	first, _, _ := strings.Cut(list, constant.ClientI18nItemSeparator)
	first = strings.TrimSpace(first)
	if value, quoted := strings.CutPrefix(first, constant.ClientI18nItemQuote); quoted {
		if value, ok := strings.CutSuffix(value, constant.ClientI18nItemQuote); ok {
			return value
		}
		return constant.ClientI18nUnset
	}
	return first
}
