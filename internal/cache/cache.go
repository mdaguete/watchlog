package cache

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
)

const cachePrefix = "cache/images"

// ImageCache manages a TMDB image cache stored in PocketBase's filesystem
// (local <datadir>/storage or S3 when configured in PocketBase settings).
type ImageCache struct {
	fsys       *filesystem.System
	prefix     string
	imageBase  string
	httpClient *http.Client
}

// NewImageCache creates a cache backed by PocketBase's app.NewFilesystem().
func NewImageCache(app core.App) (*ImageCache, error) {
	if app == nil {
		return nil, errors.New("PocketBase app is nil")
	}
	fsys, err := app.NewFilesystem()
	if err != nil {
		return nil, fmt.Errorf("create PocketBase filesystem: %w", err)
	}
	return NewImageCacheWithFilesystem(fsys), nil
}

// NewImageCacheWithFilesystem wraps an existing PocketBase filesystem instance.
func NewImageCacheWithFilesystem(fsys *filesystem.System) *ImageCache {
	return &ImageCache{
		fsys:       fsys,
		prefix:     cachePrefix,
		imageBase:  "https://image.tmdb.org/t/p/",
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

// Close releases the underlying PocketBase filesystem resources.
func (c *ImageCache) Close() error {
	if c == nil || c.fsys == nil {
		return nil
	}
	return c.fsys.Close()
}

// LocalPath returns the storage key inside PocketBase's filesystem for a TMDB
// image URL.
//
// Input:  https://image.tmdb.org/t/p/w342/abc123.jpg
// Output: cache/images/w342/abc123.jpg
func (c *ImageCache) LocalPath(tmdbURL string) string {
	if c == nil {
		return ""
	}
	// Extract size and filename from URL
	// Format: https://image.tmdb.org/t/p/{size}/{path}
	parts := strings.Split(tmdbURL, "/t/p/")
	if len(parts) != 2 || parts[1] == "" {
		return ""
	}
	for _, seg := range strings.Split(parts[1], "/") {
		if seg == "" || seg == "." || seg == ".." {
			return ""
		}
	}
	rel := path.Clean("/" + parts[1])
	rel = strings.TrimPrefix(rel, "/")
	return c.prefix + "/" + rel
}

// Exists checks if an image is already cached in PocketBase filesystem.
func (c *ImageCache) Exists(tmdbURL string) bool {
	key := c.LocalPath(tmdbURL)
	if key == "" || c == nil || c.fsys == nil {
		return false
	}
	ok, err := c.fsys.Exists(key)
	return err == nil && ok
}

// Ensure downloads an image into PocketBase filesystem if not already cached.
// Returns the local serve path.
func (c *ImageCache) Ensure(tmdbURL string) (string, error) {
	if tmdbURL == "" {
		return "", nil
	}
	if c == nil {
		return tmdbURL, errors.New("PocketBase filesystem is nil")
	}
	key := c.LocalPath(tmdbURL)
	if key == "" {
		return tmdbURL, nil // can't parse, return original
	}
	if c.fsys == nil {
		return tmdbURL, errors.New("PocketBase filesystem is nil")
	}

	// Already cached?
	if ok, err := c.fsys.Exists(key); err == nil && ok {
		return c.servePath(key), nil
	}

	data, err := c.download(tmdbURL)
	if err != nil {
		return tmdbURL, err // fallback to remote URL on error
	}
	if err := c.fsys.Upload(data, key); err != nil {
		return tmdbURL, err
	}
	return c.servePath(key), nil
}

// servePath converts a storage key to the URL path served by Handler.
func (c *ImageCache) servePath(key string) string {
	rel := strings.TrimPrefix(key, c.prefix+"/")
	return "/static/cache/images/" + rel
}

// download fetches an image from TMDB and returns its bytes (max 10MB).
func (c *ImageCache) download(url string) ([]byte, error) {
	resp, err := c.httpClient.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d for %s", resp.StatusCode, url)
	}
	return io.ReadAll(io.LimitReader(resp.Body, 10<<20))
}

// Handler serves cached images from PocketBase filesystem under
// /static/cache/images/.
func (c *ImageCache) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c == nil || c.fsys == nil {
			http.NotFound(w, r)
			return
		}
		rel := strings.TrimPrefix(r.URL.Path, "/static/cache/images/")
		rel = path.Clean("/" + rel)
		rel = strings.TrimPrefix(rel, "/")
		if rel == "" || rel == "." || strings.HasPrefix(rel, "../") || rel == ".." {
			http.NotFound(w, r)
			return
		}
		key := c.prefix + "/" + rel
		if err := c.fsys.Serve(w, r, key, path.Base(key)); err != nil {
			if errors.Is(err, filesystem.ErrNotFound) {
				// Cache miss: fetch on demand from TMDB into PocketBase storage.
				if _, ensureErr := c.Ensure(c.imageBase + rel); ensureErr == nil {
					if err2 := c.fsys.Serve(w, r, key, path.Base(key)); err2 == nil {
						return
					}
				}
				http.NotFound(w, r)
				return
			}
			log.Printf("Cache: serve %s: %v", key, err)
			http.NotFound(w, r)
		}
	})
}

// CacheAll downloads all uncached images from a list of URLs.
// Used during TMDB refresh to pre-cache all posters.
func (c *ImageCache) CacheAll(urls []string) int {
	cached := 0
	for _, url := range urls {
		if c == nil || url == "" || c.LocalPath(url) == "" || c.Exists(url) {
			continue
		}
		if _, err := c.Ensure(url); err != nil {
			log.Printf("Cache: failed to download %s: %v", url, err)
			continue
		}
		cached++
	}
	return cached
}

// ImportLegacyDir copies images from the legacy local disk cache directory
// (<datadir>/cache/images) into PocketBase's filesystem. Existing files in
// PocketBase storage are skipped, so the import is idempotent and safe on every
// startup.
//
// Files that were imported or already exist in PocketBase storage are removed
// from the legacy directory, and empty legacy directories are pruned. Failed,
// unreadable, oversized or non-regular files are left in place so they can be
// inspected or retried on the next startup.
func (c *ImageCache) ImportLegacyDir(dir string) (int, error) {
	return c.importDir(dir, false)
}

// ImportLocalStorageDir migrates cached images from a local PocketBase storage
// cache directory (<datadir>/storage/cache/images) into the current filesystem
// (for example S3 after enabling S3 storage). PocketBase .attrs sidecar files
// are skipped and removed together with their imported image. Existing keys are
// skipped; imported files and empty directories are removed from the local
// directory. Failed files remain for a later retry.
func (c *ImageCache) ImportLocalStorageDir(dir string) (int, error) {
	return c.importDir(dir, true)
}

func (c *ImageCache) importDir(dir string, skipAttrs bool) (int, error) {
	if c == nil || c.fsys == nil {
		return 0, errors.New("PocketBase filesystem is nil")
	}
	if strings.TrimSpace(dir) == "" {
		return 0, nil
	}
	info, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if !info.IsDir() {
		return 0, nil
	}

	imported := 0
	var removeFiles []string
	walkErr := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		if skipAttrs && strings.HasSuffix(d.Name(), ".attrs") {
			return nil
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		key := c.prefix + "/" + rel
		if ok, err := c.fsys.Exists(key); err == nil && ok {
			removeFiles = append(removeFiles, p)
			return nil
		}
		if fi, err := d.Info(); err == nil && fi.Size() > 10<<20 {
			log.Printf("Cache: skip legacy file %s: too large", p)
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			log.Printf("Cache: skip legacy file %s: %v", p, err)
			return nil
		}
		if err := c.fsys.Upload(data, key); err != nil {
			log.Printf("Cache: failed to import legacy file %s: %v", p, err)
			return nil
		}
		imported++
		removeFiles = append(removeFiles, p)
		return nil
	})
	for _, p := range removeFiles {
		if err := os.Remove(p); err != nil {
			log.Printf("Cache: failed to remove legacy file %s: %v", p, err)
		}
		if skipAttrs {
			if err := os.Remove(p + ".attrs"); err != nil && !errors.Is(err, os.ErrNotExist) {
				log.Printf("Cache: failed to remove legacy attrs %s: %v", p+".attrs", err)
			}
		}
	}
	pruneEmptyDirs(dir)
	if walkErr != nil {
		return imported, walkErr
	}
	return imported, nil
}

// pruneEmptyDirs removes empty directories under root, including root itself,
// walking bottom-up so nested empty directories are pruned too.
func pruneEmptyDirs(root string) {
	var dirs []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			dirs = append(dirs, p)
		}
		return nil
	})
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Remove(dirs[i])
	}
}
