package web

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"ps3mgr/internal/app"
	"ps3mgr/internal/config"
	"ps3mgr/internal/domain"
)

func TestPS5StandaloneImageCard(t *testing.T) {
	// MkPFS 1.1.0 and makefs images of a synthetic param.json and a 1x1 PNG.
	for _, name := range []string{"sample.ffpfsc", "sample.exfat", "sample.ffpkg", "sample.ffpfs", "wrapped.ffpfs"} {
		t.Run(name, func(t *testing.T) {
			ext := filepath.Ext(name)
			f, err := os.Open("testdata/" + name + ".gz")
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			gz, err := gzip.NewReader(f)
			if err != nil {
				t.Fatal(err)
			}
			defer gz.Close()
			data, err := io.ReadAll(gz)
			if err != nil {
				t.Fatal(err)
			}
			root := t.TempDir()
			stem := filepath.Join(root, "Renamed PPSA99999")
			if err := os.WriteFile(stem+ext, data, 0600); err != nil {
				t.Fatal(err)
			}
			app := app.New(config.Config{PS5GameDir: root})
			defer app.Close(context.Background())
			handler := New(app).Handler()
			get := func(url string) []byte {
				t.Helper()
				w := httptest.NewRecorder()
				handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, url, nil))
				if w.Code != 200 {
					t.Fatalf("%s: %d", url, w.Code)
				}
				return w.Body.Bytes()
			}
			check := func() {
				t.Helper()
				var games []domain.Game
				if err := json.Unmarshal(get("/api/ps5/games"), &games); err != nil {
					t.Fatal(err)
				}
				for _, game := range games {
					if game.Format != ext[1:] {
						continue
					}
					if game.ID != "PPSA01234" || game.Title != "Sample Game" || game.Version != "01.200" || game.Region != "EP" || game.Size != int64(len(data)) || game.IconURL != "/api/ps5/games/"+game.LibraryID+"/icon" {
						t.Fatalf("card = %+v", game)
					}
					if _, err := png.Decode(bytes.NewReader(get(game.IconURL))); err != nil {
						t.Fatal(err)
					}
					return
				}
				t.Fatal("missing image card")
			}
			check()
			if err := os.MkdirAll(filepath.Join(stem, "sce_sys"), 0755); err != nil {
				t.Fatal(err)
			}
			for name, value := range map[string]string{
				filepath.Join(stem, "sce_sys", "param.json"): `{"titleName":"Unrelated","titleId":"PPSA99999"}`,
				filepath.Join(stem, "sce_sys", "icon0.png"):  "folder",
				stem + ".png": "sidecar",
			} {
				if err := os.WriteFile(name, []byte(value), 0600); err != nil {
					t.Fatal(err)
				}
			}
			check()
			if err := os.Rename(stem, filepath.Join(root, ".hidden")); err != nil {
				t.Fatal(err)
			}
			check()
		})
	}
}

func TestPS5CachedGamesBeforeRefresh(t *testing.T) {
	root := t.TempDir()
	application := app.New(config.Config{PS5GameDir: root})
	defer application.Close(context.Background())
	handler := New(application).Handler()
	games := func(query string) []domain.Game {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api/ps5/games"+query, nil))
		var items []domain.Game
		if err := json.Unmarshal(w.Body.Bytes(), &items); w.Code != 200 || err != nil {
			t.Fatalf("library response %d: %s", w.Code, w.Body.String())
		}
		return items
	}
	for _, format := range []string{"exfat", "ffpfs"} {
		if err := os.WriteFile(filepath.Join(root, "Game PPSA12345."+format), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if cached := games("?cached=1"); len(cached) != 0 {
		t.Fatal("cache request triggered a scan")
	}
	fresh := games("")
	if len(fresh) != 2 || fresh[0].LibraryID == fresh[1].LibraryID {
		t.Fatalf("missing file choices: %+v", fresh)
	}
	if err := os.Rename(filepath.Join(root, "Game PPSA12345.exfat"), filepath.Join(root, "moved.bak")); err != nil {
		t.Fatal(err)
	}
	if len(games("?cached=1")) != 2 || len(games("")) != 1 || len(games("?cached=1")) != 1 {
		t.Fatal("cached list did not track the latest completed scan")
	}
}
