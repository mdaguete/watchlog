// Package backup creates PocketBase backups and uploads them to PocketBase's
// app filesystem (local storage/ or S3) under backups/.
package backup

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"

	"github.com/mdaguete/watchlog/internal/db"
)

const (
	// DefaultCron runs the daily backup at 04:00 server local time.
	DefaultCron = "0 4 * * *"
	// DefaultKeep is the default number of daily backups retained.
	DefaultKeep = 7
	// Prefix is the key prefix inside PocketBase's filesystem.
	Prefix = "backups/"
)

// Run creates a PocketBase backup and uploads the zip archive to the app
// filesystem (local <datadir>/storage or S3 when configured) under
// backups/<name>. It removes the local temporary backup after a successful
// upload and prunes older backups keeping the newest keep archives.
//
// If backup creation or upload fails, any local backup file is left in place
// so it is not lost.
func Run(database *db.DB, label string, keep int) (string, error) {
	if database == nil || database.App() == nil {
		return "", errors.New("PocketBase app not initialized")
	}
	localPath, err := database.Backup(label)
	if err != nil {
		return "", err
	}
	fsys, err := database.App().NewFilesystem()
	if err != nil {
		return "", err
	}
	defer fsys.Close()
	return uploadToFilesystem(fsys, localPath, keep)
}

func uploadToFilesystem(fsys *filesystem.System, localPath string, keep int) (string, error) {
	file, err := filesystem.NewFileFromPath(localPath)
	if err != nil {
		return "", err
	}
	name := filepath.Base(localPath)
	key := Prefix + name
	if err := fsys.UploadFile(file, key); err != nil {
		return "", err
	}
	if err := os.Remove(localPath); err != nil {
		log.Printf("Backup: failed to remove local backup %s: %v", localPath, err)
	}
	pruneBackups(fsys, keep)
	return key, nil
}

type backupItem struct {
	key string
	mod time.Time
}

func pruneBackups(fsys *filesystem.System, keep int) {
	if fsys == nil || keep <= 0 {
		return
	}
	objs, err := fsys.List(Prefix)
	if err != nil {
		log.Printf("Backup: failed to list backups: %v", err)
		return
	}
	items := make([]backupItem, 0, len(objs))
	for _, obj := range objs {
		if obj.IsDir || !strings.HasPrefix(obj.Key, Prefix) || !strings.HasSuffix(obj.Key, ".zip") {
			continue
		}
		items = append(items, backupItem{key: obj.Key, mod: obj.ModTime})
	}
	sort.Slice(items, func(i, j int) bool {
		if !items[i].mod.Equal(items[j].mod) {
			return items[i].mod.After(items[j].mod)
		}
		return items[i].key > items[j].key
	})
	for i := keep; i < len(items); i++ {
		if err := fsys.Delete(items[i].key); err != nil {
			log.Printf("Backup: failed to prune %s: %v", items[i].key, err)
		}
	}
}
