package ps5

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"ps3mgr/internal/domain"
)

var titleIDPattern = regexp.MustCompile(`(?i)(PPSA|CUSA)[-_ ]?(\d{5})`)

var imageFormats = map[string]string{
	".pkg":    "pkg",
	".ffpfsc": "ffpfsc",
	".exfat":  "exfat",
	".ffpkg":  "ffpkg",
	".ffpfs":  "ffpfs",
}

type Library struct{}

func (Library) Scan(ctx context.Context, root string) ([]domain.Game, error) {
	info, err := os.Stat(root)
	if err != nil {
		return nil, fmt.Errorf("PS5 game directory %q: %w", root, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("PS5 game directory is not a directory: %s", root)
	}
	result := make([]domain.Game, 0)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if path == root {
			return nil
		}
		if entry.IsDir() {
			if strings.EqualFold(entry.Name(), "backports") || strings.HasPrefix(entry.Name(), ".") {
				return filepath.SkipDir
			}
			paramPath := filepath.Join(path, "sce_sys", "param.json")
			if paramInfo, statErr := os.Stat(paramPath); statErr == nil && paramInfo.Mode().IsRegular() {
				game, gameErr := folderGame(ctx, path, paramPath)
				if gameErr != nil {
					return gameErr
				}
				result = append(result, game)
				return filepath.SkipDir
			}
			return nil
		}
		format, supported := imageFormats[strings.ToLower(filepath.Ext(entry.Name()))]
		if !supported {
			return nil
		}
		// os.Stat follows symlinks, so linked image files are listed too.
		fileInfo, err := os.Stat(path)
		if err != nil || !fileInfo.Mode().IsRegular() {
			return nil
		}
		id := titleID(entry.Name())
		title := titleFromFilename(entry.Name(), id)
		game := domain.Game{
			ID: id, Title: title, Format: format, LocalPath: path, Size: fileInfo.Size(),
			State: domain.StateNotInstalled,
		}
		result = append(result, game)
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("scan PS5 game directory %q: %w", root, err)
	}
	// A folder and every image built from it can share the same title ID.
	folders := make(map[string]domain.Game)
	for i := range result {
		game := &result[i]
		relative, err := filepath.Rel(root, game.LocalPath)
		if err != nil {
			return nil, err
		}
		key := sha256.Sum256([]byte(filepath.ToSlash(relative)))
		game.LibraryID = fmt.Sprintf("ps5-%x", key[:16])
		if game.Format == "folder" {
			if game.IconPath != "" {
				game.IconURL = "/api/ps5/games/" + game.LibraryID + "/icon"
			}
			folders[game.LocalPath] = *game
		}
	}
	for i := range result {
		game := &result[i]
		if game.Format == "folder" {
			continue
		}
		relative, err := filepath.Rel(root, game.LocalPath)
		if err != nil {
			return nil, err
		}
		var meta paramMetadata
		if game.Format == "pkg" {
			game.IconURL = avatarURL(ctx, root, relative, false)
			if source, ok := folders[strings.TrimSuffix(game.LocalPath, filepath.Ext(game.LocalPath))]; ok {
				game.Title, game.ID = source.Title, source.ID
				game.IconURL = fallbackString(game.IconURL, source.IconURL)
			}
			meta = packageMetadata(ctx, root, relative, game.Size)
		} else {
			if path, err := resolveLibraryFile(root, relative, []string{"." + game.Format}); err == nil {
				card := readImageCard(ctx, path, game.Format, false)
				meta = card.paramMetadata
				if card.hasIcon {
					game.IconURL = "/api/ps5/games/" + game.LibraryID + "/icon"
				}
			}
			if game.IconURL == "" {
				game.IconURL = imageAvatarURL(ctx, root, relative)
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		game.ID = fallbackString(meta.ID, fallbackString(titleID(meta.ContentID), game.ID))
		game.Title = fallbackString(meta.Title, game.Title)
		game.Version = meta.Version
		if id := contentIDPattern.FindString(meta.ContentID); id != "" {
			game.Region = strings.ToUpper(id[:2])
		}
	}
	sort.SliceStable(result, func(i, j int) bool { return strings.ToLower(result[i].Title) < strings.ToLower(result[j].Title) })
	return result, nil
}

func folderGame(ctx context.Context, directory, paramPath string) (domain.Game, error) {
	metadata, err := readParam(paramPath)
	if err != nil {
		return domain.Game{}, fmt.Errorf("read PS5 metadata %q: %w", paramPath, err)
	}
	id := metadata.ID
	if id == "" {
		id = titleID(filepath.Base(directory))
	}
	title := strings.TrimSpace(metadata.Title)
	if title == "" {
		title = filepath.Base(directory)
	}
	size, err := directorySize(ctx, directory)
	if err != nil {
		return domain.Game{}, fmt.Errorf("measure PS5 game %q: %w", title, err)
	}
	game := domain.Game{ID: id, Title: title, Format: "folder", LocalPath: directory, Size: size, State: domain.StateNotInstalled}
	for _, name := range []string{"icon0.png", "icon0.PNG"} {
		icon := filepath.Join(directory, "sce_sys", name)
		if info, iconErr := os.Lstat(icon); iconErr == nil && info.Mode().IsRegular() {
			game.IconPath = icon
			break
		}
	}
	return game, nil
}

type paramMetadata struct {
	ID        string
	Title     string
	ContentID string
	Version   string
}

func readParam(path string) (paramMetadata, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return paramMetadata{}, err
	}
	return parseParam(data)
}

func parseParam(data []byte) (paramMetadata, error) {
	if len(data) > 1<<20 {
		return paramMetadata{}, fmt.Errorf("param.json exceeds 1 MiB")
	}
	var value map[string]any
	if err := json.Unmarshal(data, &value); err != nil {
		return paramMetadata{}, err
	}
	id := firstString(value, "titleId", "title_id")
	title := ""
	if localized, ok := value["localizedParameters"].(map[string]any); ok {
		if english, ok := localized["en-US"].(map[string]any); ok {
			title = firstString(english, "titleName")
		}
		if title == "" {
			for _, locale := range localized {
				if fields, ok := locale.(map[string]any); ok {
					title = firstString(fields, "titleName")
					if title != "" {
						break
					}
				}
			}
		}
	}
	if title == "" {
		title = firstString(value, "titleName")
	}
	return paramMetadata{ID: normalizeTitleID(id), Title: title, ContentID: firstString(value, "contentId"), Version: firstString(value, "contentVersion")}, nil
}

func firstString(value map[string]any, keys ...string) string {
	for _, key := range keys {
		if text, ok := value[key].(string); ok && strings.TrimSpace(text) != "" {
			return strings.TrimSpace(text)
		}
	}
	return ""
}

func titleID(value string) string {
	match := titleIDPattern.FindStringSubmatch(value)
	if match == nil {
		return ""
	}
	return strings.ToUpper(match[1] + match[2])
}

func normalizeTitleID(value string) string {
	if id := titleID(value); id != "" {
		return id
	}
	return strings.ToUpper(strings.TrimSpace(value))
}

func titleFromFilename(filename, id string) string {
	title := strings.TrimSuffix(filename, filepath.Ext(filename))
	if match := titleIDPattern.FindStringIndex(title); match != nil {
		title = strings.Trim(strings.TrimSpace(title[:match[0]]+" "+title[match[1]:]), "-_. ")
	}
	if title == "" {
		if id != "" {
			return id
		}
		return strings.TrimSuffix(filename, filepath.Ext(filename))
	}
	return title
}

func directorySize(ctx context.Context, root string) (int64, error) {
	var total int64
	err := filepath.WalkDir(root, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if entry.Type().IsRegular() {
			info, err := entry.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	return total, err
}
