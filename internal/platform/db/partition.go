package db

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Period is the size of one partition of a RangeTable.
type Period int

// Partition periods (ADR 0008).
const (
	Daily Period = iota
	Monthly
)

// Maintenance statements run longer than API statements and must not wait
// forever behind other locks (postgres-engineering: lock_timeout for DDL).
const (
	maintenanceStatementTimeout = "5min"
	maintenanceLockTimeout      = "5s"
)

// RangeTable is a parent table range-partitioned by a timestamptz column in
// UTC. Partitions are named <parent>_pYYYYMMDD (daily) or <parent>_pYYYYMM
// (monthly), so their range can be read from the name.
type RangeTable struct {
	Parent string
	Period Period
}

// Start returns the start of the partition that contains t.
func (rt RangeTable) Start(t time.Time) time.Time {
	t = t.UTC()
	if rt.Period == Monthly {
		return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, time.UTC)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
}

// Next returns the start of the partition after the one starting at start.
func (rt RangeTable) Next(start time.Time) time.Time {
	if rt.Period == Monthly {
		return start.AddDate(0, 1, 0)
	}
	return start.AddDate(0, 0, 1)
}

// Name returns the name of the partition that starts at start.
func (rt RangeTable) Name(start time.Time) string {
	if rt.Period == Monthly {
		return rt.Parent + "_p" + start.Format("200601")
	}
	return rt.Parent + "_p" + start.Format("20060102")
}

// parse returns the start encoded in a partition name of rt.
func (rt RangeTable) parse(name string) (time.Time, bool) {
	suffix, ok := strings.CutPrefix(name, rt.Parent+"_p")
	if !ok {
		return time.Time{}, false
	}
	layout := "20060102"
	if rt.Period == Monthly {
		layout = "200601"
	}
	if len(suffix) != len(layout) {
		return time.Time{}, false
	}
	t, err := time.ParseInLocation(layout, suffix, time.UTC)
	return t, err == nil
}

// EnsurePartitions creates the count partitions starting with the one that
// contains from, skipping those that exist. It returns how many it created.
func EnsurePartitions(ctx context.Context, pool *pgxpool.Pool, rt RangeTable, from time.Time, count int) (int, error) {
	existing, err := partitions(ctx, pool, rt)
	if err != nil {
		return 0, err
	}
	created := 0
	start := rt.Start(from)
	for range count {
		end := rt.Next(start)
		name := rt.Name(start)
		if _, ok := existing[name]; !ok {
			// Bounds come from formatted times, not user input; identifiers are quoted.
			sql := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS %s PARTITION OF %s FOR VALUES FROM ('%s') TO ('%s')`,
				pgx.Identifier{name}.Sanitize(), pgx.Identifier{rt.Parent}.Sanitize(),
				start.Format(time.RFC3339), end.Format(time.RFC3339))
			err := InTx(ctx, pool, func(tx pgx.Tx) error {
				if _, err := tx.Exec(ctx, `SET LOCAL lock_timeout = '`+maintenanceLockTimeout+`'`); err != nil {
					return err
				}
				_, err := tx.Exec(ctx, sql)
				return err
			})
			if err != nil {
				return created, fmt.Errorf("db: create partition %s: %w", name, err)
			}
			created++
		}
		start = end
	}
	return created, nil
}

// DroppedPartition describes a partition removed by DropPartitionsBefore.
type DroppedPartition struct {
	Name string
	// EstimatedRows is the planner estimate (pg_class.reltuples), 0 when unknown.
	EstimatedRows int64
}

// DropPartitionsBefore detaches (CONCURRENTLY, so readers of the parent are
// not blocked) and drops every partition of rt whose whole range ends at or
// before cutoff. Partitions whose names do not follow rt's pattern are left
// alone.
func DropPartitionsBefore(ctx context.Context, pool *pgxpool.Pool, rt RangeTable, cutoff time.Time) ([]DroppedPartition, error) {
	existing, err := partitions(ctx, pool, rt)
	if err != nil {
		return nil, err
	}
	var dropped []DroppedPartition
	for name, p := range existing {
		start, ok := rt.parse(name)
		if !ok || rt.Next(start).After(cutoff) {
			continue
		}
		if err := detachAndDrop(ctx, pool, rt.Parent, name, p.detachPending); err != nil {
			return dropped, err
		}
		dropped = append(dropped, DroppedPartition{Name: name, EstimatedRows: max(p.reltuples, 0)})
	}
	return dropped, nil
}

func detachAndDrop(ctx context.Context, pool *pgxpool.Pool, parent, name string, pending bool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("db: acquire: %w", err)
	}
	defer conn.Release()
	// DETACH CONCURRENTLY cannot run in a transaction block, so the timeouts
	// are set on the session and restored before the connection goes back.
	if _, err := conn.Exec(ctx, `SET statement_timeout = '`+maintenanceStatementTimeout+`'`); err != nil {
		return fmt.Errorf("db: set timeout: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.WithoutCancel(ctx), `SET statement_timeout = '`+statementTimeout+`'`)
	}()
	mode := "CONCURRENTLY"
	if pending {
		// An interrupted concurrent detach leaves the partition pending; finish it.
		mode = "FINALIZE"
	}
	p, n := pgx.Identifier{parent}.Sanitize(), pgx.Identifier{name}.Sanitize()
	if _, err := conn.Exec(ctx, fmt.Sprintf(`ALTER TABLE %s DETACH PARTITION %s %s`, p, n, mode)); err != nil {
		return fmt.Errorf("db: detach %s: %w", name, err)
	}
	if _, err := conn.Exec(ctx, `DROP TABLE `+n); err != nil {
		return fmt.Errorf("db: drop %s: %w", name, err)
	}
	return nil
}

// PartitionsFrom returns how many partitions of rt start at or after the
// partition that contains t (ADR 0008 "partitions ahead").
func PartitionsFrom(ctx context.Context, pool *pgxpool.Pool, rt RangeTable, t time.Time) (int, error) {
	existing, err := partitions(ctx, pool, rt)
	if err != nil {
		return 0, err
	}
	first, n := rt.Start(t), 0
	for name, p := range existing {
		if start, ok := rt.parse(name); ok && !start.Before(first) && !p.detachPending {
			n++
		}
	}
	return n, nil
}

// HasPartitions reports whether the partitions containing each of the times exist.
func HasPartitions(ctx context.Context, pool *pgxpool.Pool, rt RangeTable, times ...time.Time) (bool, error) {
	existing, err := partitions(ctx, pool, rt)
	if err != nil {
		return false, err
	}
	for _, t := range times {
		if p, ok := existing[rt.Name(rt.Start(t))]; !ok || p.detachPending {
			return false, nil
		}
	}
	return true, nil
}

type partitionInfo struct {
	detachPending bool
	reltuples     int64
}

// partitions lists the partitions of rt.Parent in the current search path.
func partitions(ctx context.Context, pool *pgxpool.Pool, rt RangeTable) (map[string]partitionInfo, error) {
	rows, err := pool.Query(ctx, `
		SELECT c.relname, i.inhdetachpending, c.reltuples::bigint
		FROM pg_inherits i JOIN pg_class c ON c.oid = i.inhrelid
		WHERE i.inhparent = to_regclass($1)`, pgx.Identifier{rt.Parent}.Sanitize())
	if err != nil {
		return nil, fmt.Errorf("db: list partitions of %s: %w", rt.Parent, err)
	}
	out := map[string]partitionInfo{}
	for rows.Next() {
		var name string
		var p partitionInfo
		if err := rows.Scan(&name, &p.detachPending, &p.reltuples); err != nil {
			return nil, fmt.Errorf("db: list partitions of %s: %w", rt.Parent, err)
		}
		out[name] = p
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("db: list partitions of %s: %w", rt.Parent, err)
	}
	return out, nil
}

// deleteBatch caps each DELETE statement (ADR 0008), so retention never
// holds long locks or produces one huge transaction.
const deleteBatch = 10000

// DeleteBatched deletes the rows of table where column < before, at most
// 10,000 per statement, until none are left. It returns how many it deleted.
func DeleteBatched(ctx context.Context, pool *pgxpool.Pool, table, column string, before time.Time) (int64, error) {
	t, c := pgx.Identifier{table}.Sanitize(), pgx.Identifier{column}.Sanitize()
	sql := fmt.Sprintf(`DELETE FROM %s WHERE ctid IN (SELECT ctid FROM %s WHERE %s < $1 LIMIT %d)`, t, t, c, deleteBatch)
	var total int64
	for {
		tag, err := pool.Exec(ctx, sql, before)
		if err != nil {
			return total, fmt.Errorf("db: delete from %s: %w", table, err)
		}
		total += tag.RowsAffected()
		if tag.RowsAffected() < deleteBatch {
			return total, nil
		}
	}
}
