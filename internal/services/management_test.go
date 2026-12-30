package services

import (
	"context"
	"errors"
	"testing"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/documents"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/testdb"
)

func TestManagementQueuesRefreshAndValidatesOverrides(t *testing.T) {
	database := testdb.New(t)
	testdb.Scope(t, database, "feed", "Feed", "month", 2026, 11)
	testdb.Document(t, database, "doc", "month", "/doc.pdf", "doc.pdf", "promotional", "success", nil)

	feed, err := ForceFeedRefresh(context.Background(), database, "feed")
	if err != nil || feed.Status != "queued" || feed.JobID == "" {
		t.Fatalf("feed refresh = %#v, err=%v", feed, err)
	}
	year, err := ForceYearRefresh(context.Background(), database, "feed", 2026)
	if err != nil || year.Status != "queued" || year.JobID == feed.JobID {
		t.Fatalf("year refresh = %#v, err=%v", year, err)
	}
	month, err := ForceMonthRefresh(context.Background(), database, "month")
	if err != nil || month.Status != "queued" || month.JobID == year.JobID {
		t.Fatalf("month refresh = %#v, err=%v", month, err)
	}
	if _, err := ForceFeedRefresh(context.Background(), database, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing feed refresh error = %v", err)
	}
	var queued int
	if err := database.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM refresh_jobs WHERE status='queued' AND force=1").Scan(&queued); err != nil || queued != 3 {
		t.Fatalf("queued force count = %d, err=%v", queued, err)
	}
	include := "include"
	if err := SetPromotionOverride(context.Background(), database, "doc", &include); err != nil {
		t.Fatal(err)
	}
	invalid := "publish"
	if err := SetPromotionOverride(context.Background(), database, "doc", &invalid); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid override error = %v", err)
	}
	stored, err := documents.ListByMonth(context.Background(), database, "month")
	if err != nil || len(stored) != 1 || stored[0].PromotionalOverride == nil || *stored[0].PromotionalOverride != include {
		t.Fatalf("stored promotion override = %#v, err=%v", stored, err)
	}
}

func TestCreateFeedYearAndFixtureMonth(t *testing.T) {
	database := testdb.New(t)
	interval := int64(900)
	feed, err := CreateFeed(context.Background(), database, FeedInput{DisplayName: " Feed ", Description: " desc ", RefreshIntervalSeconds: &interval})
	if err != nil || feed.ID == "" || feed.DisplayName != "Feed" || feed.Description != "desc" {
		t.Fatalf("created feed = %#v, err=%v", feed, err)
	}
	year, err := CreateYear(context.Background(), database, feed.ID, 2026)
	if err != nil || !year.Active || year.Year != 2026 {
		t.Fatalf("created year = %#v, err=%v", year, err)
	}
	if _, err := CreateYear(context.Background(), database, feed.ID, 0); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("invalid year error = %v", err)
	}
	runtime := config.AppConfig{E2EFixtureMode: true}
	month, err := CreateMonth(context.Background(), database, feed.ID, 2026, 11, "fixture://demo/", runtime)
	if err != nil || month.ID == "" || month.Provider != "yandex_disk" || month.SourceURL != "fixture://demo/" {
		t.Fatalf("created fixture month = %#v, err=%v", month, err)
	}
	if _, err := CreateMonth(context.Background(), database, feed.ID, 2026, 12, "fixture://demo/", config.AppConfig{}); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("fixture without E2E mode error = %v", err)
	}
}
