package cache

import (
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/filesystem"
)

func newTestCache(t *testing.T) *ImageCache {
	t.Helper()
	fsys, err := filesystem.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c := NewImageCacheWithFilesystem(fsys)
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestLocalPathAndExists(t *testing.T) {
	c := newTestCache(t)
	if got := c.LocalPath("https://image.tmdb.org/t/p/w342/abc.jpg"); got != "cache/images/w342/abc.jpg" {
		t.Errorf("LocalPath = %q", got)
	}
	for _, bad := range []string{"not-a-tmdb-url", "https://image.tmdb.org/t/p/", "https://image.tmdb.org/t/p/../../etc/passwd"} {
		if got := c.LocalPath(bad); got != "" {
			t.Errorf("LocalPath(%q) = %q, want empty", bad, got)
		}
	}
	if c.Exists("not-a-tmdb-url") {
		t.Error("Exists should be false for invalid URL")
	}
	if c.Exists("https://image.tmdb.org/t/p/w342/missing.jpg") {
		t.Error("Exists should be false for missing file")
	}
}

func TestEnsureDownloadsAndCachesInPocketBaseFilesystem(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "missing.jpg") {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte("image-bytes"))
	}))
	defer srv.Close()

	c := newTestCache(t)
	u := srv.URL + "/t/p/w342/poster.jpg"
	if got, err := c.Ensure(u); err != nil || got != "/static/cache/images/w342/poster.jpg" {
		t.Fatalf("Ensure = %q, %v", got, err)
	}
	if !c.Exists(u) {
		t.Error("image should exist after Ensure")
	}
	if ok, _ := c.fsys.Exists("cache/images/w342/poster.jpg"); !ok {
		t.Error("image should exist in PocketBase filesystem storage")
	}
	// Second call uses the cached file.
	if got, err := c.Ensure(u); err != nil || got != "/static/cache/images/w342/poster.jpg" {
		t.Errorf("Ensure cached = %q, %v", got, err)
	}
	if got, err := c.Ensure(""); err != nil || got != "" {
		t.Errorf("Ensure empty = %q, %v", got, err)
	}
	if got, err := c.Ensure("invalid"); err != nil || got != "invalid" {
		t.Errorf("Ensure invalid = %q, %v", got, err)
	}
	if _, err := c.Ensure(srv.URL + "/t/p/w342/missing.jpg"); err == nil {
		t.Error("expected error for 404")
	}
	if _, err := c.Ensure("http://127.0.0.1:1/t/p/w342/conn.jpg"); err == nil {
		t.Error("expected HTTP get error")
	}
	if n := c.CacheAll([]string{u, srv.URL + "/t/p/w342/other.jpg", "", "invalid"}); n != 1 {
		t.Errorf("CacheAll cached %d, want 1", n)
	}
	// CacheAll logs/skips download errors.
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer bad.Close()
	if n := c.CacheAll([]string{bad.URL + "/t/p/w342/miss.jpg"}); n != 0 {
		t.Errorf("CacheAll cached %d, want 0", n)
	}
}

func TestHandlerServesFromPocketBaseFilesystem(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/t/p/w342/poster.jpg", "/t/p/w342/ondemand.jpg":
			w.Write([]byte("image-bytes"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c := newTestCache(t)
	c.imageBase = srv.URL + "/t/p/"
	if _, err := c.Ensure(srv.URL + "/t/p/w342/poster.jpg"); err != nil {
		t.Fatal(err)
	}
	h := c.Handler()

	req := httptest.NewRequest("GET", "/static/cache/images/w342/poster.jpg", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || w.Body.String() != "image-bytes" {
		t.Errorf("handler status=%d body=%q", w.Code, w.Body.String())
	}

	// Cache miss is fetched on demand into PocketBase filesystem.
	req = httptest.NewRequest("GET", "/static/cache/images/w342/ondemand.jpg", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || w.Body.String() != "image-bytes" || !c.Exists("https://image.tmdb.org/t/p/w342/ondemand.jpg") {
		t.Errorf("on-demand status=%d body=%q", w.Code, w.Body.String())
	}

	for _, p := range []string{
		"/static/cache/images/",
		"/static/cache/images/../secret",
		"/static/cache/images/missing.jpg",
	} {
		req = httptest.NewRequest("GET", p, nil)
		w = httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != 404 {
			t.Errorf("handler %q status = %d, want 404", p, w.Code)
		}
	}

	// Nil cache handler returns 404.
	var nilCache *ImageCache
	req = httptest.NewRequest("GET", "/static/cache/images/x.jpg", nil)
	w = httptest.NewRecorder()
	nilCache.Handler().ServeHTTP(w, req)
	if w.Code != 404 {
		t.Errorf("nil cache handler status = %d", w.Code)
	}
}

func TestNewImageCacheWithPocketBaseApp(t *testing.T) {
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: t.TempDir(), HideStartBanner: true})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	defer app.ClearBootstrap()

	c, err := NewImageCache(app)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("pb-image"))
	}))
	defer srv.Close()
	u := srv.URL + "/t/p/w185/avatar.jpg"
	got, err := c.Ensure(u)
	if err != nil || got != "/static/cache/images/w185/avatar.jpg" {
		t.Fatalf("Ensure = %q, %v", got, err)
	}
	if _, err := os.Stat(app.DataDir() + "/storage/cache/images/w185/avatar.jpg"); err != nil {
		t.Errorf("expected cached file in PocketBase storage/: %v", err)
	}
}

func TestImportLegacyDir(t *testing.T) {
	var nilCache *ImageCache
	if _, err := nilCache.ImportLegacyDir("x"); err == nil {
		t.Error("expected error for nil cache")
	}
	c := newTestCache(t)
	if n, err := c.ImportLegacyDir(""); err != nil || n != 0 {
		t.Errorf("empty dir = %d, %v", n, err)
	}
	if n, err := c.ImportLegacyDir(t.TempDir() + "/missing"); err != nil || n != 0 {
		t.Errorf("missing dir = %d, %v", n, err)
	}
	if _, err := c.ImportLegacyDir("bad\x00path"); err == nil {
		t.Error("expected stat error for invalid path")
	}
	filePath := t.TempDir() + "/file"
	if err := os.WriteFile(filePath, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if n, err := c.ImportLegacyDir(filePath); err != nil || n != 0 {
		t.Errorf("file path = %d, %v", n, err)
	}

	legacy := t.TempDir()
	if err := os.MkdirAll(legacy+"/w342", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(legacy+"/w342/poster.jpg", []byte("legacy-image"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("poster.jpg", legacy+"/w342/link.jpg"); err != nil {
		t.Fatal(err)
	}
	// Oversized file is skipped.
	f, err := os.Create(legacy + "/w342/huge.jpg")
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(10<<20 + 1); err != nil {
		t.Fatal(err)
	}
	f.Close()

	n, err := c.ImportLegacyDir(legacy)
	if err != nil || n != 1 {
		t.Fatalf("ImportLegacyDir = %d, %v", n, err)
	}
	if !c.Exists("https://image.tmdb.org/t/p/w342/poster.jpg") {
		t.Error("legacy image not imported into PocketBase filesystem")
	}
	if c.Exists("https://image.tmdb.org/t/p/w342/huge.jpg") || c.Exists("https://image.tmdb.org/t/p/w342/link.jpg") {
		t.Error("oversized/symlink files should be skipped")
	}
	// Imported file is removed; skipped files remain.
	if _, err := os.Stat(legacy + "/w342/poster.jpg"); !os.IsNotExist(err) {
		t.Errorf("imported legacy file should be removed, stat err = %v", err)
	}
	if _, err := os.Stat(legacy + "/w342/huge.jpg"); err != nil {
		t.Errorf("skipped oversized file should remain: %v", err)
	}
	// Second run is idempotent.
	if n, err := c.ImportLegacyDir(legacy); err != nil || n != 0 {
		t.Errorf("second import = %d, %v", n, err)
	}

	// A directory with only importable files is removed completely.
	cleanLegacy := t.TempDir()
	if err := os.MkdirAll(cleanLegacy+"/w185", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cleanLegacy+"/w185/avatar.jpg", []byte("avatar"), 0644); err != nil {
		t.Fatal(err)
	}
	if n, err := c.ImportLegacyDir(cleanLegacy); err != nil || n != 1 {
		t.Fatalf("clean import = %d, %v", n, err)
	}
	if _, err := os.Stat(cleanLegacy); !os.IsNotExist(err) {
		t.Errorf("empty legacy dir should be removed, stat err = %v", err)
	}

	// Files already present in PocketBase storage are not re-imported but are
	// removed from the legacy directory.
	alreadyLegacy := t.TempDir()
	if err := os.MkdirAll(alreadyLegacy+"/w185", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(alreadyLegacy+"/w185/avatar.jpg", []byte("avatar"), 0644); err != nil {
		t.Fatal(err)
	}
	if n, err := c.ImportLegacyDir(alreadyLegacy); err != nil || n != 0 {
		t.Errorf("already-present import = %d, %v", n, err)
	}
	if _, err := os.Stat(alreadyLegacy); !os.IsNotExist(err) {
		t.Errorf("already-present legacy dir should be removed, stat err = %v", err)
	}

	// Upload failures leave the file in place for a later retry.
	failedLegacy := t.TempDir()
	if err := os.WriteFile(failedLegacy+"/retry.jpg", []byte("retry"), 0644); err != nil {
		t.Fatal(err)
	}
	closed := newTestCache(t)
	closed.Close()
	if n, err := closed.ImportLegacyDir(failedLegacy); err != nil || n != 0 {
		t.Errorf("closed filesystem import = %d, %v", n, err)
	}
	if _, err := os.Stat(failedLegacy + "/retry.jpg"); err != nil {
		t.Errorf("failed upload should keep legacy file: %v", err)
	}

	if os.Geteuid() != 0 {
		// Unreadable file and unreadable directory branches.
		legacy2 := t.TempDir()
		if err := os.WriteFile(legacy2+"/secret.jpg", []byte("x"), 0000); err != nil {
			t.Fatal(err)
		}
		if n, err := c.ImportLegacyDir(legacy2); err != nil || n != 0 {
			t.Errorf("unreadable file import = %d, %v", n, err)
		}
		os.Chmod(legacy2+"/secret.jpg", 0644)

		legacy3 := t.TempDir()
		if err := os.MkdirAll(legacy3+"/blocked", 0000); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(legacy3+"/blocked", 0755)
		if _, err := c.ImportLegacyDir(legacy3); err == nil {
			t.Error("expected walk error for unreadable directory")
		}

		// Removal failure is logged and does not abort the import.
		roLegacy := t.TempDir()
		if err := os.MkdirAll(roLegacy+"/ro", 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(roLegacy+"/ro/img.jpg", []byte("img"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(roLegacy+"/ro", 0555); err != nil {
			t.Fatal(err)
		}
		defer os.Chmod(roLegacy+"/ro", 0755)
		if n, err := c.ImportLegacyDir(roLegacy); err != nil || n != 1 {
			t.Errorf("read-only dir import = %d, %v", n, err)
		}
		if _, err := os.Stat(roLegacy + "/ro/img.jpg"); err != nil {
			t.Errorf("file should remain when removal fails: %v", err)
		}
	}
}

func TestImportLocalStorageDir(t *testing.T) {
	var nilCache *ImageCache
	if _, err := nilCache.ImportLocalStorageDir("x"); err == nil {
		t.Error("expected error for nil cache")
	}
	c := newTestCache(t)
	if n, err := c.ImportLocalStorageDir(""); err != nil || n != 0 {
		t.Errorf("empty dir = %d, %v", n, err)
	}
	if n, err := c.ImportLocalStorageDir(t.TempDir() + "/missing"); err != nil || n != 0 {
		t.Errorf("missing dir = %d, %v", n, err)
	}
	filePath := t.TempDir() + "/file"
	if err := os.WriteFile(filePath, []byte("x"), 0644); err != nil {
		t.Fatal(err)
	}
	if n, err := c.ImportLocalStorageDir(filePath); err != nil || n != 0 {
		t.Errorf("file path = %d, %v", n, err)
	}

	src := t.TempDir()
	if err := os.MkdirAll(src+"/w342", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src+"/w342/poster.jpg", []byte("local-image"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src+"/w342/poster.jpg.attrs", []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	// Orphan attrs are skipped; symlinks are skipped.
	if err := os.WriteFile(src+"/w342/orphan.jpg.attrs", []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("poster.jpg", src+"/w342/link.jpg"); err != nil {
		t.Fatal(err)
	}
	n, err := c.ImportLocalStorageDir(src)
	if err != nil || n != 1 {
		t.Fatalf("ImportLocalStorageDir = %d, %v", n, err)
	}
	if !c.Exists("https://image.tmdb.org/t/p/w342/poster.jpg") {
		t.Error("local storage image not migrated")
	}
	if _, err := os.Stat(src + "/w342/poster.jpg"); !os.IsNotExist(err) {
		t.Errorf("migrated local file should be removed: %v", err)
	}
	if _, err := os.Stat(src + "/w342/poster.jpg.attrs"); !os.IsNotExist(err) {
		t.Errorf("migrated local attrs should be removed: %v", err)
	}
	// Already migrated keys are removed locally without re-uploading.
	src2 := t.TempDir()
	if err := os.MkdirAll(src2+"/w342", 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src2+"/w342/poster.jpg", []byte("local-image"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(src2+"/w342/poster.jpg.attrs", []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	if n, err := c.ImportLocalStorageDir(src2); err != nil || n != 0 {
		t.Errorf("existing import = %d, %v", n, err)
	}
	if _, err := os.Stat(src2); !os.IsNotExist(err) {
		t.Errorf("empty local storage dir should be removed: %v", err)
	}

	// Failed upload leaves the local file and attrs for retry.
	failed := t.TempDir()
	if err := os.WriteFile(failed+"/retry.jpg", []byte("retry"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(failed+"/retry.jpg.attrs", []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
	closed := newTestCache(t)
	closed.Close()
	if n, err := closed.ImportLocalStorageDir(failed); err != nil || n != 0 {
		t.Errorf("closed filesystem migration = %d, %v", n, err)
	}
	if _, err := os.Stat(failed + "/retry.jpg"); err != nil {
		t.Errorf("failed migration should keep local file: %v", err)
	}
}

func TestImageCacheErrorsAndClose(t *testing.T) {
	if _, err := NewImageCache(nil); err == nil {
		t.Error("expected error for nil app")
	}
	var nilCache *ImageCache
	if err := nilCache.Close(); err != nil {
		t.Errorf("nil Close = %v", err)
	}
	if nilCache.Exists("https://image.tmdb.org/t/p/w342/a.jpg") {
		t.Error("nil cache Exists should be false")
	}
	empty := &ImageCache{prefix: cachePrefix}
	if err := empty.Close(); err != nil {
		t.Errorf("empty Close = %v", err)
	}
	if got, err := empty.Ensure("https://image.tmdb.org/t/p/w342/a.jpg"); err == nil || got == "" {
		t.Errorf("Ensure with nil fsys = %q, %v", got, err)
	}
	if n := empty.CacheAll([]string{"https://image.tmdb.org/t/p/w342/a.jpg"}); n != 0 {
		t.Errorf("CacheAll with nil fsys = %d", n)
	}

	// Closed filesystem upload error branch.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte("img"))
	}))
	defer srv.Close()
	c := newTestCache(t)
	c.Close()
	if _, err := c.Ensure(srv.URL + "/t/p/w342/a.jpg"); err == nil {
		t.Error("expected error with closed filesystem")
	}
	if _, err := nilCache.Ensure("https://image.tmdb.org/t/p/w342/a.jpg"); err == nil {
		t.Error("expected error for nil cache")
	}
	if n := nilCache.CacheAll([]string{"https://image.tmdb.org/t/p/w342/a.jpg"}); n != 0 {
		t.Errorf("nil CacheAll = %d", n)
	}
	// Serve non-notfound error branch using a closed filesystem.
	req := httptest.NewRequest("GET", "/static/cache/images/w342/a.jpg", nil)
	w := httptest.NewRecorder()
	c.Handler().ServeHTTP(w, req)
	if w.Code != 404 {
		t.Errorf("closed filesystem handler status = %d", w.Code)
	}
}
