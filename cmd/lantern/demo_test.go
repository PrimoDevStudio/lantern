package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/primodevstudio/lantern/internal/store"
)

func TestNextReset(t *testing.T) {
	now, _ := time.Parse(time.RFC3339, "2026-12-06T02:59:00Z")
	if got := nextReset(now).Format(time.RFC3339); got != "2026-12-06T03:00:00Z" {
		t.Fatalf("nextReset = %s", got)
	}
}

func TestSeedProfilesOnce(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "lantern.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	for range 2 {
		if err := seedProfiles(st); err != nil {
			t.Fatal(err)
		}
	}
	list, _ := st.Profiles(context.Background())
	if len(list) != 2 || !list[0].Admin || list[0].HasPIN {
		t.Fatalf("profiles = %+v", list)
	}
}
