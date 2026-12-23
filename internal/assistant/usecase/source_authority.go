package usecase

import (
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/red060324/XiaoLanHe/internal/assistant/entity"
)

const (
	AuthorityTierOfficial  = 1
	AuthorityTierWikiMedia = 2
	AuthorityTierCommunity = 3
	AuthorityTierGeneral   = 4
	AuthorityTierLowSEO    = 5
)

var (
	officialDomains = []string{
		"ea.com",
		"respawn.com",
		"store.steampowered.com",
		"steamcommunity.com",
		"steampowered.com",
		"playstation.com",
		"nintendo.com",
		"nintendo.co.jp",
		"xbox.com",
		"epicgames.com",
		"blizzard.com",
		"blizzard.cn",
		"battle.net",
		"riotgames.com",
		"leagueoflegends.com",
		"playvalorant.com",
		"mihoyo.com",
		"hoyoverse.com",
		"heishenhua.com",
		"fromsoftware.jp",
		"capcom.com",
		"ubisoft.com",
		"square-enix.com",
		"bandainamcoent.com",
		"bandainamcoent.eu",
		"rockstargames.com",
		"cdprojektred.com",
		"valvesoftware.com",
		"minecraft.net",
		"activision.com",
		"callofduty.com",
		"bungie.net",
		"sega.com",
		"konami.com",
		"nexon.com",
		"wegame.com.cn",
		"games.qq.com",
		"monsterhunter.com",
		"eldenring.jp",
	}

	wikiAndMediaDomains = []string{
		"wiki.gg",
		"fandom.com",
		"wikipedia.org",
		"liquipedia.net",
		"metabot.gg",
		"ign.com",
		"ign.com.cn",
		"gamersky.com",
		"gcores.com",
		"vgtime.com",
		"3dmgame.com",
		"ali213.net",
		"eurogamer.net",
		"pcgamer.com",
		"gamespot.com",
		"polygon.com",
		"kotaku.com",
		"famitsu.com",
		"4gamer.net",
		"redbull.com",
		"fextralife.com",
		"maxroll.gg",
		"icy-veins.com",
		"wowhead.com",
		"game8.co",
		"game8.jp",
		"gamewith.jp",
		"pcgamingwiki.com",
		"howlongtobeat.com",
		"opencritic.com",
		"metacritic.com",
		"steamdb.info",
		"protondb.com",
		"prydwen.gg",
		"biligame.com",
		"huijiwiki.com",
		"moegirl.org.cn",
	}

	communityDomains = []string{
		"zhihu.com",
		"bilibili.com",
		"reddit.com",
		"nga.cn",
		"ngabbs.com",
		"xiaoheihe.cn",
		"taptap.cn",
		"taptap.io",
		"tieba.baidu.com",
		"indienova.com",
		"yystv.cn",
	}

	lowQualitySEODomains = []string{
		"noping.com",
		"kuku.baidu.com",
		"baijiahao.baidu.com",
		"exitlag.com",
		"gearupbooster.com",
		"lagofast.com",
		"360doc.com",
		"csdn.net",
		"jb51.net",
		"sohu.com",
		"sina.com.cn",
	}

	unfetchableShieldDomains = []string{
		"steamdb.info",
	}
)

// isUnfetchableShieldHost reports domains known to block all non-human fetchers
// (both naive HTTP and Tavily Extract) with anti-bot shells while offering
// little long-form guide prose beyond their search snippet.
func isUnfetchableShieldHost(rawURL string) bool {
	host := extractNormalizedHost(rawURL)
	if host == "" {
		return false
	}
	return matchesAnyDomain(host, unfetchableShieldDomains)
}

// SourceAuthority evaluates a web URL's domain authority tier (1=highest, 5=lowest)
// and normalized authority score in (0, 1].
func SourceAuthority(rawURL string) (tier int, score float64, domain string) {
	domain = extractNormalizedHost(rawURL)
	if domain == "" {
		return AuthorityTierGeneral, 0.45, ""
	}
	if matchesAnyDomain(domain, officialDomains) {
		return AuthorityTierOfficial, 1.00, domain
	}
	if matchesAnyDomain(domain, wikiAndMediaDomains) {
		return AuthorityTierWikiMedia, 0.85, domain
	}
	if matchesAnyDomain(domain, communityDomains) {
		return AuthorityTierCommunity, 0.65, domain
	}
	if matchesAnyDomain(domain, lowQualitySEODomains) {
		return AuthorityTierLowSEO, 0.20, domain
	}
	return AuthorityTierGeneral, 0.45, domain
}

// RankAndCapWebEvidence preserves all non-web evidence in order, reranks web
// evidence by domain authority (Official > Wiki/Media > Community > General > SEO),
// enforces per-domain diversity, drops low-quality SEO snippets when higher-tier
// sources are available, and caps total web items.
func RankAndCapWebEvidence(evidence []entity.Evidence, maxWebItems, maxPerDomain int) []entity.Evidence {
	return RankAndCapWebEvidenceWithFreshness(evidence, maxWebItems, maxPerDomain, false, time.Time{})
}

// RankAndCapWebEvidenceWithFreshness behaves identically to RankAndCapWebEvidence
// when preferRecent is false. When preferRecent is true, it blends authoritative
// PublishedAt freshness and preferred-locale weighting into composite rankScore
// sorting and filters out >365-day stale web pages whenever at least two fresh
// preferred-locale non-SEO sources are available.
func RankAndCapWebEvidenceWithFreshness(evidence []entity.Evidence, maxWebItems, maxPerDomain int, preferRecent bool, now time.Time) []entity.Evidence {
	if len(evidence) == 0 {
		return evidence
	}
	if maxWebItems <= 0 {
		maxWebItems = 6
	}
	if maxPerDomain <= 0 {
		maxPerDomain = 2
	}
	if preferRecent && now.IsZero() {
		now = time.Now().UTC()
	}

	nonWeb := make([]entity.Evidence, 0, len(evidence))
	type scoredWeb struct {
		ev                 entity.Evidence
		tier               int
		authority          float64
		rankScore          float64
		hasDate            bool
		ageDays            float64
		nonPreferredLocale bool
		domain             string
		contentRunes       int
		origIdx            int
	}
	webItems := make([]scoredWeb, 0, len(evidence))
	highTierCount := 0
	freshPreferredNonSEOCount := 0

	for i, ev := range evidence {
		if ev.Source != "web" {
			nonWeb = append(nonWeb, ev)
			continue
		}
		tier, authScore, domain := SourceAuthority(ev.URL)
		if tier <= AuthorityTierGeneral {
			highTierCount++
		}
		ev.Score = clampUnitScore(blendAuthorityScore(ev.Score, authScore))
		item := scoredWeb{
			ev:           ev,
			tier:         tier,
			authority:    authScore,
			rankScore:    ev.Score,
			domain:       domain,
			contentRunes: utf8.RuneCountInString(strings.TrimSpace(ev.Content)),
			origIdx:      i,
		}
		if preferRecent {
			item.nonPreferredLocale = isNonPreferredLocaleURL(ev.URL)
			ageDays, ok := parsePublishedAt(ev.PublishedAt, now)
			item.hasDate = ok
			item.ageDays = ageDays
			recencyAdj := recencyScoreAdjustment(ageDays, ok)
			localePenalty := 0.0
			if item.nonPreferredLocale {
				localePenalty = 0.35
			}
			item.rankScore = ev.Score + recencyAdj - localePenalty
			if tier <= AuthorityTierGeneral && !item.nonPreferredLocale && ok && ageDays >= -2 && ageDays <= 180 {
				freshPreferredNonSEOCount++
			}
		}
		webItems = append(webItems, item)
	}

	if len(webItems) == 0 {
		return evidence
	}

	sort.SliceStable(webItems, func(i, j int) bool {
		if preferRecent {
			if webItems[i].rankScore != webItems[j].rankScore {
				return webItems[i].rankScore > webItems[j].rankScore
			}
		}
		if webItems[i].tier != webItems[j].tier {
			return webItems[i].tier < webItems[j].tier
		}
		if webItems[i].ev.Score != webItems[j].ev.Score {
			return webItems[i].ev.Score > webItems[j].ev.Score
		}
		if webItems[i].contentRunes != webItems[j].contentRunes {
			return webItems[i].contentRunes > webItems[j].contentRunes
		}
		return webItems[i].origIdx < webItems[j].origIdx
	})

	domainCounts := make(map[string]int, len(webItems))
	selectedWeb := make([]entity.Evidence, 0, min(len(webItems), maxWebItems))
	for _, item := range webItems {
		if len(selectedWeb) >= maxWebItems {
			break
		}
		// Drop low-quality SEO / booster redirect farms whenever at least 2 better sources exist.
		if item.tier >= AuthorityTierLowSEO && highTierCount >= 2 {
			continue
		}
		// Under recency-sensitive queries, drop explicitly >365-day stale articles once >=2 fresh preferred-locale non-SEO sources exist.
		if preferRecent && freshPreferredNonSEOCount >= 2 && item.hasDate && item.ageDays > 365 {
			continue
		}
		domKey := item.domain
		if domKey == "" {
			domKey = item.ev.URL
		}
		if domainCounts[domKey] >= maxPerDomain {
			continue
		}
		domainCounts[domKey]++
		selectedWeb = append(selectedWeb, item.ev)
	}

	out := make([]entity.Evidence, 0, len(nonWeb)+len(selectedWeb))
	out = append(out, nonWeb...)
	out = append(out, selectedWeb...)
	return out
}

func clampUnitScore(score float64) float64 {
	if score < 0 {
		return 0
	}
	if score > 1 {
		return 1
	}
	return score
}

var publishedAtLayouts = []string{
	time.RFC3339Nano,
	time.RFC3339,
	"2006-01-02 15:04:05",
	"2006-01-02",
	time.RFC1123Z,
	time.RFC1123,
	"Mon, 02 Jan 2006 15:04:05 GMT",
}

func parsePublishedAt(raw string, now time.Time) (float64, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return 0, false
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}
	for _, layout := range publishedAtLayouts {
		if ts, err := time.Parse(layout, trimmed); err == nil {
			ageDays := now.UTC().Sub(ts.UTC()).Hours() / 24.0
			if ageDays < -7 {
				// Treat bogus far-future timestamps as unparseable/neutral.
				return 0, false
			}
			return ageDays, true
		}
	}
	return 0, false
}

func recencyScoreAdjustment(ageDays float64, hasDate bool) float64 {
	if !hasDate {
		return 0.0
	}
	switch {
	case ageDays >= -2 && ageDays <= 90:
		return 0.35
	case ageDays > 90 && ageDays <= 180:
		return 0.15
	case ageDays < -2:
		return 0.0
	case ageDays <= 365:
		return -0.20
	default:
		return -0.55
	}
}

var nonPreferredLocaleCodes = map[string]bool{
	"pl": true,
	"de": true,
	"fr": true,
	"es": true,
	"pt": true,
	"it": true,
	"ru": true,
	"ko": true,
	"tr": true,
	"nl": true,
	"sv": true,
	"ja": true,
}

// isNonPreferredLocaleURL returns true only when the URL's first path segment
// explicitly denotes a non-Chinese, non-English locale (e.g. /pl/, /de-de/, /pt_br/).
// Paths like /play/, /platform/, /en-us/, /zh-cn/, and /games/pl/ return false.
func isNonPreferredLocaleURL(rawURL string) bool {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return false
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	cleanPath := strings.Trim(parsed.Path, "/")
	if cleanPath == "" {
		return false
	}
	firstSeg := cleanPath
	if idx := strings.IndexByte(cleanPath, '/'); idx >= 0 {
		firstSeg = cleanPath[:idx]
	}
	norm := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(firstSeg)), "_", "-")
	if nonPreferredLocaleCodes[norm] {
		return true
	}
	parts := strings.Split(norm, "-")
	if len(parts) == 2 && nonPreferredLocaleCodes[parts[0]] && isASCIIAlphaToken(parts[1], 2, 4) {
		return true
	}
	return false
}

func isASCIIAlphaToken(s string, minLen, maxLen int) bool {
	if len(s) < minLen || len(s) > maxLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < 'a' || s[i] > 'z' {
			return false
		}
	}
	return true
}

func blendAuthorityScore(baseScore, authScore float64) float64 {
	if baseScore <= 0 {
		return authScore
	}
	return 0.7*authScore + 0.3*baseScore
}

func extractNormalizedHost(rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return ""
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return ""
	}
	host := strings.ToLower(strings.TrimSpace(parsed.Hostname()))
	host = strings.TrimPrefix(host, "www.")
	return host
}

func matchesAnyDomain(host string, domains []string) bool {
	for _, d := range domains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}
