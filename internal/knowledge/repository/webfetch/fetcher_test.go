package webfetch

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	adapterwebfetch "github.com/red060324/XiaoLanHe/internal/adapter/webfetch"
	"github.com/red060324/XiaoLanHe/internal/knowledge/entity"
)

type stubResolver struct {
	ips []net.IP
}

func (r stubResolver) LookupIPAddr(_ context.Context, _ string) ([]net.IPAddr, error) {
	out := make([]net.IPAddr, 0, len(r.ips))
	for _, ip := range r.ips {
		out = append(out, net.IPAddr{IP: ip})
	}
	return out, nil
}

type stubFallbackFetcher struct {
	page  adapterwebfetch.PageContent
	err   error
	calls atomic.Int32
}

func (s *stubFallbackFetcher) Fetch(_ context.Context, _ string) (adapterwebfetch.PageContent, error) {
	s.calls.Add(1)
	return s.page, s.err
}

func TestFetcherSSRFBlocksPrivateLoopbackMetadataAndRedirect(t *testing.T) {
	var privateHits atomic.Int32
	privateSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		privateHits.Add(1)
		_, _ = w.Write([]byte("secret metadata"))
	}))
	defer privateSrv.Close()

	fb := &stubFallbackFetcher{}
	f := NewFetcher(fb)

	for _, blocked := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://127.0.0.1/admin",
		"http://localhost/secret",
		privateSrv.URL + "/internal",
		"ftp://example.com/file",
	} {
		if _, err := f.FetchDraft(context.Background(), blocked); !errors.Is(err, entity.ErrInvalidInput) {
			t.Fatalf("FetchDraft(%q) err=%v, want ErrInvalidInput", blocked, err)
		}
	}
	if privateHits.Load() != 0 || fb.calls.Load() != 0 {
		t.Fatalf("blocked URLs must make 0 outbound/fallback calls, got private=%d fb=%d", privateHits.Load(), fb.calls.Load())
	}

	// Redirect to private/metadata IP must be blocked by NewSafeHTTPClient CheckRedirect.
	redirectSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://169.254.169.254/latest/meta-data/", http.StatusFound)
	}))
	defer redirectSrv.Close()

	redirFetcher := &Fetcher{
		client:                adapterwebfetch.NewSafeHTTPClient(2*time.Second, stubResolver{ips: []net.IP{net.ParseIP("127.0.0.1")}}, true),
		resolver:              stubResolver{ips: []net.IP{net.ParseIP("127.0.0.1")}},
		allowLoopback:         true,
		timeout:               2 * time.Second,
		maxBodyBytes:          defaultMaxBodyBytes,
		maxContentRunes:       defaultMaxContentRunes,
		mediaWikiOverrideBase: redirectSrv.URL,
	}
	// Note: 169.254.169.254 is link-local (NOT loopback), so even with allowLoopback=true CheckRedirect blocks it!
	if _, err := redirFetcher.FetchDraft(context.Background(), "https://eldenring.wiki.gg/wiki/Malenia"); !errors.Is(err, entity.ErrInvalidInput) {
		t.Fatalf("redirect to metadata IP err=%v, want ErrInvalidInput", err)
	}
}

func TestFetcherMediaWikiCleanLimitsAndFallback(t *testing.T) {
	mwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		switch page {
		case "Oversize":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(strings.Repeat("a", 2048)))
		case "Slow":
			time.Sleep(250 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
		case "LongPage":
			longText := "<p>" + strings.Repeat("战斗机制详解", 60) + "</p>"
			_ = json.NewEncoder(w).Encode(map[string]any{
				"parse": map[string]any{
					"title":        "LongPage",
					"displaytitle": "Long Guide",
					"text":         map[string]string{"*": longText},
				},
			})
		default:
			htmlBody := `
				<table class="infobox"><tr><td>Noise Infobox</td></tr></table>
				<div class="navbox">Navigation Spam</div>
				<div class="toc">Table of Contents</div>
				<p>Malenia is a Shardbearer Demigod<sup>[1]</sup>.</p>
				<h2>Phase 1<span class="mw-editsection">[edit]</span></h2>
				<p>Uses Waterfowl Dance and lifesteal on hit.</p>
				<ul><li>Weak to Frostbite and Bleed</li></ul>
				<h2>References</h2>
				<div class="reflist">Citation 1</div>
			`
			_ = json.NewEncoder(w).Encode(map[string]any{
				"parse": map[string]any{
					"title":        "Malenia, Blade of Miquella",
					"displaytitle": "<i>Malenia, Blade of Miquella</i>",
					"text":         map[string]string{"*": htmlBody},
				},
			})
		}
	}))
	defer mwSrv.Close()

	fb := &stubFallbackFetcher{
		page: adapterwebfetch.PageContent{
			Title:    "Fallback Guide",
			Markdown: "Jump to navigation\n\nCore combat mechanics for Hades boons.",
			Provider: "naive",
		},
	}

	makeFetcher := func(timeout time.Duration, maxBody int64, maxRunes int) *Fetcher {
		res := stubResolver{ips: []net.IP{net.ParseIP("127.0.0.1")}}
		return &Fetcher{
			fallback:              fb,
			client:                adapterwebfetch.NewSafeHTTPClient(timeout, res, true),
			resolver:              res,
			allowLoopback:         true,
			timeout:               timeout,
			maxBodyBytes:          maxBody,
			maxContentRunes:       maxRunes,
			mediaWikiOverrideBase: mwSrv.URL,
		}
	}

	// 1. MediaWiki parse cleans infobox/navbox/toc/references/sup and suggests gameCode.
	f := makeFetcher(2*time.Second, defaultMaxBodyBytes, defaultMaxContentRunes)
	got, err := f.FetchDraft(context.Background(), "https://eldenring.wiki.gg/wiki/Malenia,_Blade_of_Miquella")
	if err != nil {
		t.Fatalf("FetchDraft MediaWiki err=%v", err)
	}
	if got.Extractor != "mediawiki_api" || got.SourceType != "wiki_guide" || got.SuggestedGameCode != "elden-ring" {
		t.Fatalf("unexpected metadata: %+v", got)
	}
	if got.Title != "Malenia, Blade of Miquella" {
		t.Fatalf("unexpected title: %q", got.Title)
	}
	for _, banned := range []string{"Noise Infobox", "Navigation Spam", "Table of Contents", "Citation 1", "[1]", "[edit]"} {
		if strings.Contains(got.ContentText, banned) {
			t.Fatalf("noise %q leaked into cleaned markdown: %q", banned, got.ContentText)
		}
	}
	if !strings.Contains(got.ContentText, "## Phase 1") || !strings.Contains(got.ContentText, "Waterfowl Dance") {
		t.Fatalf("missing cleaned gameplay content: %q", got.ContentText)
	}

	// 2. Oversize response (> maxBodyBytes) is rejected cleanly.
	smallBodyFetcher := makeFetcher(2*time.Second, 512, defaultMaxContentRunes)
	if _, err := smallBodyFetcher.FetchDraft(context.Background(), "https://eldenring.wiki.gg/wiki/Oversize"); !errors.Is(err, entity.ErrInvalidInput) {
		t.Fatalf("oversize err=%v, want ErrInvalidInput", err)
	}

	// 3. Timeout returns context.DeadlineExceeded.
	shortTimeoutFetcher := makeFetcher(80*time.Millisecond, defaultMaxBodyBytes, defaultMaxContentRunes)
	if _, err := shortTimeoutFetcher.FetchDraft(context.Background(), "https://eldenring.wiki.gg/wiki/Slow"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout err=%v, want DeadlineExceeded", err)
	}

	// 4. Truncation enforces maxContentRunes and sets Truncated=true.
	truncFetcher := makeFetcher(2*time.Second, defaultMaxBodyBytes, 120)
	truncPage, err := truncFetcher.FetchDraft(context.Background(), "https://eldenring.wiki.gg/wiki/LongPage")
	if err != nil || !truncPage.Truncated || utf8.RuneCountInString(truncPage.ContentText) > 120 {
		t.Fatalf("truncation failed: truncated=%v len=%d err=%v", truncPage.Truncated, utf8.RuneCountInString(truncPage.ContentText), err)
	}

	// 5. Non-MediaWiki public page falls back to ChainFetcher.
	fbPage, err := f.FetchDraft(context.Background(), "https://example.com/guides/hades")
	if err != nil || fbPage.Extractor != "naive" || fbPage.SourceType != "web_article" || strings.Contains(fbPage.ContentText, "Jump to navigation") {
		t.Fatalf("fallback failed: %+v err=%v", fbPage, err)
	}
}
