package auth

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase"
)

func TestSyncPocketBase(t *testing.T) {
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), HideStartBanner: true})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer app.ClearBootstrap()

	if err := SyncPocketBase(app, false, false); err != nil {
		t.Fatal(err)
	}
	col, _ := app.FindCollectionByNameOrId("users")
	if col.CreateRule != nil || col.PasswordAuth.Enabled {
		t.Error("registration/password should be disabled")
	}
	if err := SyncPocketBase(app, true, true); err != nil {
		t.Fatal(err)
	}
	col, _ = app.FindCollectionByNameOrId("users")
	if col.CreateRule == nil || *col.CreateRule != "" || !col.PasswordAuth.Enabled {
		t.Error("registration/password should be enabled")
	}
	if err := SyncPocketBase(nil, true, true); err != nil {
		t.Errorf("nil app should be no-op: %v", err)
	}
	col, _ = app.FindCollectionByNameOrId("users")
	if err := app.Delete(col); err != nil {
		t.Fatal(err)
	}
	if err := SyncPocketBase(app, true, true); err == nil {
		t.Error("expected error when users collection is missing")
	}
}
