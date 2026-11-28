package server

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"log/slog"
	"net"
	"time"

	"github.com/go-sql-driver/mysql"
)

const (
	databasePingTimeout = 5 * time.Second
	databaseRetryDelay  = 5 * time.Second
)

func waitForDatabase(ctx context.Context, ping func(context.Context) error) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		attempt, cancel := context.WithTimeout(ctx, databasePingTimeout)
		err := ping(attempt)
		cancel()
		if err == nil {
			return nil
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if !temporaryDatabaseError(err) {
			return err
		}
		func() {
			defer func() { _ = recover() }()
			slog.WarnContext(ctx, "database unavailable during startup; retrying", "error", err)
		}()
		timer := time.NewTimer(databaseRetryDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func temporaryDatabaseError(err error) bool {
	var networkError net.Error
	if errors.As(err, &networkError) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, driver.ErrBadConn) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	var mysqlError *mysql.MySQLError
	return errors.As(err, &mysqlError) && (mysqlError.Number == 1040 || mysqlError.Number == 1203)
}
