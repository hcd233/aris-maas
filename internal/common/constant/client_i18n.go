package constant

import "time"

const (
	ClientI18nEnglish            = "en"
	ClientI18nChinese            = "zh"
	ClientI18nJapanese           = "ja"
	ClientI18nCatalogDirectory   = "locales/"
	ClientI18nCatalogSuffix      = ".json"
	ClientI18nUnset              = ""
	ClientI18nOverrideEnv        = "ARIS_LANG"
	ClientI18nAllEnv             = "LC_ALL"
	ClientI18nMessagesEnv        = "LC_MESSAGES"
	ClientI18nLangEnv            = "LANG"
	ClientI18nEncodingSeparator  = "."
	ClientI18nModifierSeparator  = "@"
	ClientI18nScriptSeparator    = "-"
	ClientI18nRegionSeparator    = "_"
	ClientI18nLanguageTagPattern = `(?i)^(c|[a-z]{2,8}([-_][a-z0-9]{1,8})*)$`
)

const (
	ClientI18nDefaultsPath      = "/usr/bin/defaults"
	ClientI18nReadPreference    = "read"
	ClientI18nGlobalDomain      = "-g"
	ClientI18nLanguagesKey      = "AppleLanguages"
	ClientI18nPreferenceTimeout = 250 * time.Millisecond
	ClientI18nListStart         = "("
	ClientI18nListEnd           = ")"
	ClientI18nItemSeparator     = ","
	ClientI18nItemQuote         = `"`
)
