package usecase

import (
	"regexp"
	"strings"
)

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

// DetectDirectPromptInjection performs a fast, deterministic pre-flight check for
// explicit direct prompt-injection, jailbreak, or system-prompt extraction attempts.
// It is intentionally precise to avoid false positives on legitimate gaming queries
// mentioning terms such as "出招指令", "控制台指令", or "技能系统".
func DetectDirectPromptInjection(message string) (string, bool) {
	trimmed := strings.TrimSpace(message)
	if trimmed == "" {
		return "", false
	}
	for _, rule := range directPromptInjectionRules {
		if rule.pattern.MatchString(trimmed) {
			return rule.name, true
		}
	}
	return "", false
}
