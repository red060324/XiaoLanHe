package usecase

import (
	"net/url"
	"sort"
	"strings"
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
)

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
	if len(evidence) == 0 {
		return evidence
	}
	if maxWebItems <= 0 {
		maxWebItems = 6
	}
	if maxPerDomain <= 0 {
		maxPerDomain = 2
	}

	nonWeb := make([]entity.Evidence, 0, len(evidence))
	type scoredWeb struct {
		ev           entity.Evidence
		tier         int
		authority    float64
		domain       string
		contentRunes int
		origIdx      int
	}
	webItems := make([]scoredWeb, 0, len(evidence))
	highTierCount := 0

	for i, ev := range evidence {
		if ev.Source != "web" {
			nonWeb = append(nonWeb, ev)
			continue
		}
		tier, authScore, domain := SourceAuthority(ev.URL)
		if tier <= AuthorityTierGeneral {
			highTierCount++
		}
		ev.Score = blendAuthorityScore(ev.Score, authScore)
		webItems = append(webItems, scoredWeb{
			ev:           ev,
			tier:         tier,
			authority:    authScore,
			domain:       domain,
			contentRunes: utf8.RuneCountInString(strings.TrimSpace(ev.Content)),
			origIdx:      i,
		})
	}

	if len(webItems) == 0 {
		return evidence
	}

	sort.SliceStable(webItems, func(i, j int) bool {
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
