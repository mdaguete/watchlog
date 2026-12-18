package pbapp

import "testing"

func TestApplyS3Env(t *testing.T) {
	if err := ApplyS3Env(nil, nil); err != nil {
		t.Errorf("nil app = %v", err)
	}
	app, _ := openTestApp(t)

	// Unset S3_ENABLED leaves settings unchanged.
	if err := ApplyS3Env(app, func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
	if app.Settings().S3.Enabled || app.Settings().Backups.S3.Enabled {
		t.Fatal("S3 should remain disabled")
	}

	// Invalid enabled config is rejected by validation.
	bad := func(key string) string {
		if key == "S3_ENABLED" {
			return "true"
		}
		return ""
	}
	if err := ApplyS3Env(app, bad); err == nil {
		t.Error("expected validation error for incomplete S3 config")
	}

	// Valid config persists into PocketBase settings and is reused for native
	// backup storage.
	env := map[string]string{
		"S3_ENABLED":          "true",
		"S3_BUCKET":           "watchlog-files",
		"S3_REGION":           "eu-west-1",
		"S3_ENDPOINT":         "https://s3.example.com",
		"S3_ACCESS_KEY":       "access",
		"S3_SECRET":           "secret",
		"S3_FORCE_PATH_STYLE": "1",
	}
	if err := ApplyS3Env(app, func(key string) string { return env[key] }); err != nil {
		t.Fatal(err)
	}
	appS3 := app.Settings().S3
	if !appS3.Enabled || appS3.Bucket != "watchlog-files" || appS3.Region != "eu-west-1" ||
		appS3.Endpoint != "https://s3.example.com" || appS3.AccessKey != "access" ||
		appS3.Secret != "secret" || !appS3.ForcePathStyle {
		t.Errorf("app S3 settings = %+v", appS3)
	}
	backupS3 := app.Settings().Backups.S3
	if !backupS3.Enabled || backupS3.Bucket != "watchlog-files" || backupS3.Region != "eu-west-1" ||
		backupS3.Endpoint != "https://s3.example.com" || backupS3.AccessKey != "access" ||
		backupS3.Secret != "secret" || !backupS3.ForcePathStyle {
		t.Errorf("backup S3 settings = %+v", backupS3)
	}

	// Explicit false disables both app and backup S3.
	if err := ApplyS3Env(app, func(key string) string {
		if key == "S3_ENABLED" {
			return "false"
		}
		return ""
	}); err != nil {
		t.Fatal(err)
	}
	if app.Settings().S3.Enabled || app.Settings().Backups.S3.Enabled {
		t.Error("S3 should be disabled")
	}
	if err := ApplyS3Env(app, func(key string) string {
		if key == "S3_ENABLED" {
			return "0"
		}
		return ""
	}); err != nil {
		t.Fatal(err)
	}
}

func TestApplyBackupEnv(t *testing.T) {
	if err := ApplyBackupEnv(nil, nil); err != nil {
		t.Errorf("nil app = %v", err)
	}
	app, _ := openTestApp(t)
	noEnv := func(string) string { return "" }

	// Fresh app gets the default daily schedule and retention.
	if err := ApplyBackupEnv(app, noEnv); err != nil {
		t.Fatal(err)
	}
	if app.Settings().Backups.Cron != DefaultBackupCron || app.Settings().Backups.CronMaxKeep != DefaultBackupKeep {
		t.Errorf("backup defaults = %q / %d", app.Settings().Backups.Cron, app.Settings().Backups.CronMaxKeep)
	}

	// Custom env overrides cron and retention.
	env := map[string]string{"BACKUP_CRON": "30 5 * * *", "BACKUP_KEEP": "3"}
	if err := ApplyBackupEnv(app, func(key string) string { return env[key] }); err != nil {
		t.Fatal(err)
	}
	if app.Settings().Backups.Cron != "30 5 * * *" || app.Settings().Backups.CronMaxKeep != 3 {
		t.Errorf("backup env = %q / %d", app.Settings().Backups.Cron, app.Settings().Backups.CronMaxKeep)
	}

	// Unset env preserves existing admin-configured values.
	if err := ApplyBackupEnv(app, noEnv); err != nil {
		t.Fatal(err)
	}
	if app.Settings().Backups.Cron != "30 5 * * *" || app.Settings().Backups.CronMaxKeep != 3 {
		t.Errorf("backup preserved = %q / %d", app.Settings().Backups.Cron, app.Settings().Backups.CronMaxKeep)
	}

	// Invalid values are rejected.
	if err := ApplyBackupEnv(app, func(key string) string {
		if key == "BACKUP_KEEP" {
			return "abc"
		}
		return ""
	}); err == nil {
		t.Error("expected error for invalid BACKUP_KEEP")
	}
	if err := ApplyBackupEnv(app, func(key string) string {
		if key == "BACKUP_CRON" {
			return "not a cron"
		}
		return ""
	}); err == nil {
		t.Error("expected error for invalid BACKUP_CRON")
	}

	// off/disabled clears the cron.
	for _, v := range []string{"off", "disabled"} {
		if err := ApplyBackupEnv(app, func(key string) string {
			if key == "BACKUP_CRON" {
				return v
			}
			return ""
		}); err != nil {
			t.Fatal(err)
		}
		if app.Settings().Backups.Cron != "" {
			t.Errorf("BACKUP_CRON=%s left cron %q", v, app.Settings().Backups.Cron)
		}
	}

	// Unset env after disabled re-enables the default schedule.
	if err := ApplyBackupEnv(app, noEnv); err != nil {
		t.Fatal(err)
	}
	if app.Settings().Backups.Cron != DefaultBackupCron {
		t.Errorf("cron after re-enable = %q", app.Settings().Backups.Cron)
	}
}
