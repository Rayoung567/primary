package service

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestUpdateMinAgeSkipsRecentlyCheckedProfiles(t *testing.T) {
	s := newService(t)
	ctx := context.Background()
	url, mode := subscriptionServer(t, fixture(t, "uri-list.b64"))
	if _, err := s.Import(ctx, "main", url, ImportOptions{}); err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC()
	at := func(d time.Duration) func() time.Time { return func() time.Time { return base.Add(d) } }

	res, err := s.Update(ctx, nil, UpdateOptions{MinAge: 12 * time.Hour, Now: at(time.Hour)})
	if err != nil || len(res) != 1 || !res[0].Fresh || !res[0].Skipped || res[0].Nodes != 10 {
		t.Fatalf("recent profile should be skipped: %+v, %v", res, err)
	}

	res, err = s.Update(ctx, nil, UpdateOptions{MinAge: 12 * time.Hour, Now: at(13 * time.Hour)})
	if err != nil || res[0].Fresh || res[0].Err != nil || res[0].Changed {
		t.Fatalf("stale profile should be fetched (304): %+v, %v", res, err)
	}

	// A failed attempt counts as a check, so the next tick does not retry at once.
	mode.Store("fail")
	res, _ = s.Update(ctx, nil, UpdateOptions{MinAge: 12 * time.Hour, Now: at(26 * time.Hour)})
	if res[0].Err == nil {
		t.Fatalf("expected a failed update: %+v", res)
	}
	res, _ = s.Update(ctx, nil, UpdateOptions{MinAge: 12 * time.Hour, Now: at(27 * time.Hour)})
	if !res[0].Fresh {
		t.Errorf("failed attempt should delay the next scheduled one: %+v", res)
	}
	kept, _ := s.Store.LoadProfile("main")
	if len(kept.Subscription.Nodes) != 10 {
		t.Errorf("last good subscription lost")
	}
}

func TestCoreInfoReportsSupport(t *testing.T) {
	s := newService(t)
	t.Setenv("PRIMARY_FAKE_CORE", "1")
	exe, err := osExecutable()
	if err != nil {
		t.Fatal(err)
	}
	info, err := s.Core(context.Background(), exe)
	if err != nil {
		t.Fatal(err)
	}
	if info.Version != "1.13.0" || !info.Supported {
		t.Errorf("info = %+v", info)
	}
}

func osExecutable() (string, error) { return os.Executable() }
