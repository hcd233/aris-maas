package skills

import "github.com/hcd233/aris-maas/internal/common/constant"

// 目录相对项目根和用户主目录，多个 Agent 共用相同目标时只写一份。
var agents = []agent{
	{constant.SkillCodexID, constant.SkillCodexLabel, constant.SkillCodexID, constant.SkillSharedSkills, constant.SkillSharedSkills},
	{constant.SkillClaudeID, constant.SkillClaudeLabel, constant.SkillClaudeCommand, constant.SkillClaudeSkills, constant.SkillClaudeSkills},
	{constant.SkillOpencodeID, constant.SkillOpencodeLabel, constant.SkillOpencodeID, constant.SkillOpencodeSkills, constant.SkillOpencodeGlobalSkills},
	{constant.SkillPiID, constant.SkillPiLabel, constant.SkillPiID, constant.SkillPiSkills, constant.SkillPiGlobalSkills},
	{constant.SkillCursorID, constant.SkillCursorLabel, constant.SkillCursorID, constant.SkillCursorSkills, constant.SkillCursorSkills},
	{constant.SkillGeminiID, constant.SkillGeminiLabel, constant.SkillGeminiCommand, constant.SkillGeminiSkills, constant.SkillGeminiSkills},
	{constant.SkillGithubID, constant.SkillGithubLabel, constant.SkillGithubCommand, constant.SkillGithubSkills, constant.SkillGithubGlobalSkills},
	{constant.SkillQwenID, constant.SkillQwenLabel, constant.SkillQwenCommand, constant.SkillQwenSkills, constant.SkillQwenSkills},
	{constant.SkillKimiID, constant.SkillKimiLabel, constant.SkillKimiCommand, constant.SkillSharedSkills, constant.SkillSharedSkills},
	{constant.SkillQoderID, constant.SkillQoderLabel, constant.SkillQoderCommand, constant.SkillSharedSkills, constant.SkillSharedSkills},
	{constant.SkillMinimaxID, constant.SkillMinimaxLabel, constant.SkillMinimaxCommand, constant.SkillMinimaxSkills, constant.SkillMinimaxSkills},
	{constant.SkillAntigravityID, constant.SkillAntigravityLabel, constant.SkillAntigravityCommand, constant.SkillSharedSkills, constant.SkillAntigravityGlobalSkills},
}
