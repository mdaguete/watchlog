package backup

import (
	"archive/zip"
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"

	"github.com/mdaguete/watchlog/internal/db"
	"github.com/mdaguete/watchlog/internal/pbapp"
)

func TestRunUploadsBackupAndPrunes(t *testing.T) {
	app, err := pbapp.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.ClearBootstrap()
	database := db.NewWithApp(app, filepath.Join(app.DataDir(), "data.db"))

	fsys, err := app.NewFilesystem()
	if err != nil {
		t.Fatal(err)
	}
	oldBackups := []string{
		Prefix + "watchlog-daily-20260101-000000.zip",
		Prefix + "watchlog-daily-20260102-000000.zip",
		Prefix + "watchlog-daily-20260103-000000.zip",
	}
	for _, key := range oldBackups {
		if err := fsys.Upload([]byte("old"), key); err != nil {
			t.Fatal(err)
		}
	}
	if err := fsys.Upload([]byte("notes"), Prefix+"notes.txt"); err != nil {
		t.Fatal(err)
	}
	fsys.Close()

	key, err := Run(database, "daily", 2)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !strings.HasPrefix(key, Prefix+"watchlog-daily-") || !strings.HasSuffix(key, ".zip") {
		t.Errorf("unexpected key %q", key)
	}

	fsys, err = app.NewFilesystem()
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()
	if ok, _ := fsys.Exists(key); !ok {
		t.Error("uploaded backup not found in PocketBase filesystem")
	}
	if ok, _ := fsys.Exists(oldBackups[0]); ok {
		t.Error("oldest backup should have been pruned")
	}
	if ok, _ := fsys.Exists(oldBackups[1]); ok {
		t.Error("second oldest backup should have been pruned")
	}
	if ok, _ := fsys.Exists(oldBackups[2]); !ok {
		t.Error("newest old backup should be kept")
	}
	if ok, _ := fsys.Exists(Prefix + "notes.txt"); !ok {
		t.Error("non-zip files should not be pruned")
	}

	localName := strings.TrimPrefix(key, Prefix)
	if _, err := os.Stat(filepath.Join(app.DataDir(), "backups", localName)); !os.IsNotExist(err) {
		t.Errorf("local temporary backup should be removed, stat err = %v", err)
	}

	// Uploaded archive is a valid zip containing data.db and excluding previous
	// backups under storage/backups.
	reader, err := fsys.GetReader(key)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(reader)
	reader.Close()
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("backup is not a valid zip: %v", err)
	}
	hasDataDB := false
	for _, f := range zr.File {
		if f.Name == "data.db" {
			hasDataDB = true
		}
		if strings.HasPrefix(f.Name, "storage/backups/") {
			t.Errorf("backup recursively includes %q", f.Name)
		}
	}
	if !hasDataDB {
		t.Error("backup zip does not contain data.db")
	}
}

func TestRunErrors(t *testing.T) {
	if _, err := Run(nil, "daily", 1); err == nil {
		t.Error("expected error for nil database")
	}
	if _, err := Run(&db.DB{}, "daily", 1); err == nil {
		t.Error("expected error for database without app")
	}

	app, err := pbapp.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app.ClearBootstrap()
	database := db.NewWithApp(app, filepath.Join(app.DataDir(), "data.db"))
	// Block local filesystem creation by replacing storage with a file.
	if err := os.WriteFile(filepath.Join(app.DataDir(), "storage"), []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(database, "daily", 1); err == nil {
		t.Error("expected error when PocketBase filesystem cannot be created")
	}

	// Backup creation error (backups dir blocked).
	app2, err := pbapp.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer app2.ClearBootstrap()
	database2 := db.NewWithApp(app2, filepath.Join(app2.DataDir(), "data.db"))
	backupsDir := filepath.Join(app2.DataDir(), "backups")
	if err := os.RemoveAll(backupsDir); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(backupsDir, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(database2, "daily", 1); err == nil {
		t.Error("expected error when backups directory is blocked")
	}

	fsys, err := filesystem.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer fsys.Close()
	if _, err := uploadToFilesystem(fsys, filepath.Join(t.TempDir(), "missing.zip"), 1); err == nil {
		t.Error("expected error for missing local backup file")
	}
	backupFile := filepath.Join(t.TempDir(), "backup.zip")
	if err := os.WriteFile(backupFile, []byte("zip"), 0644); err != nil {
		t.Fatal(err)
	}
	closed, err := filesystem.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	closed.Close()
	if _, err := uploadToFilesystem(closed, backupFile, 1); err == nil {
		t.Error("expected upload error with closed filesystem")
	}

	pruneBackups(nil, 1)
	pruneBackups(fsys, 0)
	pruneBackups(closed, 1)

	// Prune with identical mod times uses the key as tie-breaker, and delete
	// errors are logged without aborting.
	dir := t.TempDir()
	fsys2, err := filesystem.NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer fsys2.Close()
	for _, key := range []string{Prefix + "a.zip", Prefix + "b.zip"} {
		if err := fsys2.Upload([]byte("zip"), key); err != nil {
			t.Fatal(err)
		}
	}
	t0 := time.Now().Add(-time.Hour)
	for _, name := range []string{"a.zip", "b.zip"} {
		if err := os.Chtimes(filepath.Join(dir, "backups", name), t0, t0); err != nil {
			t.Fatal(err)
		}
	}
	pruneBackups(fsys2, 1)
	if ok, _ := fsys2.Exists(Prefix + "a.zip"); ok {
		t.Error("older key should have been selected for pruning")
	}
	// Delete errors are logged without aborting.
	if err := fsys2.Upload([]byte("zip"), Prefix+"c.zip"); err != nil {
		t.Fatal(err)
	}
	fsys2.OnDelete().BindFunc(func(e *filesystem.DeleteEvent) error {
		return errors.New("delete blocked")
	})
	pruneBackups(fsys2, 1)
}
