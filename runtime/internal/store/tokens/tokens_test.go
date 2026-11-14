package tokens_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "modernc.org/sqlite"

	"github.com/baori-ai/baori/runtime/internal/store"
	"github.com/baori-ai/baori/runtime/internal/store/conformance"
	"github.com/baori-ai/baori/runtime/internal/store/tokens"
)

func database(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(t.TempDir(), "s.db"))
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	for _, statement := range tokens.Steps("INTEGER") {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	return db
}

func TestAC62TheSignInSuiteRunsOnTheSharedStatements(t *testing.T) {
	conformance.SignIns(t, conformance.SignInHarness{
		Fresh: func(t *testing.T) store.SignIns {
			t.Helper()
			return tokens.New(database(t), false)
		},
	})
}

func TestAC61AStoreThatFailsGivesAnErrorAndNeverAToken(t *testing.T) {
	db := database(t)
	s := tokens.New(db, false)
	for _, statement := range tokens.Down() {
		if _, err := db.ExecContext(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	errs := []error{
		s.SavePending(store.Pending{}), s.SaveSignIn(store.SignIn{}), s.RenewSignIn(store.SignIn{}, ""),
		s.MarkNeedsSignIn("c", "t", "a", "s"),
		s.UnlockSignIn("c", "t", "a", "h"),
	}
	_, err := s.TakePending(store.PendingState, "d", now)
	errs = append(errs, err)
	_, err = s.ReadSignIn("c", "t", "a")
	errs = append(errs, err)
	_, err = s.DeleteSignIn("c", "t", "a")
	errs = append(errs, err)
	_, err = s.DeleteSignIns("c", "t")
	errs = append(errs, err)
	_, err = s.ListSignIns("c", "t", "", 1)
	errs = append(errs, err)
	_, err = s.CountSignIns("t")
	errs = append(errs, err)
	_, err = s.LockSignIn("c", "t", "a", "h", now, now)
	errs = append(errs, err)
	for i, err := range errs {
		if err == nil || !strings.Contains(err.Error(), "sign-in") {
			t.Errorf("call %d on a store without its tables gave %v", i, err)
		}
	}
}

func TestAC62PlaceholdersAreNumberedForPostgres(t *testing.T) {
	if got := tokens.QueryOf(true, "a = ? AND b = ?"); got != "a = $1 AND b = $2" {
		t.Fatalf("got %q", got)
	}
	if got := tokens.QueryOf(false, "a = ?"); got != "a = ?" {
		t.Fatalf("got %q", got)
	}
}
