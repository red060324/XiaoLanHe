package usecase

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/red060324/XiaoLanHe/internal/adminops/entity"
)

const (
	DefaultCacheTTL     = 30 * time.Second
	DefaultQueryTimeout = 3 * time.Second
	BeijingTimezoneName = "Asia/Shanghai"
)

var BeijingLocation = time.FixedZone(BeijingTimezoneName, 8*3600)

type RawDayCounts struct {
	Date              string
	NewUsers          int64
	PostsCreated      int64
	UniquePostAuthors int64
	CommentsCreated   int64
	TotalAnswers      int64
	TrackedAnswers    int64
	DegradedAnswers   int64
}

type RawOverview struct {
	WindowUniquePostAuthors int64
	PublishedPosts          int64
	PublishedComments       int64
	Days                    []RawDayCounts
}

type OverviewStore interface {
	QueryOverview(ctx context.Context, startUTC, endUTC time.Time) (RawOverview, error)
}

type cacheEntry struct {
	beijingDate string
	expiresAt   time.Time
	overview    entity.Overview
}

type inflightKey struct {
	window      entity.Window
	beijingDate string
}

type inflightCall struct {
	done     chan struct{}
	overview entity.Overview
	err      error
}

type Service struct {
	store        OverviewStore
	now          func() time.Time
	cacheTTL     time.Duration
	queryTimeout time.Duration

	mu       sync.Mutex
	cache    map[entity.Window]cacheEntry
	inflight map[inflightKey]*inflightCall
}

func NewService(store OverviewStore) *Service {
	return &Service{
		store:        store,
		now:          time.Now,
		cacheTTL:     DefaultCacheTTL,
		queryTimeout: DefaultQueryTimeout,
		cache:        make(map[entity.Window]cacheEntry, 3),
		inflight:     make(map[inflightKey]*inflightCall, 3),
	}
}

func (s *Service) WithClock(now func() time.Time) *Service {
	if now != nil {
		s.now = now
	}
	return s
}

func (s *Service) WithCacheTTL(ttl time.Duration) *Service {
	if ttl >= 0 {
		s.cacheTTL = ttl
	}
	return s
}

func (s *Service) WithQueryTimeout(timeout time.Duration) *Service {
	if timeout > 0 {
		s.queryTimeout = timeout
	}
	return s
}

func (s *Service) GetOverview(ctx context.Context, window entity.Window) (entity.Overview, bool, error) {
	daysCount := window.Days()
	if daysCount <= 0 {
		return entity.Overview{}, false, entity.ErrInvalidWindow
	}
	if s.store == nil {
		return entity.Overview{}, false, errors.New("adminops store is not configured")
	}
	if err := ctx.Err(); err != nil {
		return entity.Overview{}, false, err
	}

	nowTime := s.now()
	nowBJT := nowTime.In(BeijingLocation)
	beijingDate := nowBJT.Format("2006-01-02")
	todayStartBJT := time.Date(nowBJT.Year(), nowBJT.Month(), nowBJT.Day(), 0, 0, 0, 0, BeijingLocation)
	startBJT := todayStartBJT.AddDate(0, 0, -(daysCount - 1))
	endBJT := todayStartBJT.AddDate(0, 0, 1)

	key := inflightKey{window: window, beijingDate: beijingDate}

	s.mu.Lock()
	if s.cacheTTL > 0 {
		if entry, ok := s.cache[window]; ok && entry.beijingDate == beijingDate && nowTime.Before(entry.expiresAt) {
			overview := entry.overview.Clone()
			s.mu.Unlock()
			return overview, true, nil
		}
	}
	call, inProgress := s.inflight[key]
	if !inProgress {
		call = &inflightCall{done: make(chan struct{})}
		s.inflight[key] = call
		go s.runQuery(ctx, window, beijingDate, startBJT, endBJT, daysCount, key, call)
	}
	s.mu.Unlock()

	select {
	case <-call.done:
		if call.err != nil {
			return entity.Overview{}, false, call.err
		}
		return call.overview.Clone(), false, nil
	case <-ctx.Done():
		return entity.Overview{}, false, ctx.Err()
	}
}

func (s *Service) runQuery(
	callerCtx context.Context,
	window entity.Window,
	beijingDate string,
	startBJT time.Time,
	endBJT time.Time,
	daysCount int,
	key inflightKey,
	call *inflightCall,
) {
	queryCtx, cancel := context.WithTimeout(context.WithoutCancel(callerCtx), s.queryTimeout)
	defer cancel()

	raw, err := s.store.QueryOverview(queryCtx, startBJT.UTC(), endBJT.UTC())
	if err == nil {
		generatedAt := s.now().In(BeijingLocation)
		call.overview = assembleOverview(window, startBJT, daysCount, generatedAt, raw)
	} else {
		call.err = err
	}

	s.mu.Lock()
	if err == nil && s.cacheTTL > 0 {
		s.cache[window] = cacheEntry{
			beijingDate: beijingDate,
			expiresAt:   s.now().Add(s.cacheTTL),
			overview:    call.overview.Clone(),
		}
	}
	if current, ok := s.inflight[key]; ok && current == call {
		delete(s.inflight, key)
	}
	close(call.done)
	s.mu.Unlock()
}

func (s *Service) cacheSize() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.cache)
}

func assembleOverview(
	window entity.Window,
	startBJT time.Time,
	daysCount int,
	generatedAt time.Time,
	raw RawOverview,
) entity.Overview {
	byDate := make(map[string]RawDayCounts, len(raw.Days))
	for _, d := range raw.Days {
		byDate[d.Date] = d
	}

	days := make([]entity.DailyPoint, daysCount)
	var totalUsers, totalPosts, totalComments int64
	var totalAnswers, trackedAnswers, degradedAnswers int64

	for i := 0; i < daysCount; i++ {
		dateStr := startBJT.AddDate(0, 0, i).Format("2006-01-02")
		c := byDate[dateStr]
		totalUsers += c.NewUsers
		totalPosts += c.PostsCreated
		totalComments += c.CommentsCreated
		totalAnswers += c.TotalAnswers
		trackedAnswers += c.TrackedAnswers
		degradedAnswers += c.DegradedAnswers

		days[i] = entity.DailyPoint{
			Date:              dateStr,
			NewUsers:          c.NewUsers,
			PostsCreated:      c.PostsCreated,
			UniquePostAuthors: c.UniquePostAuthors,
			CommentsCreated:   c.CommentsCreated,
			Assistant:         entity.BuildAssistantStats(c.TotalAnswers, c.TrackedAnswers, c.DegradedAnswers),
		}
	}

	return entity.Overview{
		Window:      window,
		Timezone:    BeijingTimezoneName,
		RangeStart:  days[0].Date,
		RangeEnd:    days[len(days)-1].Date,
		GeneratedAt: generatedAt,
		Summary: entity.Summary{
			NewUsers:          totalUsers,
			PostsCreated:      totalPosts,
			UniquePostAuthors: raw.WindowUniquePostAuthors,
			CommentsCreated:   totalComments,
			Assistant:         entity.BuildAssistantStats(totalAnswers, trackedAnswers, degradedAnswers),
		},
		Stock: entity.CommunityStock{
			PublishedPosts:    raw.PublishedPosts,
			PublishedComments: raw.PublishedComments,
		},
		Days: days,
	}
}
