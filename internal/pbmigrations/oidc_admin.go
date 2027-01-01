package pbmigrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Adds the is_admin flag used for OIDC group-based admin mapping.
func init() {
	core.AppMigrations.Register(upOIDCAdmin, nil, "1750000005_oidc_admin.go")
}

func upOIDCAdmin(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users: %w", err)
	}
	if users.Fields.GetByName("is_admin") == nil {
		users.Fields.Add(boolField("is_admin"))
		if err := app.Save(users); err != nil {
			return fmt.Errorf("save users is_admin field: %w", err)
		}
	}
	return nil
}
