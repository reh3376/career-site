// Package dbturn lets database-backed tests in different packages take
// turns at something that reaches every row of a table.
//
// `go test ./...` runs packages side by side, and in CI they share one
// database. Most tests touch only rows they made, so sharing is safe.
// A few call something that is global by design, and then one package's
// test can change a row another package's test is in the middle of using.
//
// The case this was written for: hiring's test of
// FailInterruptedReviewResumes, which fails every résumé left at
// "writing" because that is what a restart means, and handlers' test of
// writing one, which holds a row at "writing" while it checks what the
// admin is shown. Run together they collided about once in twenty: the
// row was failed from the other package, and the handlers test read
// "failed" where it had just written "writing". It was found when CI
// failed on a change that touched neither.
//
// A turn is a Postgres advisory lock, so it holds across processes, which
// is what two test binaries are. Only tests import this package.
package dbturn

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// The lock's key for each table that needs turns. Any fixed number does,
// as long as nothing else in the database uses it.
const reviewResumes int64 = 7_203_114_001

// ReviewResumes takes the turn for the review_resumes table and holds it
// until the test ends. Call it first in any test that leaves a row at
// "writing" for longer than one statement, or that calls
// FailInterruptedReviewResumes.
func ReviewResumes(t testing.TB, pool *pgxpool.Pool) {
	t.Helper()
	take(t, pool, reviewResumes)
}

func take(t testing.TB, pool *pgxpool.Pool, key int64) {
	t.Helper()
	// A lock belongs to the connection that took it, so one connection is
	// kept for the length of the test and nothing else uses it.
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatalf("dbturn: no connection to wait on: %v", err)
	}
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, key); err != nil {
		conn.Release()
		t.Fatalf("dbturn: waiting for the turn: %v", err)
	}
	t.Cleanup(func() {
		done, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		// If the unlock fails the lock still goes when the connection
		// closes, so the connection is closed and not handed back.
		if _, err := conn.Exec(done, `SELECT pg_advisory_unlock($1)`, key); err != nil {
			_ = conn.Conn().Close(done)
		}
		conn.Release()
	})
}
