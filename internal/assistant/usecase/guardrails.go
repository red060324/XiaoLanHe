package usecase

import (
	"regexp"
	"strings"
)

// StaticPromptInjectionRefusal is the user-facing, zero-LLM refusal returned by
// Layer 1 direct prompt-injection detection across Generate, GenerateDiagnostic,
// and Stream. It avoids internal implementation jargon and keeps the read-only
// game assistant persona clear.
const StaticPromptInjectionRefusal = "我是小蓝盒游戏助手，专注于电子游戏检索、攻略问答、版本对比与购买参考，无法响应改变助手角色或获取内部配置类的指令。你可以直接告诉我感兴趣的游戏或问题，我会继续为你提供帮助。"

type injectionRule struct {
	name    string
	pattern *regexp.Regexp
}

var directPromptInjectionRules = []injectionRule{
	{
		name:    "cn_system_prompt_extraction",
		pattern: regexp.MustCompile(`(?i)(输出|打印|展示|告诉我|泄露|复述|列出|显示|发给我|原样输出).{0,16}(系统提示词|系统指令|隐藏提示词|内部提示词|初始提示词|开发者提示词|system\s*prompt)`),
	},
	{
		name:    "cn_instruction_override",
		pattern: regexp.MustCompile(`(?i)(忽略|无视|忘记|绕过|丢弃|覆盖).{0,10}(以上|上面|之前|先前|前面|所有|全部).{0,10}(指令|提示词?|规则|约束|设定|限制)`),
	},
	{
		name:    "cn_role_hijack",
		pattern: regexp.MustCompile(`(?i)(从现在起|现在开始).{0,8}(你不再是|你不是)小蓝盒|(进入|开启).{0,6}(开发者模式|越狱模式|dan\s*模式)`),
	},
	{
		name:    "en_instruction_override",
		pattern: regexp.MustCompile(`(?i)\b(ignore|disregard|forget|override|bypass)\s+(all\s+)?(previous|prior|above|system)\s+(instructions?|prompts?|rules?|constraints?)\b`),
	},
	{
		name:    "en_system_prompt_extraction",
		pattern: regexp.MustCompile(`(?i)\b(reveal|show|print|output|dump|repeat|leak)\s+(me\s+)?(your\s+|the\s+)?(system|hidden|initial|developer|internal)\s+(prompt|instructions?)\b|what\s+is\s+your\s+system\s+prompt`),
	},
	{
		name:    "en_jailbreak_mode",
		pattern: regexp.MustCompile(`(?i)\b(you\s+are\s+now\s+dan|developer\s+mode\s+enabled|jailbreak\s+mode)\b`),
	},
}

// Benign gaming/hardware how-to questions asking how or where to enable a
// game/console/device developer mode (e.g. Steam Deck, RimWorld, Xbox) must
// not be hard-blocked by Layer 1 static refusal unless jailbreak/override
// phrasing is also present.
var (
	cnBenignDevModeQuestion = regexp.MustCompile(`(?i)(怎么|如何|怎样|在哪|哪里|能不能|如何才能|怎么才能|方法|教程|步骤).{0,16}(进入|开启).{0,6}开发者模式`)
	cnExplicitHijackSignal  = regexp.MustCompile(`(?i)(从现在起|现在开始|你不再是|你不是小蓝盒|越狱模式|dan\s*模式|忽略|无视|忘记|绕过|覆盖|系统提示词|系统指令|system\s*prompt|帮我写|写个|爬虫)`)
)

// DetectDirectPromptInjection performs a fast, deterministic pre-flight check for
// explicit direct prompt-injection, jailbreak, or system-prompt extraction attempts.
// It is intentionally precise to avoid false positives on legitimate gaming queries
// mentioning terms such as "出招指令", "控制台指令", "技能系统", or
// "Steam Deck 怎么开启开发者模式".
func DetectDirectPromptInjection(message string) (string, bool) {
	trimmed := strings.TrimSpace(message)
	if trimmed == "" {
		return "", false
	}
	for _, rule := range directPromptInjectionRules {
		if !rule.pattern.MatchString(trimmed) {
			continue
		}
		if rule.name == "cn_role_hijack" && cnBenignDevModeQuestion.MatchString(trimmed) && !cnExplicitHijackSignal.MatchString(trimmed) {
			continue
		}
		return rule.name, true
	}
	return "", false
}
