package ps5

import (
	"bytes"
	"context"
	"io"
	"os"
)

const (
	dirLimit  = 2 << 20
	iconLimit = 8 << 20
)

type imageRead func(offset, size int64) []byte

func readRange(src *io.SectionReader, offset, size int64) []byte {
	if offset < 0 || size <= 0 || size > iconLimit || size > src.Size()-offset {
		return nil
	}
	data := make([]byte, size)
	if _, err := src.ReadAt(data, offset); err != nil {
		return nil
	}
	return data
}

func rawRead(ctx context.Context, src *io.SectionReader) imageRead {
	return func(offset, size int64) []byte {
		if ctx.Err() != nil {
			return nil
		}
		return readRange(src, offset, size)
	}
}

type imageFile struct {
	size int64
	load func() []byte
}
type cardFiles struct{ param, icon imageFile }
type imageCard struct {
	paramMetadata
	hasIcon bool
	icon    []byte
}

func isGameImage(format string) bool {
	switch format {
	case "ffpfsc", "ffpfs", "ffpkg", "exfat":
		return true
	}
	return false
}

// Only read the artwork payload when the browser requests the icon.
func readImageCard(ctx context.Context, path, format string, loadIcon bool) imageCard {
	var card imageCard
	f, err := os.Open(path)
	if err != nil {
		return card
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return card
	}
	src := io.NewSectionReader(f, 0, info.Size())
	read := rawRead(ctx, src)
	var files cardFiles
	switch format {
	case "exfat":
		files = exfatFiles(read)
	case "ffpkg":
		files = ufsFiles(read)
	case "ffpfs", "ffpfsc":
		files = pfsFiles(ctx, src)
		if files.param.load == nil && files.icon.load == nil {
			files = wrappedExfatFiles(ctx, src)
		}
	}
	card.hasIcon = files.icon.size > 0 && files.icon.size <= iconLimit
	if loadIcon {
		if card.hasIcon {
			data := files.icon.load()
			if bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")) {
				card.icon = data
			}
		}
	} else if files.param.size > 0 && files.param.size <= 1<<20 {
		card.paramMetadata, _ = parseParam(bytes.TrimPrefix(files.param.load(), []byte("\xef\xbb\xbf")))
	}
	return card
}
