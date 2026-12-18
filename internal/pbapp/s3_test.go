package pbapp

import (
	"testing"
)

func TestApplyS3Env(t *testing.T) {
	if err := ApplyS3Env(nil, nil); err != nil {
		t.Errorf("nil app = %v", err)
	}
	app, _ := openTestApp(t)

	// Unset S3_ENABLED leaves settings unchanged.
	if err := ApplyS3Env(app, func(string) string { return "" }); err != nil {
		t.Fatal(err)
	}
	if app.Settings().S3.Enabled {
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

	// Valid config persists into PocketBase settings.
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
	s3 := app.Settings().S3
	if !s3.Enabled || s3.Bucket != "watchlog-files" || s3.Region != "eu-west-1" ||
		s3.Endpoint != "https://s3.example.com" || s3.AccessKey != "access" ||
		s3.Secret != "secret" || !s3.ForcePathStyle {
		t.Errorf("S3 settings = %+v", s3)
	}

	// Explicit false disables it again.
	if err := ApplyS3Env(app, func(key string) string {
		if key == "S3_ENABLED" {
			return "false"
		}
		return ""
	}); err != nil {
		t.Fatal(err)
	}
	if app.Settings().S3.Enabled {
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
