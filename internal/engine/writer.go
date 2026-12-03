package engine

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

// Write retry backoff (ADR 0018: exponential, max 5 s).
const (
	retryFirst = 100 * time.Millisecond
	retryMax   = 5 * time.Second
)

// writer stores batches one at a time and reports each outcome on done.
func (e *Engine) writer(ctx context.Context, lease Lease, batches <-chan Batch, done chan<- error) {
	for b := range batches {
		done <- e.write(ctx, lease, b)
	}
}

// write stores b, retrying connection and serialization errors with backoff
// until ctx ends. Any other error (bad data, missing partition) drops the
// results, which are the usual culprit, and retries the state changes once;
// if that fails too the batch is dropped. Only ErrFenced is returned.
func (e *Engine) write(ctx context.Context, lease Lease, b Batch) error {
	wait := retryFirst
	for {
		err := lease.Write(ctx, b)
		switch {
		case err == nil:
			e.m.written.Add(float64(len(b.Results)))
			return nil
		case errors.Is(err, ErrFenced):
			e.m.writeErrors.Add(float64(len(b.Results)), writeLeadershipLost)
			return err
		case ctx.Err() != nil:
			e.m.writeErrors.Add(float64(len(b.Results)), writeLeadershipLost)
			return nil
		case retryable(err):
			e.logger.WarnContext(ctx, "engine: batch write failed; retrying", "error", err, "wait", wait)
			select {
			case <-ctx.Done():
			case <-time.After(wait):
			}
			wait = min(2*wait, retryMax)
		default:
			e.logger.ErrorContext(ctx, "engine: batch write failed; dropping results", "error", err, "results", len(b.Results))
			if len(b.Results) == 0 {
				return nil
			}
			e.m.writeErrors.Add(float64(len(b.Results)), writeReason(err))
			b.Results = nil
		}
	}
}

// retryable reports connection problems, serialization failures and
// deadlocks: the transaction was rolled back and may succeed later.
func retryable(err error) bool {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "40001", pgErr.Code == "40P01": // serialization failure, deadlock
			return true
		case strings.HasPrefix(pgErr.Code, "08"), pgErr.Code == "57P01": // connection exception, admin shutdown
			return true
		}
		return false
	}
	var netErr net.Error
	return pgconn.SafeToRetry(err) || pgconn.Timeout(err) || errors.As(err, &netErr) ||
		errors.Is(err, net.ErrClosed) || errors.Is(err, context.DeadlineExceeded)
}

// writeReason classifies a non-retryable write error for the metric.
func writeReason(err error) string {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23514" && strings.Contains(pgErr.Message, "no partition") {
		return writeNoPartition
	}
	return writeBadData
}
