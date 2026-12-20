package ps5

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ps3mgr/internal/domain"
	"ps3mgr/internal/games"
)

func TestLibraryDiscoversShadowMountPlusFormatsAndFolderMetadata(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"Astro PPSA01325.ffpfsc", "Demon CUSA12345.exfat", "Other.FFPFS", "Package.ffpkg", "ignore.iso"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("image"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	folder := filepath.Join(root, "Folder Game")
	if err := os.MkdirAll(filepath.Join(folder, "sce_sys"), 0o755); err != nil {
		t.Fatal(err)
	}
	metadata := `{"titleId":"PPSA99999","localizedParameters":{"en-US":{"titleName":"Folder Title"}}}`
	if err := os.WriteFile(filepath.Join(folder, "sce_sys", "param.json"), []byte(metadata), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "sce_sys", "icon0.png"), []byte("png"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "backports", "Ignored", "sce_sys"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "backports", "Ignored", "sce_sys", "param.json"), []byte(metadata), 0o644); err != nil {
		t.Fatal(err)
	}

	items, err := (Library{}).Scan(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 5 {
		t.Fatalf("got %d games, want 5: %+v", len(items), items)
	}
	byFormat := make(map[string]domain.Game)
	for _, game := range items {
		byFormat[game.Format] = game
	}
	for _, format := range []string{"ffpfsc", "exfat", "ffpfs", "ffpkg", "folder"} {
		if _, ok := byFormat[format]; !ok {
			t.Errorf("format %q was not discovered", format)
		}
	}
	if game := byFormat["folder"]; game.ID != "PPSA99999" || game.Title != "Folder Title" || game.IconURL == "" {
		t.Fatalf("folder metadata = %+v", game)
	}
}

func TestServiceUsesPS5PortDestinationAndQueueNamespace(t *testing.T) {
	service := NewService(t.TempDir(), "", "anonymous", "", 0, 1, time.Millisecond, time.Second, nil)
	defer service.Close(context.Background())
	if service.Scanner.Port != "2121" || service.FTP.Port != 2121 {
		t.Fatalf("PS5 FTP ports: scanner=%s service=%d", service.Scanner.Port, service.FTP.Port)
	}
	if service.RemoteDir != "/data/etaHEN/games" {
		t.Fatalf("remote destination = %q", service.RemoteDir)
	}
	if _, err := service.LocalGames(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Enqueue("127.0.0.1", []string{"missing"}, false); err == nil {
		t.Fatal("unknown game should not be queued")
	}
}

func TestServiceValidationCachingAndIconBoundaries(t *testing.T) {
	root := t.TempDir()
	folder := filepath.Join(root, "Game")
	if err := os.MkdirAll(filepath.Join(folder, "sce_sys"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "sce_sys", "param.json"), []byte(`{"titleId":"PPSA12345","titleName":"Game"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	icon := filepath.Join(folder, "sce_sys", "icon0.png")
	if err := os.WriteFile(icon, []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}

	service := NewService(root, "", "anonymous", "", 0, 1, time.Millisecond, time.Second, nil)
	defer service.Close(context.Background())
	items, err := service.LocalGames(context.Background(), "")
	if err != nil || len(items) != 1 {
		t.Fatalf("local games = %+v, %v", items, err)
	}
	publicID := games.PublicID(items[0])
	if got, ok := service.LocalIcon(publicID); !ok || got != icon {
		t.Fatalf("local icon = %q, %v", got, ok)
	}

	cached := service.CachedLocalGames()
	cached[0].Title = "mutated"
	if service.CachedLocalGames()[0].Title == "mutated" {
		t.Fatal("cached games exposed mutable internal state")
	}
	service.mu.Lock()
	service.local[0].IconPath = filepath.Join(t.TempDir(), "outside.png")
	service.mu.Unlock()
	if _, ok := service.LocalIcon(publicID); ok {
		t.Fatal("icon outside the configured library was served")
	}

	if _, err := service.Enqueue("127.0.0.1", nil, false); err == nil || !strings.Contains(err.Error(), "cannot be empty") {
		t.Fatalf("empty enqueue error = %v", err)
	}
	if _, err := service.Scan(context.Background(), "127.0.0.1/32", 257); err == nil || !strings.Contains(err.Error(), "workers") {
		t.Fatalf("worker validation error = %v", err)
	}
	if _, err := service.LocalGames(context.Background(), filepath.Join(root, "missing")); err == nil {
		t.Fatal("missing library unexpectedly scanned")
	}
}

func TestValidateIPRejectsPublicAndMalformedAddresses(t *testing.T) {
	for _, value := range []string{"", "not-an-ip", "8.8.8.8", "::1"} {
		if _, err := validateIP(value); err == nil {
			t.Errorf("validateIP(%q) unexpectedly succeeded", value)
		}
	}
	if got, err := validateIP(" 192.168.1.25 "); err != nil || got != "192.168.1.25" {
		t.Fatalf("private IP = %q, %v", got, err)
	}
}

func TestScanListsSymlinkedImages(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(t.TempDir(), "Linked PPSA01325.ffpfsc")
	if err := os.WriteFile(target, []byte("image"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(root, "Linked PPSA01325.ffpfsc")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}
	result, err := (Library{}).Scan(context.Background(), root)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 || result[0].Format != "ffpfsc" || result[0].Size != 5 {
		t.Fatalf("symlinked image not listed: %#v", result)
	}
}

func TestUnreadableImageNeverBorrowsFolderCard(t *testing.T) {
	for _, format := range []string{"ffpfsc", "exfat", "ffpfs", "ffpkg"} {
		t.Run(format, func(t *testing.T) {
			root, source := conversionFolder(t)
			for path, data := range map[string]string{
				source + "." + format:                         "PFSC" + strings.Repeat("\x00", 64),
				filepath.Join(source, "sce_sys", "icon0.png"): "unrelated cover",
			} {
				if err := os.WriteFile(path, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			games, err := (Library{}).Scan(context.Background(), root)
			if err != nil {
				t.Fatal(err)
			}
			for _, game := range games {
				if game.Format == format {
					if game.Title != filepath.Base(source) || game.ID != "" || game.IconURL != "" {
						t.Fatalf("unexpected folder data: %+v", game)
					}
					return
				}
			}
			t.Fatal("missing image")
		})
	}
}
