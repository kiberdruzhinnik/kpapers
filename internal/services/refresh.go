package services

import (
	"context"
	"database/sql"
	"log/slog"
	"strings"
	"time"

	"github.com/kiberdruzhinnik/kpapers/internal/config"
	"github.com/kiberdruzhinnik/kpapers/internal/db"
	"github.com/kiberdruzhinnik/kpapers/internal/logging"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/documents"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/jobs"
	"github.com/kiberdruzhinnik/kpapers/internal/repositories/months"
)

type RefreshService struct {
	Database  *sql.DB
	Runtime   config.AppConfig
	Processor PDFProcessor
}

func (service RefreshService) RunTick(ctx context.Context) {
	if err := service.ScheduleDue(ctx, time.Now().UTC()); err != nil {
		slog.Error("scheduler enqueue failed", "event", "scheduler_enqueue_failed", "operation", "enqueue_due_refreshes", "error", err.Error())
	}
	for {
		processed, err := service.ProcessOne(ctx)
		if err != nil {
			slog.Error("scheduler job failed", "event", "scheduler_job_failed", "operation", "process_refresh_job", "error", err.Error())
			break
		}
		if !processed {
			break
		}
	}
	if _, err := RunDueDiscovery(ctx, service.Database, service.Runtime); err != nil {
		slog.Error("forum discovery scheduling failed", "event", "scheduler_forum_discovery_failed", "operation", "schedule_forum_discovery", "error", err.Error())
	}
}

func (service RefreshService) ScheduleDue(ctx context.Context, now time.Time) error {
	return ScheduleDueAt(ctx, service.Database, now, service.Runtime.CurrentMonthRefreshSeconds)
}

func ScheduleDueAt(ctx context.Context, database *sql.DB, now time.Time, currentMonthInterval int64) error {
	now = now.UTC()
	dueMonths, err := months.DueMonths(ctx, database)
	if err != nil {
		return err
	}
	for _, month := range dueMonths {
		current := month.Year == int64(now.Year()) && month.Month == int64(now.Month())
		if !current {
			if month.NextRefreshAt != nil {
				if err := months.ClearNextRefresh(ctx, database, month.ID); err != nil {
					return err
				}
			}
			continue
		}
		var nextDue *time.Time
		if month.NextRefreshAt != nil {
			if parsed, parseErr := db.ParseTimestamp(*month.NextRefreshAt); parseErr == nil {
				nextDue = &parsed
			}
		}
		if nextDue != nil && nextDue.After(now) {
			continue
		}
		pending, err := jobs.HasPendingForMonth(ctx, database, month.ID)
		if err != nil {
			return err
		}
		if pending {
			continue
		}
		interval := currentMonthInterval
		if month.OverrideSeconds != nil {
			interval = *month.OverrideSeconds
		}
		id, err := repositories.NewID()
		if err != nil {
			return err
		}
		if err := jobs.EnqueueScheduledMonth(ctx, database, id, month.FeedID, month.Year, month.ID); err != nil {
			return err
		}
		if err := months.SetNextRefresh(ctx, database, month.ID, db.FormatTimestamp(now.Add(time.Duration(interval)*time.Second))); err != nil {
			return err
		}
	}
	return nil
}

func (service RefreshService) ProcessOne(ctx context.Context) (bool, error) {
	job, err := jobs.NextQueued(ctx, service.Database)
	if err != nil {
		return false, err
	}
	if job == nil {
		return false, nil
	}
	if err := jobs.MarkRunning(ctx, service.Database, job.ID); err != nil {
		return false, err
	}
	var monthIDs []string
	switch job.Scope {
	case "month":
		monthIDs, err = months.ActiveIDsForMonth(ctx, service.Database, job.MonthID)
	case "year":
		monthIDs, err = months.ActiveIDsForYear(ctx, service.Database, job.FeedID, job.Year)
	default:
		monthIDs, err = months.ActiveIDsForFeed(ctx, service.Database, job.FeedID)
	}
	if err != nil {
		return false, err
	}
	var failures []string
	for _, monthID := range monthIDs {
		result, detail := service.processMonth(ctx, job, monthID)
		now := db.FormatTimestamp(time.Now())
		if result != "success" {
			logging.RefreshFailed(job.ID, job.Scope, job.FeedID, monthID, detail)
			failures = append(failures, detail)
		}
		if err := months.RecordAttempt(ctx, service.Database, monthID, now, result, stringPointer(detail)); err != nil {
			return false, err
		}
	}
	status := "completed"
	var message *string
	if len(failures) > 0 {
		status = "failed"
		joined := truncateErrorSummary(strings.Join(failures, "; "))
		message = &joined
	}
	if err := jobs.Finish(ctx, service.Database, job.ID, status, message); err != nil {
		return false, err
	}
	return true, nil
}

func (service RefreshService) processMonth(ctx context.Context, job *jobs.Job, monthID string) (string, string) {
	if _, err := DiscoverMonth(ctx, service.Database, monthID, service.Runtime); err != nil {
		return "failure", "provider listing failed"
	}
	discovered, err := documents.ListByMonth(ctx, service.Database, monthID)
	if err != nil {
		return "failure", "could not load discovered files"
	}
	var documentErrors []string
	for _, document := range discovered {
		if _, err := ExtractDocument(ctx, service.Database, document.ID, job.Force, service.Runtime, service.Processor); err != nil {
			lastError, loadErr := documents.LastError(ctx, service.Database, document.ID)
			if loadErr != nil {
				return "failure", "could not load PDF failure details"
			}
			detail := "PDF processing failed without a recorded detail"
			if lastError != nil {
				detail = *lastError
			}
			documentErrors = append(documentErrors, document.Filename+": "+detail)
		}
	}
	if len(documentErrors) > 0 {
		return "failure", truncateErrorSummary(strings.Join(documentErrors, "; "))
	}
	return "success", ""
}

func truncateErrorSummary(message string) string {
	runes := []rune(message)
	if len(runes) > 4000 {
		return string(runes[:3997]) + "..."
	}
	return message
}

func stringPointer(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
