package auth

import "ganigeorgiev.com/pocketbase/pocketbase/core"

// SyncPocketBase mirrors WatchLog's auth flags into the PocketBase users auth
// collection options: PasswordAuth.Enabled and CreateRule (registration).
// Custom hooks still enforce blocked users and the auth flags on custom flows.
func SyncPocketBase(app core.App, registrationEnabled, passwordEnabled bool) error {
	if app == nil {
		return nil
	}
	col, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return err
	}
	col.PasswordAuth.Enabled = passwordEnabled
	if registrationEnabled {
		col.CreateRule = strPtr("")
	} else {
		col.CreateRule = nil
	}
	return app.Save(col)
}

func strPtr(s string) *string { return &s }
