package pbapp

import (
	"os"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// ApplyS3Env configures PocketBase's S3 file storage from environment variables.
// It is intended to be called at startup (after Bootstrap and before creating
// the image cache/filesystem) so a fresh installation can use S3 from its very
// first start.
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
		if !settings.S3.Enabled {
			return nil
		}
		settings.S3.Enabled = false
		return app.Save(settings)
	}

	settings.S3.Enabled = true
	settings.S3.Bucket = strings.TrimSpace(getenv("S3_BUCKET"))
	settings.S3.Region = strings.TrimSpace(getenv("S3_REGION"))
	settings.S3.Endpoint = strings.TrimSpace(getenv("S3_ENDPOINT"))
	settings.S3.AccessKey = strings.TrimSpace(getenv("S3_ACCESS_KEY"))
	settings.S3.Secret = strings.TrimSpace(getenv("S3_SECRET"))
	settings.S3.ForcePathStyle = envBool(getenv("S3_FORCE_PATH_STYLE"))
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
