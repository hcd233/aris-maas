package constant

// lint rule identifiers
const (
	RuleDTONaming = "architecture.dto_naming"
)

const (
	RuleDTOUntypedField = "dto.untyped_field"

	RuleMagicNumber                 = "magic.number"
	RuleMagicString                 = "magic.string"
	RuleMagicDuration               = "magic.duration"
	RuleAnonymousStruct             = "anonymous_struct"
	RuleLocalConst                  = "style.local_const"
	RuleCommentedCode               = "style.commented_code"
	RuleDocTag                      = "style.doc_tag"
	RuleImplementation              = "style.implementation_name"
	RuleTypeAlias                   = "style.type_alias"
	RuleErrorDeprecatedConstant     = "error.deprecated_constant"
	RuleConstantForwarding          = "constant.forwarding"
	RuleDomainDependency            = "architecture.domain_dependency"
	RuleApplicationDependency       = "architecture.application_dependency"
	RuleDeprecatedApplicationImport = "architecture.deprecated_application_import"
	RuleHandlerDB                   = "architecture.handler_db"
	RuleHandlerDomainDirect         = "architecture.handler_domain_direct"
	RuleHandlerAppDirect            = "architecture.handler_app_direct"
	RuleDTODependency               = "architecture.dto_dependency"
	RuleDatabaseModelDependency     = "architecture.database_model_dependency"
	RuleRootContext                 = "architecture.root_context"
	RuleDBRootContext               = "architecture.db_root_context"
	RulePassthrough                 = "architecture.passthrough"
	RuleHardcodedURL                = "hardcoded.url"
	RuleHardcodedErrorCode          = "hardcoded.error_code"
	RuleLoggingPrefix               = "logging.prefix"
	RuleLoggingFormat               = "logging.format"
	RuleLoggingChinese              = "logging.chinese"
	RuleLoggingSensitive            = "logging.sensitive"
	RuleLoggingZapLoggerParam       = "logging.zap_logger_param"
	RuleLoggingZapLoggerField       = "logging.zap_logger_field"
	RuleTestingInternalFile         = "testing.internal_file"
	RuleTestingRootFile             = "testing.root_file"
	RuleTestingLocation             = "testing.location"
	RuleTestingTestify              = "testing.testify"
	RuleTestingGoMock               = "testing.gomock"
	RuleTestingSleep                = "testing.sleep"
	RuleImportAliasUnderscore       = "style.import_alias_underscore"
)
