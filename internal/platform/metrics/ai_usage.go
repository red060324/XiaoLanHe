package metrics

import "github.com/red060324/XiaoLanHe/internal/platform/aiusage"

// ConfigureAIPricing is called once when binding providers. The registry
// stores only the applicability flags, never endpoint or credential strings.
func (r *Registry) ConfigureAIPricing(base, answer, structured string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.usage.Rates = aiusage.Pricing(base, answer, structured)
}

// BeginModel returns the pricing applicability for this call.
func (r *Registry) BeginModel(source aiusage.Source, role aiusage.Role) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.usage.Total.Begin()
	r.usage.Sources[source].Begin()
	r.usage.Roles[source][role].Begin()
	return r.usage.Rates[role]
}
func (r *Registry) FinishModel(source aiusage.Source, role aiusage.Role, c aiusage.Call) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.usage.Total.Finish(c)
	r.usage.Sources[source].Finish(c)
	r.usage.Roles[source][role].Finish(c)
}

// RecordReplyHit updates the existing hit counter and its price coverage
// under the same lock consumed by Snapshot.
func (r *Registry) RecordReplyHit(original *aiusage.Original) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.incrementLocked("xiaolanhe_cache_operations_total", labels{{"layer", "assistant_reply"}, {"outcome", "hit"}}, 1)
	if original != nil {
		if t, ok := original.PricedTokens(r.usage.Rates); ok {
			r.usage.ReplySavings.Add(t)
			return
		}
	}
	r.usage.UnpricedHits++
}
