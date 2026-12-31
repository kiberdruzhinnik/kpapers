package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/db"
	"github.com/kiberdruzhinnik/kpapers/internal/domain"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/forum_searches"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/settings"
)

const (
	defaultDiscoveryIntervalSeconds int64 = 3600
	searchTimeout                         = 90 * time.Second
	discoveryIntervalSetting              = "forum_discovery_interval_seconds"
	lastDiscoverySetting                  = "forum_discovery_last_attempt_at"
)

var runningSearches = struct {
	sync.Mutex
	ids map[string]struct{}
}{ids: make(map[string]struct{})}

func DiscoveryInterval(ctx context.Context, database *sql.DB) (int64, error) {
	raw, err := settings.Get(ctx, database, discoveryIntervalSetting)
	if err != nil {
		return 0, err
	}
	if raw != nil {
		value, parseErr := strconv.ParseInt(*raw, 10, 64)
		if parseErr == nil && domain.ValidDiscoveryInterval(value) {
			return value, nil
		}
	}
	return defaultDiscoveryIntervalSeconds, nil
}

func DiscoveryDue(lastAttempt *time.Time, now time.Time, intervalSeconds int64) bool {
	return lastAttempt == nil || !now.Before(lastAttempt.Add(time.Duration(intervalSeconds)*time.Second))
}

// ClaimDueDiscovery records a global attempt only when there are saved searches.
func ClaimDueDiscovery(ctx context.Context, database *sql.DB, now time.Time, intervalSeconds int64) ([]string, error) {
	raw, err := settings.Get(ctx, database, lastDiscoverySetting)
	if err != nil {
		return nil, err
	}
	var lastAttempt *time.Time
	if raw != nil {
		if parsed, parseErr := db.ParseTimestamp(*raw); parseErr == nil {
			lastAttempt = &parsed
		}
	}
	if !DiscoveryDue(lastAttempt, now.UTC(), intervalSeconds) {
		return []string{}, nil
	}
	ids, err := forum_searches.DueIDs(ctx, database)
	if err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return ids, nil
	}
	if err := settings.Set(ctx, database, lastDiscoverySetting, db.FormatTimestamp(now)); err != nil {
		return nil, err
	}
	return ids, nil
}

func RunDueDiscovery(ctx context.Context, database *sql.DB, runtime config.AppConfig) (int, error) {
	interval, err := DiscoveryInterval(ctx, database)
	if err != nil {
		return 0, err
	}
	searchIDs, err := ClaimDueDiscovery(ctx, database, time.Now().UTC(), interval)
	if err != nil {
		return 0, err
	}
	completed := 0
	for _, searchID := range searchIDs {
		if _, err := RunSearchDiscovery(ctx, database, searchID, runtime); err != nil {
			slog.Error("forum search discovery failed", "event", "forum_search_discovery_failed", "operation", "discover_forum_search", "search_id", searchID, "error", err.Error())
			continue
		}
		completed++
	}
	return completed, nil
}

func RunSearchDiscovery(ctx context.Context, database *sql.DB, searchID string, runtime config.AppConfig) (int, error) {
	if !acquireSearch(searchID) {
		return 0, nil
	}
	defer releaseSearch(searchID)
	target, err := forum_searches.GetTarget(ctx, database, searchID)
	if err != nil {
		return 0, fmt.Errorf("could not load forum search: %w", err)
	}
	if target == nil {
		return 0, errors.New("forum search no longer exists")
	}
	effective, err := ResolveForFeed(ctx, database, target.FeedID, runtime)
	if err != nil {
		message := err.Error()
		recordDiscoveryFailure(ctx, database, searchID, message)
		return 0, errors.New(message)
	}
	searchContext, cancel := context.WithTimeout(ctx, searchTimeout)
	defer cancel()
	threads, err := FetchForumSearch(searchContext, target.Term, target.Year, effective)
	if err != nil {
		message := effective.RedactText(truncateDiscoveryError(err.Error()))
		recordDiscoveryFailure(ctx, database, searchID, message)
		return 0, errors.New(message)
	}
	inputs := make([]forum_searches.DiscoveredThreadInput, 0, len(threads))
	for _, thread := range threads {
		inputs = append(inputs, forum_searches.DiscoveredThreadInput{Title: thread.Title, CanonicalURL: thread.CanonicalURL, Month: thread.Month})
	}
	if err := forum_searches.PersistDiscovery(ctx, database, searchID, inputs, db.FormatTimestamp(time.Now())); err != nil {
		message := fmt.Sprintf("could not save discovered threads: %v", err)
		recordDiscoveryFailure(ctx, database, searchID, message)
		return 0, errors.New(message)
	}
	return len(threads), nil
}

func acquireSearch(searchID string) bool {
	runningSearches.Lock()
	defer runningSearches.Unlock()
	if _, exists := runningSearches.ids[searchID]; exists {
		return false
	}
	runningSearches.ids[searchID] = struct{}{}
	return true
}

func releaseSearch(searchID string) {
	runningSearches.Lock()
	delete(runningSearches.ids, searchID)
	runningSearches.Unlock()
}

func recordDiscoveryFailure(ctx context.Context, database *sql.DB, searchID, message string) {
	_ = forum_searches.RecordFailure(ctx, database, searchID, db.FormatTimestamp(time.Now()), truncateDiscoveryError(message))
}

func truncateDiscoveryError(message string) string {
	message = strings.TrimSpace(message)
	runes := []rune(message)
	if len(runes) > 500 {
		return string(runes[:497]) + "..."
	}
	return message
}
