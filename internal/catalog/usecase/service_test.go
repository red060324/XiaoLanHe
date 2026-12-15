package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/red060324/XiaoLanHe/internal/catalog/entity"
	"github.com/red060324/XiaoLanHe/internal/platform/auth"
)

func TestServiceList(t *testing.T) {
	store := &catalogStore{items: []entity.Game{{ID: 3}, {ID: 2}, {ID: 1}}}
	result, err := NewService(store).List(context.Background(), ListInput{Query: " game ", Limit: 2, Region: "cn", Currency: "cny", ViewerID: 9})
	if err != nil || len(result.Items) != 2 || result.NextCursor == "" {
		t.Fatalf("result=%#v err=%v", result, err)
	}
	if store.filter.Query != "game" || store.filter.Limit != 3 || store.filter.Pricing != (Pricing{Region: "CN", Currency: "CNY"}) || store.filter.ViewerID != 9 {
		t.Fatalf("filter = %#v", store.filter)
	}
	store.items = nil
	if _, err := NewService(store).List(context.Background(), ListInput{Cursor: "bad***"}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("cursor err = %v", err)
	}
	if _, err := NewService(store).List(context.Background(), ListInput{Limit: 51}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("limit err = %v", err)
	}
}

func TestServiceGet(t *testing.T) {
	store := &catalogStore{game: entity.Game{ID: 4, Slug: "example-game"}}
	game, err := NewService(store).Get(context.Background(), " Example-Game ", "", "", 8)
	if err != nil || game.ID != 4 || store.slug != "example-game" || store.pricing != (Pricing{Region: "GLOBAL", Currency: "USD"}) || store.viewerID != 8 {
		t.Fatalf("game=%#v slug=%q pricing=%#v viewer=%d err=%v", game, store.slug, store.pricing, store.viewerID, err)
	}
	if _, err := NewService(store).Get(context.Background(), "?", "", "", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

func TestServiceGameExists(t *testing.T) {
	dependencyErr := errors.New("catalog unavailable")
	store := &catalogStore{exists: true, existsErr: dependencyErr}
	service := NewService(store)
	if exists, err := service.GameExists(context.Background(), 0); err != nil || exists || store.existsCalls != 0 {
		t.Fatalf("exists=%v calls=%d err=%v", exists, store.existsCalls, err)
	}
	if exists, err := service.GameExists(context.Background(), 9); !errors.Is(err, dependencyErr) || !exists || store.existsCalls != 1 || store.existsID != 9 {
		t.Fatalf("exists=%v id=%d calls=%d err=%v", exists, store.existsID, store.existsCalls, err)
	}
}

func TestServiceOwnsEdition(t *testing.T) {
	t.Run("rejects invalid IDs without querying the store", func(t *testing.T) {
		store := &catalogStore{ownsEdition: true}
		service := NewService(store)

		for _, ids := range []struct {
			userID, editionID int64
		}{
			{userID: 0, editionID: 12},
			{userID: 7, editionID: 0},
			{userID: -1, editionID: 12},
			{userID: 7, editionID: -1},
		} {
			owned, err := service.OwnsEdition(context.Background(), ids.userID, ids.editionID)
			if err != nil || owned {
				t.Fatalf("OwnsEdition(%d, %d) = (%v, %v), want (false, nil)", ids.userID, ids.editionID, owned, err)
			}
		}
		if store.ownsEditionCalls != 0 {
			t.Fatalf("store calls = %d, want 0", store.ownsEditionCalls)
		}
	})

	t.Run("returns true from the store", func(t *testing.T) {
		store := &catalogStore{ownsEdition: true}
		owned, err := NewService(store).OwnsEdition(context.Background(), 7, 12)
		if err != nil || !owned || store.ownsEditionCalls != 1 || store.ownsEditionUserID != 7 || store.ownsEditionID != 12 {
			t.Fatalf("owned=%v userID=%d editionID=%d calls=%d err=%v", owned, store.ownsEditionUserID, store.ownsEditionID, store.ownsEditionCalls, err)
		}
	})

	t.Run("returns false from the store", func(t *testing.T) {
		store := &catalogStore{}
		owned, err := NewService(store).OwnsEdition(context.Background(), 7, 12)
		if err != nil || owned || store.ownsEditionCalls != 1 {
			t.Fatalf("owned=%v calls=%d err=%v", owned, store.ownsEditionCalls, err)
		}
	})

	t.Run("propagates store errors", func(t *testing.T) {
		wantErr := errors.New("entitlement lookup failed")
		store := &catalogStore{ownsEditionErr: wantErr}
		owned, err := NewService(store).OwnsEdition(context.Background(), 7, 12)
		if !errors.Is(err, wantErr) || owned || store.ownsEditionCalls != 1 {
			t.Fatalf("owned=%v calls=%d err=%v", owned, store.ownsEditionCalls, err)
		}
	})
}

func TestServicePurchaseOffer(t *testing.T) {
	store := &catalogStore{offer: entity.PurchaseOffer{EditionID: 12, AmountMinor: 1999, Currency: "USD", Region: "GLOBAL"}}
	service := NewService(store)

	offer, err := service.PurchaseOffer(context.Background(), 12, " cn ", " usd ")
	if err != nil || offer.EditionID != 12 || store.pricing != (Pricing{Region: "CN", Currency: "USD"}) {
		t.Fatalf("offer=%+v pricing=%+v error=%v", offer, store.pricing, err)
	}
	if _, err := service.PurchaseOffer(context.Background(), 0, "", ""); !errors.Is(err, ErrNotFound) {
		t.Fatalf("invalid edition error=%v", err)
	}
	if _, err := service.PurchaseOffer(context.Background(), 12, "?", "USD"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid pricing error=%v", err)
	}
}

func TestServiceCreate(t *testing.T) {
	store := &catalogStore{game: entity.Game{ID: 5}}
	service := NewService(store)
	draft := entity.Draft{Slug: " Example-Game ", Name: " Example ", CoverURL: "https://example.invalid/cover.jpg", Editions: []entity.EditionDraft{{Code: " Standard ", Name: " Standard ", Prices: []entity.Price{{Region: "global", Currency: "usd", AmountMinor: 5999}}}}}
	if _, err := service.Create(context.Background(), auth.Principal{Role: auth.RoleUser}, draft); !errors.Is(err, ErrForbidden) || store.saved {
		t.Fatalf("user create err=%v saved=%v", err, store.saved)
	}
	game, err := service.Create(context.Background(), auth.Principal{Role: auth.RoleAdmin}, draft)
	if err != nil || game.ID != 5 || store.draft.Slug != "example-game" || store.draft.Editions[0].Code != "standard" || store.draft.Editions[0].Prices[0].Currency != "USD" {
		t.Fatalf("game=%#v draft=%#v err=%v", game, store.draft, err)
	}

	tooLong := draft
	tooLong.Developer = strings.Repeat("界", 161)
	if _, err := service.Create(context.Background(), auth.Principal{Role: auth.RoleAdmin}, tooLong); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("developer longer than database limit err=%v", err)
	}
}

func TestServiceUpdate(t *testing.T) {
	store := &catalogStore{game: entity.Game{ID: 5}}
	service := NewService(store)
	if _, err := service.Update(context.Background(), auth.Principal{Role: auth.RoleAdmin}, 0, entity.Draft{}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
}

type catalogStore struct {
	items             []entity.Game
	game              entity.Game
	filter            ListFilter
	slug              string
	pricing           Pricing
	viewerID, id      int64
	draft             entity.Draft
	saved             bool
	exists            bool
	existsErr         error
	existsCalls       int
	existsID          int64
	ownsEdition       bool
	ownsEditionErr    error
	ownsEditionCalls  int
	ownsEditionUserID int64
	ownsEditionID     int64
	offer             entity.PurchaseOffer
}

func (s *catalogStore) List(_ context.Context, filter ListFilter) ([]entity.Game, error) {
	s.filter = filter
	return s.items, nil
}
func (s *catalogStore) ListSearchMetadata(_ context.Context, _ int64, _ int) ([]entity.Game, error) {
	return s.items, nil
}
func (s *catalogStore) FindBySlug(_ context.Context, slug string, pricing Pricing, viewerID int64) (entity.Game, error) {
	s.slug, s.pricing, s.viewerID = slug, pricing, viewerID
	return s.game, nil
}
func (s *catalogStore) FindDetailedBySlugs(_ context.Context, _ []string, pricing Pricing, viewerID int64) ([]entity.Game, error) {
	s.pricing, s.viewerID = pricing, viewerID
	if s.game.Slug != "" {
		return []entity.Game{s.game}, nil
	}
	return s.items, nil
}
func (s *catalogStore) FindPurchaseOffer(_ context.Context, _ int64, pricing Pricing) (entity.PurchaseOffer, error) {
	s.pricing = pricing
	return s.offer, nil
}
func (s *catalogStore) Exists(_ context.Context, id int64) (bool, error) {
	s.existsCalls++
	s.existsID = id
	return s.exists, s.existsErr
}
func (s *catalogStore) OwnsEdition(_ context.Context, userID, editionID int64) (bool, error) {
	s.ownsEditionCalls++
	s.ownsEditionUserID = userID
	s.ownsEditionID = editionID
	return s.ownsEdition, s.ownsEditionErr
}
func (s *catalogStore) Save(_ context.Context, id int64, draft entity.Draft) (entity.Game, error) {
	s.id, s.draft, s.saved = id, draft, true
	return s.game, nil
}
