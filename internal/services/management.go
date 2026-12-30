package services

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/domain"
	"github.com/kiberdruzhinnik/kpapers/internal/providers"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/documents"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/feeds"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/jobs"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/months"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/years"
)

type FeedInput struct {
	DisplayName            string `json:"display_name"`
	Description            string `json:"description"`
	RefreshIntervalSeconds *int64 `json:"refresh_interval_seconds"`
}

type QueuedRefresh struct {
	JobID  string `json:"job_id"`
	Status string `json:"status"`
}

type DiscoveryResult struct {
	DiscoveredPDFs int `json:"discovered_pdfs"`
}

func ValidFeedInput(input FeedInput) bool {
	return domain.ValidFeedInput(input.DisplayName, input.RefreshIntervalSeconds)
}

func SetPromotionOverride(ctx context.Context, database *sql.DB, documentID string, value *string) error {
	if !domain.ValidPromotionOverride(value) {
		return ErrInvalidInput
	}
	updated, err := documents.SetPromotionOverride(ctx, database, documentID, value)
	if err != nil {
		return fmt.Errorf("%w: set promotion override", ErrInternal)
	}
	if !updated {
		return ErrNotFound
	}
	return nil
}

func ForceFeedRefresh(ctx context.Context, database *sql.DB, feedID string) (QueuedRefresh, error) {
	exists, err := feeds.ExistsActive(ctx, database, feedID)
	if err != nil {
		return QueuedRefresh{}, fmt.Errorf("%w: find active feed", ErrInternal)
	}
	if !exists {
		return QueuedRefresh{}, ErrNotFound
	}
	return queueForceRefresh(ctx, database, "feed", feedID, nil, nil)
}

func ForceYearRefresh(ctx context.Context, database *sql.DB, feedID string, year int64) (QueuedRefresh, error) {
	exists, err := years.ExistsActive(ctx, database, feedID, year)
	if err != nil {
		return QueuedRefresh{}, fmt.Errorf("%w: find active year", ErrInternal)
	}
	if !exists {
		return QueuedRefresh{}, ErrNotFound
	}
	return queueForceRefresh(ctx, database, "year", feedID, &year, nil)
}

func ForceMonthRefresh(ctx context.Context, database *sql.DB, monthID string) (QueuedRefresh, error) {
	scope, err := months.ActiveScope(ctx, database, monthID)
	if err != nil {
		return QueuedRefresh{}, fmt.Errorf("%w: find active month", ErrInternal)
	}
	if scope == nil {
		return QueuedRefresh{}, ErrNotFound
	}
	return queueForceRefresh(ctx, database, "month", scope.FeedID, &scope.Year, &monthID)
}

func queueForceRefresh(ctx context.Context, database *sql.DB, scope, feedID string, year *int64, monthID *string) (QueuedRefresh, error) {
	id, err := repositories.NewID()
	if err != nil {
		return QueuedRefresh{}, fmt.Errorf("%w: create refresh job ID", ErrInternal)
	}
	if err := jobs.EnqueueForce(ctx, database, id, scope, feedID, year, monthID); err != nil {
		return QueuedRefresh{}, fmt.Errorf("%w: enqueue refresh", ErrInternal)
	}
	return QueuedRefresh{JobID: id, Status: "queued"}, nil
}

func DiscoverMonth(ctx context.Context, database *sql.DB, monthID string, runtime config.AppConfig) (DiscoveryResult, error) {
	target, err := months.ActiveDiscoveryTarget(ctx, database, monthID)
	if err != nil {
		return DiscoveryResult{}, fmt.Errorf("%w: load discovery target", ErrInternal)
	}
	if target == nil {
		return DiscoveryResult{}, ErrNotFound
	}
	effective, err := ResolveForFeed(ctx, database, target.FeedID, runtime)
	if err != nil {
		return DiscoveryResult{}, ErrUpstream
	}
	files, err := providers.ListRootPDFs(ctx, target.Provider, target.SourceURL, effective)
	if err != nil {
		return DiscoveryResult{}, ErrUpstream
	}
	for _, file := range files {
		providerID := file.ProviderID
		document := documents.DiscoveredDocument{
			ProviderFileID:     &providerID,
			SourcePath:         file.Path,
			Filename:           file.Filename,
			SourceURL:          file.PublicURL,
			ContentFingerprint: file.Fingerprint,
			SizeBytes:          int64(file.Size),
			ProviderModifiedAt: file.Modified,
		}
		if err := documents.UpsertDiscovered(ctx, database, monthID, document); err != nil {
			return DiscoveryResult{}, fmt.Errorf("%w: save discovered document", ErrInternal)
		}
	}
	return DiscoveryResult{DiscoveredPDFs: len(files)}, nil
}

func CreateYear(ctx context.Context, database *sql.DB, feedID string, year int64) (years.Year, error) {
	if !domain.ValidYear(year) {
		return years.Year{}, ErrInvalidInput
	}
	inserted, err := years.Create(ctx, database, feedID, year)
	if err != nil {
		return years.Year{}, fmt.Errorf("%w: create year", ErrConflict)
	}
	if !inserted {
		return years.Year{}, ErrNotFound
	}
	return years.Year{FeedID: feedID, Year: year, Active: true}, nil
}

func CreateMonth(ctx context.Context, database *sql.DB, feedID string, year, month int64, sourceURL string, runtime config.AppConfig) (months.Month, error) {
	if !domain.ValidMonth(month) {
		return months.Month{}, ErrInvalidInput
	}
	provider, err := providers.ValidateSourceURL(sourceURL, runtime.E2EFixtureMode)
	if err != nil {
		return months.Month{}, ErrInvalidInput
	}
	id, err := repositories.NewID()
	if err != nil {
		return months.Month{}, fmt.Errorf("%w: create month ID", ErrInternal)
	}
	inserted, err := months.Create(ctx, database, id, feedID, year, month, provider, sourceURL)
	if err != nil {
		return months.Month{}, fmt.Errorf("%w: create month", ErrConflict)
	}
	if !inserted {
		return months.Month{}, ErrNotFound
	}
	created, err := months.Get(ctx, database, id)
	if err != nil {
		return months.Month{}, fmt.Errorf("%w: load created month", ErrInternal)
	}
	if created == nil {
		return months.Month{}, fmt.Errorf("%w: find created month", ErrInternal)
	}
	return *created, nil
}

func CreateFeed(ctx context.Context, database *sql.DB, input FeedInput) (feeds.Feed, error) {
	if !ValidFeedInput(input) {
		return feeds.Feed{}, ErrInvalidInput
	}
	id, err := repositories.NewID()
	if err != nil {
		return feeds.Feed{}, fmt.Errorf("%w: create feed ID", ErrInternal)
	}
	feed, err := feeds.Create(ctx, database, id, trim(input.DisplayName), trim(input.Description), input.RefreshIntervalSeconds)
	if err != nil {
		return feeds.Feed{}, fmt.Errorf("%w: create feed", ErrInternal)
	}
	return feed, nil
}

func UpdateFeed(ctx context.Context, database *sql.DB, id string, input FeedInput) (feeds.Feed, error) {
	if !ValidFeedInput(input) {
		return feeds.Feed{}, ErrInvalidInput
	}
	feed, err := feeds.Update(ctx, database, id, trim(input.DisplayName), trim(input.Description), input.RefreshIntervalSeconds)
	if err != nil {
		return feeds.Feed{}, fmt.Errorf("%w: update feed", ErrInternal)
	}
	if feed == nil {
		return feeds.Feed{}, ErrNotFound
	}
	return *feed, nil
}

func trim(value string) string {
	return strings.TrimSpace(value)
}
