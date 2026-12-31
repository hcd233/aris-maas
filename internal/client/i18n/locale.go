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
)

//go:embed locales/*.json
var catalogs embed.FS

var (
	validTag    = regexp.MustCompile(languageTagPattern)
	englishText = sync.OnceValue(func() map[string]string { return load(english) })
	processText = sync.OnceValue(func() map[string]string {
		if locale := detect(); locale != english {
			return load(locale)
		}
		return englishText()
	})
)

func load(locale string) map[string]string {
	data, err := catalogs.ReadFile(catalogDirectory + locale + catalogSuffix)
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
	if text := processText()[key]; text != unset {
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
	case chinese, english, japanese:
		return value
	}
	tag := stripLocale(preferred)
	if !validTag.MatchString(tag) {
		tag = stripLocale(cmp.Or(strings.TrimSpace(lcAll), strings.TrimSpace(lcMessages), lang))
	}
	if validTag.MatchString(tag) {
		tag, _, _ = strings.Cut(tag, scriptSeparator)
		tag, _, _ = strings.Cut(tag, regionSeparator)
		switch tag = strings.ToLower(tag); tag {
		case chinese, japanese:
			return tag
		}
	}
	return english
}

func stripLocale(value string) string {
	value, _, _ = strings.Cut(strings.TrimSpace(value), encodingSeparator)
	value, _, _ = strings.Cut(value, modifierSeparator)
	return value
}

func detect() string {
	override := strings.ToLower(strings.TrimSpace(os.Getenv(overrideEnv)))
	var preferred string
	if runtime.GOOS == darwin && override != english && override != chinese && override != japanese {
		preferred = macOSLanguage()
	}
	return Resolve(
		override,
		preferred,
		os.Getenv(allEnv),
		os.Getenv(messagesEnv),
		os.Getenv(langEnv),
	)
}

func macOSLanguage() string {
	ctx, cancel := context.WithTimeout(context.Background(), preferenceTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, defaultsPath, readPreference, globalDomain, languagesKey).Output()
	if err != nil {
		return unset
	}
	// defaults 的数组格式为 ("zh-Hans-CN", en)，仅取第一项，绝不执行输出内容。
	list, opened := strings.CutPrefix(strings.TrimSpace(string(out)), listStart)
	list, closed := strings.CutSuffix(list, listEnd)
	if !opened || !closed {
		return unset
	}
	first, _, _ := strings.Cut(list, itemSeparator)
	first = strings.TrimSpace(first)
	if value, quoted := strings.CutPrefix(first, itemQuote); quoted {
		if value, ok := strings.CutSuffix(value, itemQuote); ok {
			return value
		}
		return unset
	}
	return first
}
