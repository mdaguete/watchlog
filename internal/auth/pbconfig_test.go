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

	if err := SyncPocketBase(app, false, false, false); err != nil {
		t.Fatal(err)
	}
	col, _ := app.FindCollectionByNameOrId("users")
	if col.CreateRule != nil || col.PasswordAuth.Enabled {
		t.Error("registration/password should be disabled")
	}
	if err := SyncPocketBase(app, true, true, false); err != nil {
		t.Fatal(err)
	}
	col, _ = app.FindCollectionByNameOrId("users")
	if col.CreateRule == nil || *col.CreateRule != "" || !col.PasswordAuth.Enabled {
		t.Error("registration/password should be enabled")
	}
	// OIDC auto-registration needs a public create rule even when regular
	// registration is disabled (the Go hook gates non-OIDC creates).
	if err := SyncPocketBase(app, false, false, true); err != nil {
		t.Fatal(err)
	}
	col, _ = app.FindCollectionByNameOrId("users")
	if col.CreateRule == nil || *col.CreateRule != "" || col.PasswordAuth.Enabled {
		t.Error("OIDC should keep create rule public while password stays disabled")
	}
	if err := SyncPocketBase(nil, true, true, false); err != nil {
		t.Errorf("nil app should be no-op: %v", err)
	}
	col, _ = app.FindCollectionByNameOrId("users")
	if err := app.Delete(col); err != nil {
		t.Fatal(err)
	}
	if err := SyncPocketBase(app, true, true, false); err == nil {
		t.Error("expected error when users collection is missing")
	}
}
