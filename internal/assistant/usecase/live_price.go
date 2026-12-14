package usecase

import "context"

type RegionalPriceRow struct {
	RegionCode      string `json:"regionCode"`
	RegionName      string `json:"regionName"`
	Currency        string `json:"currency"`
	InitialMinor    int64  `json:"initialMinor"`
	FinalMinor      int64  `json:"finalMinor"`
	DiscountPercent int    `json:"discountPercent"`
	InitialDisplay  string `json:"initialDisplay"`
	FinalDisplay    string `json:"finalDisplay"`
	IsFree          bool   `json:"isFree"`
}

type LiveGamePriceQuote struct {
	Platform  string             `json:"platform"`
	AppID     int64              `json:"appId"`
	Title     string             `json:"title"`
	StoreURL  string             `json:"storeUrl"`
	IsFree    bool               `json:"isFree"`
	Regions   []RegionalPriceRow `json:"regions"`
	Formatted string             `json:"formatted"`
}

// LivePriceSearcher looks up real-time multi-region game prices from external
// storefronts (e.g. Steam Storefront API backed by Redis read-through cache).
type LivePriceSearcher interface {
	LookupMultiRegion(ctx context.Context, gameQuery string, messageHint string) (quote LiveGamePriceQuote, found bool, err error)
}
