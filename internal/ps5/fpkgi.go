package ps5

import (
	"context"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"ps3mgr/internal/fpkgi"
	"ps3mgr/internal/pkgicon"
)

// FPKGiPrefix is where the package server publishes the PS5 FPKGi content
// list and the files it links to.
const FPKGiPrefix = "/fpkgi/ps5/"

// FPKGiAliasPaths are other spellings of the PS5 list the package server
// accepts, including the panel's export route, so a panel URL pasted against
// port 8081 still resolves.
var FPKGiAliasPaths = []string{"/api/ps5/fpkgi", "/ps5/fpkgi"}

// fpkgiAlias reports whether path names the PS5 list through an alias, as
// the bare path, with .json, or as a directory holding ps5.json.
func fpkgiAlias(path string) bool {
	for _, alias := range FPKGiAliasPaths {
		switch path {
		case alias, alias + ".json", alias + "/", alias + "/ps5.json":
			return true
		}
	}
	return false
}

var (
	contentIDPattern = regexp.MustCompile(`(?i)([A-Z]{2})[0-9]{4}-(?:PPSA|CUSA)[0-9]{5}_00-[A-Z0-9]{16}`)
	pkgVersionRegexp = regexp.MustCompile(`(?i)[._ -]V([0-9]{1,2})[._]?([0-9]{2})(?:[^0-9]|$)`)
	coverExtensions  = []string{".png", ".jpg", ".jpeg"}
)

// Advertiser reports the LAN base URL the console downloads from, or why none
// is usable.
type Advertiser func() (string, error)

// FPKGiItems lists the installable .pkg files below the PS5 library. FPKGi
// installs packages only, so ShadowMountPlus folders and images are not part
// of the list. Covers come from same-name artwork or the embedded icon0.
func (s *Service) FPKGiItems(ctx context.Context, advertise Advertiser) ([]fpkgi.Item, error) {
	base, err := advertise()
	if err != nil {
		return nil, err
	}
	root := s.GameDir
	items := make([]fpkgi.Item, 0)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.IsDir() {
			if path != root && strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") || !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(entry.Name()), ".pkg") {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		items = append(items, pkgItem(ctx, base, root, relative, info.Size()))
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan PS5 packages %q: %w", root, err)
	}
	sort.Slice(items, func(i, j int) bool { return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name) })
	return items, nil
}

func pkgItem(ctx context.Context, base, root, relative string, size int64) fpkgi.Item {
	meta := packageMetadata(ctx, root, relative, size)
	filename := filepath.Base(relative)
	meta.ID = fallbackString(meta.ID, titleID(filename))
	if meta.Title == "" {
		name := contentIDPattern.ReplaceAllString(filename, "")
		meta.Title = titleFromFilename(strings.ReplaceAll(name, "_", " "), meta.ID)
	}
	item := fpkgi.Item{URL: base + fpkgiURL("pkg", relative), TitleID: fallbackString(meta.ID, "UNKNOWN"), Name: meta.Title, Version: meta.Version, Size: size}
	if meta.ContentID != "" {
		item.Region = strings.ToUpper(meta.ContentID[:2])
	}
	if avatar := imageAvatarURL(ctx, root, relative); avatar != "" {
		item.CoverURL = base + avatar
	}
	return item
}

func packageMetadata(ctx context.Context, root, relative string, size int64) paramMetadata {
	filename := filepath.Base(relative)
	meta := paramMetadata{}
	contentID := contentIDPattern.FindString(filename)
	path, err := resolveLibraryFile(root, relative, []string{".pkg"})
	if err == nil {
		if file, err := os.Open(path); err == nil {
			defer file.Close()
			if data, err := pkgicon.PS5Param(ctx, file, size); err == nil {
				meta, _ = parseParam(data)
			}
			if contentID == "" && !contentIDPattern.MatchString(meta.ContentID) {
				header := make([]byte, 0x1000)
				n, _ := file.ReadAt(header, 0)
				contentID = string(contentIDPattern.Find(header[:n]))
			}
		}
	}
	meta.ContentID = fallbackString(contentIDPattern.FindString(meta.ContentID), contentID)
	meta.ID = fallbackString(meta.ID, titleID(meta.ContentID))
	if meta.Version == "" {
		if match := pkgVersionRegexp.FindStringSubmatch(filename); len(match) == 3 {
			meta.Version = fmt.Sprintf("%02s.%s", match[1], match[2])
		}
	}
	return meta
}

func imageAvatarURL(ctx context.Context, root, relative string) string {
	return avatarURL(ctx, root, relative, true)
}

func avatarURL(ctx context.Context, root, relative string, validateIcon bool) string {
	stem := strings.TrimSuffix(relative, filepath.Ext(relative))
	for _, ext := range coverExtensions {
		for _, candidate := range []string{stem + ext, stem + strings.ToUpper(ext)} {
			info, err := os.Lstat(filepath.Join(root, candidate))
			if err != nil {
				continue
			}
			if info.Mode()&os.ModeSymlink != 0 {
				if _, err := resolveLibraryFile(root, candidate, coverExtensions); err != nil {
					continue
				}
			} else if !info.Mode().IsRegular() {
				continue
			}
			return fpkgiURL("covers", candidate)
		}
	}
	if !strings.EqualFold(filepath.Ext(relative), ".pkg") {
		return ""
	}
	path, err := resolveLibraryFile(root, relative, []string{".pkg"})
	if err != nil {
		return ""
	}
	file, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return ""
	}
	if validateIcon {
		if _, _, err := pkgicon.Find(ctx, file, info.Size()); err != nil {
			return ""
		}
	} else if !pkgicon.HasIcon(ctx, file, info.Size()) {
		return ""
	}
	return fpkgiURL("icons", relative)
}

func fpkgiURL(kind, relative string) string {
	parts := strings.Split(filepath.ToSlash(relative), "/")
	for index := range parts {
		parts[index] = url.PathEscape(parts[index])
	}
	return FPKGiPrefix + kind + "/" + strings.Join(parts, "/")
}

// FPKGiHandler serves /fpkgi/ps5/ps5.json and the packages and covers it
// links to. Only .pkg and image files inside the PS5 library are reachable.
// The FPKGiAliasPaths forms serve the same list.
func (s *Service) FPKGiHandler(advertise Advertiser) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.EscapedPath(), FPKGiPrefix)
		if !strings.HasPrefix(r.URL.Path, FPKGiPrefix) {
			name = ""
			if fpkgiAlias(r.URL.Path) {
				name = "ps5.json"
			}
		}
		switch {
		case name == "ps5.json":
			items, err := s.FPKGiItems(r.Context(), advertise)
			if err != nil {
				http.Error(w, err.Error(), http.StatusServiceUnavailable)
				return
			}
			fpkgi.Write(w, r, items, "")
		default:
			kind, escaped, _ := strings.Cut(name, "/")
			s.serveLibraryFile(w, r, kind, escaped)
		}
	})
}

func (s *Service) serveLibraryFile(w http.ResponseWriter, r *http.Request, kind, escaped string) {
	var extensions []string
	switch kind {
	case "pkg", "icons":
		extensions = []string{".pkg"}
	case "covers":
		extensions = coverExtensions
	default:
		http.NotFound(w, r)
		return
	}
	relative, err := url.PathUnescape(escaped)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	path, err := resolveLibraryFile(s.GameDir, relative, extensions)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		http.Error(w, "file unavailable", http.StatusGone)
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		http.Error(w, "file unavailable", http.StatusGone)
		return
	}
	if kind == "icons" {
		icon, extension, err := pkgicon.Find(r.Context(), file, info.Size())
		if err != nil {
			http.NotFound(w, r)
			return
		}
		http.ServeContent(w, r, "icon0"+extension, info.ModTime(), icon)
		return
	}
	if kind == "pkg" {
		w.Header().Set("Content-Type", "application/octet-stream")
	}
	http.ServeContent(w, r, info.Name(), info.ModTime(), file)
}

// resolveLibraryFile maps a library-relative path onto a regular file inside root,
// rejecting traversal, symlink escapes, hidden entries, and other extensions.
func resolveLibraryFile(configuredRoot, relative string, extensions []string) (string, error) {
	relative = filepath.Clean(filepath.FromSlash(relative))
	if filepath.IsAbs(relative) || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("invalid path")
	}
	for _, part := range strings.Split(relative, string(filepath.Separator)) {
		if strings.HasPrefix(part, ".") {
			return "", fmt.Errorf("invalid path")
		}
	}
	allowed := false
	for _, extension := range extensions {
		allowed = allowed || strings.EqualFold(filepath.Ext(relative), extension)
	}
	if !allowed {
		return "", fmt.Errorf("invalid path")
	}
	root, err := filepath.Abs(configuredRoot)
	if err != nil {
		return "", err
	}
	if root, err = filepath.EvalSymlinks(root); err != nil {
		return "", err
	}
	path, err := filepath.EvalSymlinks(filepath.Join(root, relative))
	if err != nil {
		return "", err
	}
	within, err := filepath.Rel(root, path)
	if err != nil || within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("outside the PS5 library")
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("file unavailable")
	}
	return path, nil
}

func fallbackString(value, fallback string) string {
	if value != "" {
		return value
	}
	return fallback
}
