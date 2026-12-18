package pbmigrations

import (
	"fmt"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Native PocketBase password reset email template pointing to the SPA.
func init() {
	core.AppMigrations.Register(upNativeAuth, nil, "1750000003_native_auth.go")
}

func upNativeAuth(app core.App) error {
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		return fmt.Errorf("find users: %w", err)
	}
	users.ResetPasswordTemplate = core.EmailTemplate{
		Subject: "Reset your " + core.EmailPlaceholderAppName + " password",
		Body: `<p>Hello,</p>
<p>Click on the button below to reset your password.</p>
<p>
  <a class="btn" href="` + core.EmailPlaceholderAppURL + `/#/reset-password?token=` + core.EmailPlaceholderToken + `" target="_blank" rel="noopener">Reset password</a>
</p>
<p><i>If you didn't ask to reset your password, please ignore this email.</i></p>
<p>
  Thanks,<br/>
  ` + core.EmailPlaceholderAppName + ` team
</p>`,
	}
	if err := app.Save(users); err != nil {
		return fmt.Errorf("save users reset template: %w", err)
	}
	return nil
}
