package server

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/go-sql-driver/mysql"
)

func TestWaitForDatabaseRecoversFromTemporaryStartupFailures(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
	}{
		{"connection refused", &net.OpError{Op: "dial", Net: "tcp", Err: syscall.ECONNREFUSED}},
		{"DNS not ready", &net.DNSError{Err: "no such host", Name: "mysql", IsNotFound: true}},
		{"connection interrupted", io.ErrUnexpectedEOF},
		{"connections exhausted", &mysql.MySQLError{Number: 1040, Message: "Too many connections"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				attempts := 0
				err := waitForDatabase(t.Context(), func(ctx context.Context) error {
					attempts++
					if _, ok := ctx.Deadline(); !ok {
						t.Fatal("database attempt has no timeout")
					}
					if attempts < 3 {
						return tc.err
					}
					return nil
				})
				if err != nil || attempts != 3 {
					t.Fatalf("startup err=%v attempts=%d, want recovery after three attempts", err, attempts)
				}
			})
		})
	}
}

func TestWaitForDatabasePreservesPermanentError(t *testing.T) {
	want := &mysql.MySQLError{Number: 1045, Message: "Access denied"}
	attempts := 0
	err := waitForDatabase(t.Context(), func(context.Context) error {
		attempts++
		return want
	})
	if err != want || attempts != 1 {
		t.Fatalf("startup err=%v attempts=%d, want original error without retry", err, attempts)
	}
}

func TestWaitForDatabaseDiagnosticFailureDoesNotPreventRecovery(t *testing.T) {
	useDiagnosticTestLogger(t, panickingDiagnosticHandler{slog.NewTextHandler(io.Discard, nil)})
	synctest.Test(t, func(t *testing.T) {
		attempts := 0
		err := waitForDatabase(t.Context(), func(context.Context) error {
			attempts++
			if attempts == 1 {
				return io.EOF
			}
			return nil
		})
		if err != nil || attempts != 2 {
			t.Fatalf("startup err=%v attempts=%d, want recovery despite diagnostic panic", err, attempts)
		}
	})
}

func TestWaitForDatabaseTimeoutAndCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		attempts := 0
		go func() {
			time.Sleep(databasePingTimeout + time.Second)
			cancel()
		}()
		err := waitForDatabase(ctx, func(attempt context.Context) error {
			attempts++
			<-attempt.Done()
			return attempt.Err()
		})
		if !errors.Is(err, context.Canceled) || attempts != 1 {
			t.Fatalf("startup err=%v attempts=%d, want cancellation during retry wait", err, attempts)
		}
	})
}
