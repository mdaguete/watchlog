package pbapp

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

const (
	// DefaultBackupCron schedules PocketBase's native auto backup daily at 04:00.
	DefaultBackupCron = "0 4 * * *"
	// DefaultBackupKeep is the default number of native auto backups retained.
	DefaultBackupKeep = 7
)

// ApplyS3Env configures PocketBase's S3 file storage and native backup storage
// from environment variables. It is intended to be called at startup (after
// Bootstrap and before creating the image cache/filesystem) so a fresh
// installation can use S3 from its very first start.
//
// Variables:
//
//	S3_ENABLED          true/1/yes/on enables S3 (false/0 disables it); unset leaves DB settings unchanged
//	S3_BUCKET           bucket name
//	S3_REGION           region
//	S3_ENDPOINT         S3 endpoint URL/host
//	S3_ACCESS_KEY       access key
//	S3_SECRET           secret key
//	S3_FORCE_PATH_STYLE true/1/yes/on enables path-style addressing
//
// The same S3 configuration is applied to PocketBase's native backups storage
// (Settings.Backups.S3) so auto backups use the same bucket/credentials.
// Invalid configurations are rejected by PocketBase settings validation.
func ApplyS3Env(app core.App, getenv func(string) string) error {
	if app == nil {
		return nil
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	rawEnabled := strings.TrimSpace(getenv("S3_ENABLED"))
	if rawEnabled == "" {
		return nil
	}
	settings := app.Settings()
	if !envBool(rawEnabled) {
		changed := false
		if settings.S3.Enabled {
			settings.S3.Enabled = false
			changed = true
		}
		if settings.Backups.S3.Enabled {
			settings.Backups.S3.Enabled = false
			changed = true
		}
		if !changed {
			return nil
		}
		return app.Save(settings)
	}

	s3 := core.S3Config{
		Enabled:        true,
		Bucket:         strings.TrimSpace(getenv("S3_BUCKET")),
		Region:         strings.TrimSpace(getenv("S3_REGION")),
		Endpoint:       strings.TrimSpace(getenv("S3_ENDPOINT")),
		AccessKey:      strings.TrimSpace(getenv("S3_ACCESS_KEY")),
		Secret:         strings.TrimSpace(getenv("S3_SECRET")),
		ForcePathStyle: envBool(getenv("S3_FORCE_PATH_STYLE")),
	}
	settings.S3 = s3
	settings.Backups.S3 = s3
	return app.Save(settings)
}

// ApplyBackupEnv configures PocketBase's native auto backup cron and retention
// from environment variables:
//
//	BACKUP_CRON  cron expression (default "0 4 * * *"); "off"/"disabled" disables it
//	BACKUP_KEEP  number of auto backups to keep (default 7)
//
// When the variables are unset, existing non-empty values stored in PocketBase
// settings (for example configured from the admin UI) are preserved. A fresh
// installation gets the default daily schedule and retention.
func ApplyBackupEnv(app core.App, getenv func(string) string) error {
	if app == nil {
		return nil
	}
	if getenv == nil {
		getenv = os.Getenv
	}
	settings := app.Settings()
	changed := false

	rawCron := strings.TrimSpace(getenv("BACKUP_CRON"))
	defaultedCron := false
	switch {
	case rawCron == "":
		if strings.TrimSpace(settings.Backups.Cron) == "" {
			settings.Backups.Cron = DefaultBackupCron
			defaultedCron = true
			changed = true
		}
	case rawCron == "off" || rawCron == "disabled":
		if settings.Backups.Cron != "" {
			settings.Backups.Cron = ""
			changed = true
		}
	default:
		if settings.Backups.Cron != rawCron {
			settings.Backups.Cron = rawCron
			changed = true
		}
	}

	rawKeep := strings.TrimSpace(getenv("BACKUP_KEEP"))
	if rawKeep != "" {
		n, err := strconv.Atoi(rawKeep)
		if err != nil || n <= 0 {
			return fmt.Errorf("invalid BACKUP_KEEP %q: must be a positive integer", rawKeep)
		}
		if settings.Backups.CronMaxKeep != n {
			settings.Backups.CronMaxKeep = n
			changed = true
		}
	} else if (defaultedCron || settings.Backups.CronMaxKeep <= 0) && settings.Backups.CronMaxKeep != DefaultBackupKeep {
		settings.Backups.CronMaxKeep = DefaultBackupKeep
		changed = true
	}

	if !changed {
		return nil
	}
	return app.Save(settings)
}

func envBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
