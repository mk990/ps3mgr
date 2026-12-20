package ps4

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"ps3mgr/internal/domain"
	ps3ftp "ps3mgr/internal/ftp"
)

func testHTTPPull(t *testing.T, handle http.HandlerFunc) *httpPull {
	t.Helper()
	server := httptest.NewServer(handle)
	t.Cleanup(server.Close)
	return newHTTPPull(server.Listener.Addr().(*net.TCPAddr).Port, time.Second)
}

func TestHTTPPullListsAndDownloadsAllPackageTypes(t *testing.T) {
	catalog := "rpi-ps4-packages-v1\n" +
		"CUSA00001\tbase\t/CUSA00001\n" +
		"CUSA00001\tpatch\t/CUSA00001/patch/other.pkg\n" +
		"CUSA00001\tdlc\t/CUSA00001/dlc/SECOND\n" +
		"CUSA00001\tpatch\t/CUSA00001/patch/patch.pkg\n" +
		"CUSA00001\tdlc\t/CUSA00001/dlc/FIRST\nend\n"
	payload := map[string]string{
		"/CUSA00001":                 "base",
		"/CUSA00001/patch/patch.pkg": "primary update",
		"/CUSA00001/patch/other.pkg": "second update",
		"/CUSA00001/dlc/FIRST":       "first add-on",
		"/CUSA00001/dlc/SECOND":      "second add-on",
	}
	pull := testHTTPPull(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/packages" {
			fmt.Fprint(w, catalog)
		} else if body, ok := payload[r.URL.Path]; ok {
			w.Header().Set("ETag", `"current"`)
			fmt.Fprint(w, body)
		} else {
			http.NotFound(w, r)
		}
	})
	service := &Service{httpPull: pull}
	games, err := service.RemoteGames(context.Background(), "127.0.0.1")
	if err != nil || len(games) != 1 || games[0].ID != "CUSA00001" {
		t.Fatalf("discover: %v %v", games, err)
	}
	dir := t.TempDir()
	var downloaded []string
	if err := (pullDownloader{http: pull}).DownloadGame(context.Background(), "127.0.0.1", games[0], dir,
		func(p ps3ftp.Progress) {
			if p.Delta > 0 {
				downloaded = append(downloaded, p.File)
			}
		}); err != nil {
		t.Fatal(err)
	}
	want := []string{"CUSA00001.pkg", "CUSA00001.patch.pkg", "CUSA00001.patch01.pkg", "CUSA00001.DLC.pkg", "CUSA00001.DLC01.pkg"}
	if !reflect.DeepEqual(downloaded, want) {
		t.Fatalf("download order %v, want %v", downloaded, want)
	}
	assertPullFile(t, filepath.Join(dir, want[0]), "base")
	assertPullFile(t, filepath.Join(dir, want[1]), "primary update")
	assertPullFile(t, filepath.Join(dir, want[2]), "second update")
	assertPullFile(t, filepath.Join(dir, want[3]), "first add-on")
	assertPullFile(t, filepath.Join(dir, want[4]), "second add-on")
}

func TestHTTPPullResumesAndRejectsStaleBytes(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(fmt.Sprint("changed=", changed), func(t *testing.T) {
			pull := testHTTPPull(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Range") == "" {
					w.Header().Set("ETag", `"one"`)
					w.Header().Set("Content-Length", "10")
					fmt.Fprint(w, "hello")
					return
				}
				if r.Header.Get("Range") != "bytes=5-" || r.Header.Get("If-Range") != `"one"` {
					t.Errorf("wrong resume request: %v", r.Header)
					http.Error(w, "wrong range", http.StatusBadRequest)
					return
				}
				if changed {
					w.Header().Set("ETag", `"two"`)
					fmt.Fprint(w, "brand new!")
					return
				}
				w.Header().Set("ETag", `"one"`)
				w.Header().Set("Content-Length", "5")
				w.Header().Set("Content-Range", "bytes 5-9/10")
				w.WriteHeader(http.StatusPartialContent)
				fmt.Fprint(w, "world")
			})
			dest := filepath.Join(t.TempDir(), "test.pkg")
			var transferred int64
			if err := pull.download(context.Background(), "127.0.0.1", "/CUSA00001", dest,
				func(p ps3ftp.Progress) { transferred += p.Delta }); err != nil {
				t.Fatal(err)
			}
			want := "helloworld"
			if changed {
				want = "brand new!"
			}
			assertPullFile(t, dest, want)
			if transferred != int64(len(want)) {
				t.Fatalf("progress counted %d bytes, want %d", transferred, len(want))
			}
		})
	}
}

func TestHTTPPullQueueRetrySkipsVerifiedPackages(t *testing.T) {
	const (
		base    = "/CUSA00001"
		patch   = base + "/patch/patch.pkg"
		dlc     = base + "/dlc/ADDON"
		catalog = "rpi-ps4-packages-v1\nCUSA00001\tbase\t" + base +
			"\nCUSA00001\tpatch\t" + patch + "\nCUSA00001\tdlc\t" + dlc + "\nend\n"
	)
	var baseGets, patchGets, dlcGets atomic.Int32
	var dlcOnline, baseChanged atomic.Bool
	pull := testHTTPPull(t, func(w http.ResponseWriter, r *http.Request) {
		var tag, data string
		switch r.URL.Path {
		case "/api/packages":
			fmt.Fprint(w, catalog)
			return
		case base:
			if r.Method == http.MethodGet {
				baseGets.Add(1)
			}
			tag, data = `"base-v1"`, "base v1"
			if baseChanged.Load() {
				tag, data = `"base-v2"`, "base v2"
			}
		case patch:
			if r.Method == http.MethodGet {
				patchGets.Add(1)
			}
			tag, data = `"patch"`, "patch data"
		case dlc:
			if r.Method == http.MethodGet {
				dlcGets.Add(1)
			}
			if !dlcOnline.Load() {
				http.NotFound(w, r)
				return
			}
			tag, data = `"dlc"`, "dlc data"
		default:
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", tag)
		w.Header().Set("Content-Length", fmt.Sprint(len(data)))
		if r.Method == http.MethodGet {
			fmt.Fprint(w, data)
		}
	})
	ctx := context.Background()
	service := &Service{httpPull: pull}
	games, err := service.RemoteGames(ctx, "127.0.0.1")
	if err != nil || len(games) != 1 {
		t.Fatalf("discover: %v %v", games, err)
	}
	dir := t.TempDir()
	download := func() error {
		return (pullDownloader{http: pull}).DownloadGame(ctx, "127.0.0.1", games[0], dir, nil)
	}
	if err := download(); err == nil || dlcGets.Load() != 1 {
		t.Fatalf("expected permanent DLC error after one request, got %v after %d requests", err, dlcGets.Load())
	}
	dlcOnline.Store(true)
	if err := download(); err != nil {
		t.Fatal(err)
	}
	if baseGets.Load() != 1 || patchGets.Load() != 1 || dlcGets.Load() != 2 {
		t.Fatalf("unexpected downloads after retry: base=%d patch=%d dlc=%d", baseGets.Load(), patchGets.Load(), dlcGets.Load())
	}

	baseChanged.Store(true)
	localPatch := filepath.Join(dir, "CUSA00001.patch.pkg")
	if err := os.WriteFile(localPatch, []byte("local edit"), 0o644); err != nil {
		t.Fatal(err)
	}
	changedTime := time.Now().Add(-time.Hour)
	if err := os.Chtimes(localPatch, changedTime, changedTime); err != nil {
		t.Fatal(err)
	}
	if err := download(); err != nil {
		t.Fatal(err)
	}
	assertPullFile(t, filepath.Join(dir, "CUSA00001.pkg"), "base v2")
	assertPullFile(t, localPatch, "patch data")
	if baseGets.Load() != 2 || patchGets.Load() != 2 || dlcGets.Load() != 2 {
		t.Fatalf("unexpected downloads after changes: base=%d patch=%d dlc=%d", baseGets.Load(), patchGets.Load(), dlcGets.Load())
	}
}

func TestHTTPPullLeavesPartialFileAfterRetries(t *testing.T) {
	var requests atomic.Int32
	pull := testHTTPPull(t, func(w http.ResponseWriter, r *http.Request) {
		if requests.Add(1) != 1 {
			http.Error(w, "offline", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("ETag", `"source"`)
		w.Header().Set("Content-Length", "10")
		fmt.Fprint(w, "hello")
	})
	dest := filepath.Join(t.TempDir(), "test.pkg")
	if err := pull.download(context.Background(), "127.0.0.1", "/CUSA00001", dest, nil); err == nil || requests.Load() != pullAttempts {
		t.Fatalf("expected exhausted retry limit, got %v after %d requests", err, requests.Load())
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatalf("incomplete package exposed: %v", err)
	}
	assertPullFile(t, dest+".http.part", "hello")
}

func TestHTTPPullCatalogRejectsTraversalAndTruncation(t *testing.T) {
	for _, text := range []string{
		"rpi-ps4-packages-v1\nCUSA00001\tdlc\t/CUSA00001/dlc/..\nend\n",
		"rpi-ps4-packages-v1\nCUSA00001\tbase\t/CUSA00001\n",
	} {
		pull := testHTTPPull(t, func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, text) })
		if _, err := pull.catalog(context.Background(), "127.0.0.1"); err == nil {
			t.Fatalf("accepted invalid catalog %q", text)
		}
	}
}

func TestHTTPPullUnavailableReturnsHTTPError(t *testing.T) {
	pull := testHTTPPull(t, func(w http.ResponseWriter, r *http.Request) { http.NotFound(w, r) })
	service := &Service{httpPull: pull}
	_, err := service.RemoteGames(context.Background(), "127.0.0.1")
	if !errors.Is(err, errHTTPPullUnavailable) {
		t.Fatalf("expected HTTP catalog error, got %v", err)
	}
	game := domain.Game{ID: "CUSA00001", RemotePath: "/user/app/CUSA00001"}
	err = (pullDownloader{http: pull}).DownloadGame(context.Background(), "127.0.0.1", game, t.TempDir(), nil)
	if !errors.Is(err, errHTTPPullUnavailable) {
		t.Fatalf("expected HTTP download error, got %v", err)
	}
}

func assertPullFile(t *testing.T, filename, want string) {
	t.Helper()
	data, err := os.ReadFile(filename)
	if err != nil || string(data) != want {
		t.Fatalf("read %s: got %q, want %q, err %v", filename, data, want, err)
	}
}
