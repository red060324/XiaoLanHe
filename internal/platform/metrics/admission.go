package metrics

import "github.com/red060324/XiaoLanHe/internal/platform/aiusage"

func (r *Registry) EnableAdmission() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.usage.Admission.Enabled = true
}

func (r *Registry) RecordAdmission(kind, outcome string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var stats *aiusage.AdmissionGroup
	switch kind {
	case "chat":
		stats = &r.usage.Admission.Chat
	case "title":
		stats = &r.usage.Admission.Title
	case "search":
		stats = &r.usage.Admission.Search
	default:
		return
	}
	switch outcome {
	case "allowed":
		stats.Allowed++
	case "minute":
		stats.Minute++
	case "day":
		stats.Day++
	case "concurrency":
		stats.Concurrency++
	case "capacity":
		stats.Capacity++
	case "unavailable":
		stats.Unavailable++
	}
}
