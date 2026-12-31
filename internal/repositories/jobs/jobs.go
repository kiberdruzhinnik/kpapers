// Package jobs implements refresh-job queries.
package jobs

import (
	"context"
	"database/sql"

	"github.com/kiberdruzhinnik/kpapers/internal/repositories"
)

type Job struct {
	ID      string
	Scope   string
	FeedID  string
	Year    *int64
	MonthID *string
	Force   bool
}

func EnqueueForce(ctx context.Context, database *sql.DB, id, scope, feedID string, year *int64, monthID *string) error {
	_, err := database.ExecContext(ctx,
		"INSERT INTO refresh_jobs (id,scope,feed_id,year,month_id,force,status) VALUES (?,?,?,?,?,1,'queued')", id, scope, feedID, year, monthID,
	)
	return err
}

func EnqueueScheduledMonth(ctx context.Context, database *sql.DB, id, feedID string, year int64, monthID string) error {
	_, err := database.ExecContext(ctx,
		"INSERT INTO refresh_jobs (id,scope,feed_id,year,month_id,force,status) VALUES (?, 'month', ?, ?, ?, 0, 'queued')", id, feedID, year, monthID,
	)
	return err
}

func HasPendingForMonth(ctx context.Context, database *sql.DB, monthID string) (bool, error) {
	return repositories.Exists(ctx, database,
		"SELECT EXISTS(SELECT 1 FROM refresh_jobs WHERE month_id=? AND status IN ('queued','running'))", monthID)
}

func NextQueued(ctx context.Context, database *sql.DB) (*Job, error) {
	var value Job
	err := database.QueryRowContext(ctx,
		"SELECT id,scope,feed_id,year,month_id,force FROM refresh_jobs WHERE status='queued' ORDER BY requested_at LIMIT 1",
	).Scan(&value.ID, &value.Scope, &value.FeedID, &value.Year, &value.MonthID, &value.Force)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &value, nil
}

func MarkRunning(ctx context.Context, database *sql.DB, id string) error {
	_, err := database.ExecContext(ctx,
		"UPDATE refresh_jobs SET status='running',started_at=CURRENT_TIMESTAMP WHERE id=? AND status='queued'", id,
	)
	return err
}

func Finish(ctx context.Context, database *sql.DB, id, status string, message *string) error {
	_, err := database.ExecContext(ctx,
		"UPDATE refresh_jobs SET status=?,finished_at=CURRENT_TIMESTAMP,error=? WHERE id=?", status, message, id,
	)
	return err
}
