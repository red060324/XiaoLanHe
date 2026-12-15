package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type CatalogSeedPrice struct {
	RegionCode  string
	Currency    string
	AmountMinor int64
}

type CatalogSeedGame struct {
	Slug               string
	Name               string
	Summary            string
	Description        string
	Developer          string
	Publisher          string
	ReleaseDate        *time.Time
	CoverURL           string
	Platforms          []string
	Aliases            []string
	EditionCode        string
	EditionName        string
	EditionDescription string
	Prices             []CatalogSeedPrice
}

// UpsertCatalogGame idempotently creates or updates a game, its primary edition,
// and its active regional baseline prices inside one PostgreSQL transaction.
func (b *Bundle) UpsertCatalogGame(ctx context.Context, g CatalogSeedGame) (int64, error) {
	if b == nil || b.pool == nil {
		return 0, errors.New("storage pool unavailable")
	}
	slug := strings.ToLower(strings.TrimSpace(g.Slug))
	name := strings.TrimSpace(g.Name)
	if slug == "" || name == "" {
		return 0, errors.New("game slug and name are required")
	}
	platforms := g.Platforms
	if len(platforms) == 0 {
		platforms = []string{"pc"}
	}
	aliases := g.Aliases
	if aliases == nil {
		aliases = []string{}
	}
	platformsJSON, err := json.Marshal(platforms)
	if err != nil {
		return 0, fmt.Errorf("marshal platforms: %w", err)
	}
	aliasesJSON, err := json.Marshal(aliases)
	if err != nil {
		return 0, fmt.Errorf("marshal aliases: %w", err)
	}
	editionCode := strings.TrimSpace(g.EditionCode)
	if editionCode == "" {
		editionCode = "standard"
	}
	editionName := strings.TrimSpace(g.EditionName)
	if editionName == "" {
		editionName = "标准版"
	}

	tx, err := b.pool.Begin(ctx)
	if err != nil {
		return 0, fmt.Errorf("begin catalog upsert: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var gameID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO game(slug, name, summary, description, developer, publisher, release_date, cover_url, platforms, aliases, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9::jsonb, $10::jsonb, 'active')
		ON CONFLICT ((LOWER(slug))) DO UPDATE SET
			name = EXCLUDED.name,
			summary = EXCLUDED.summary,
			description = EXCLUDED.description,
			developer = EXCLUDED.developer,
			publisher = EXCLUDED.publisher,
			release_date = COALESCE(EXCLUDED.release_date, game.release_date),
			cover_url = CASE WHEN EXCLUDED.cover_url <> '' THEN EXCLUDED.cover_url ELSE game.cover_url END,
			platforms = EXCLUDED.platforms,
			aliases = EXCLUDED.aliases,
			status = 'active',
			updated_at = NOW()
		RETURNING id`,
		slug, name, g.Summary, g.Description, g.Developer, g.Publisher, g.ReleaseDate, g.CoverURL, string(platformsJSON), string(aliasesJSON),
	).Scan(&gameID); err != nil {
		return 0, fmt.Errorf("upsert game %s: %w", slug, err)
	}

	var editionID int64
	if err := tx.QueryRow(ctx, `
		INSERT INTO game_edition(game_id, code, name, description, status)
		VALUES ($1, $2, $3, $4, 'active')
		ON CONFLICT (game_id, code) DO UPDATE SET
			name = EXCLUDED.name,
			description = EXCLUDED.description,
			status = 'active',
			updated_at = NOW()
		RETURNING id`,
		gameID, editionCode, editionName, g.EditionDescription,
	).Scan(&editionID); err != nil {
		return 0, fmt.Errorf("upsert edition %s/%s: %w", slug, editionCode, err)
	}

	for _, p := range g.Prices {
		region := strings.ToUpper(strings.TrimSpace(p.RegionCode))
		currency := strings.ToUpper(strings.TrimSpace(p.Currency))
		if region == "" || len(currency) != 3 || p.AmountMinor < 0 {
			continue
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO game_price(edition_id, region_code, currency, amount_minor)
			VALUES ($1, $2, $3, $4)
			ON CONFLICT (edition_id, region_code, currency) WHERE active_until IS NULL DO UPDATE SET
				amount_minor = EXCLUDED.amount_minor,
				updated_at = NOW()`,
			editionID, region, currency, p.AmountMinor,
		); err != nil {
			return 0, fmt.Errorf("upsert price %s/%s/%s: %w", slug, region, currency, err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return 0, fmt.Errorf("commit catalog upsert %s: %w", slug, err)
	}
	return gameID, nil
}
