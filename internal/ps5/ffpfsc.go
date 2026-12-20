package ps5

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"io"
)

var le = binary.LittleEndian

// MkPFS stores the exFAT volume in a contiguous PFSC stream. Read its
// block index on demand so neither the index nor the game needs unpacking.
type pfscVolume struct {
	ctx                      context.Context
	src                      *io.SectionReader
	table, blockSize, length int64
	blocks                   map[int64][]byte
}

func (v *pfscVolume) read(offset, size int64) []byte {
	if offset < 0 || size <= 0 || size > v.length-offset {
		return nil
	}
	out := make([]byte, size)
	for dst := out; len(dst) > 0; {
		if v.ctx.Err() != nil {
			return nil
		}
		index := offset / v.blockSize
		block := v.block(index)
		if block == nil {
			return nil
		}
		n := copy(dst, block[offset%v.blockSize:])
		dst = dst[n:]
		offset += int64(n)
	}
	return out
}

func (v *pfscVolume) block(index int64) []byte {
	block := v.blocks[index]
	if block != nil {
		return block
	}
	// Limit work even for fragmented or corrupt FAT chains.
	if len(v.blocks) >= 512 || int64(len(v.blocks))*v.blockSize >= 32<<20 {
		return nil
	}
	var pair [16]byte
	if _, err := v.src.ReadAt(pair[:], v.table+8*index); err != nil {
		return nil
	}
	start, end := int64(le.Uint64(pair[:])), int64(le.Uint64(pair[8:]))
	if start < 0 || end <= start || end > v.src.Size() || end-start > v.blockSize {
		return nil
	}
	stored := make([]byte, end-start)
	if _, err := v.src.ReadAt(stored, start); err != nil {
		return nil
	}
	block = stored
	if end-start < v.blockSize {
		r, err := zlib.NewReader(bytes.NewReader(stored))
		if err != nil {
			return nil
		}
		block, err = io.ReadAll(io.LimitReader(r, v.blockSize+1))
		r.Close()
		if err != nil || int64(len(block)) != v.blockSize {
			return nil
		}
	}
	v.blocks[index] = block
	return block
}

func openPFSC(ctx context.Context, src *io.SectionReader) *pfscVolume {
	h := readRange(src, 0, 48)
	if h == nil || string(h[:4]) != "PFSC" {
		return nil
	}
	v := &pfscVolume{
		ctx:       ctx,
		src:       src,
		blockSize: int64(le.Uint64(h[16:])),
		table:     int64(le.Uint64(h[24:])),
		length:    int64(le.Uint64(h[40:])),
		blocks:    make(map[int64][]byte),
	}
	if v.blockSize < 4096 || v.blockSize > 1<<20 || v.blockSize&(v.blockSize-1) != 0 || v.table < 48 || v.length < 512 || v.length/v.blockSize > (v.src.Size()-v.table)/8 {
		return nil
	}
	return v
}

// Some containers expose an aligned PFSC payload without a usable PFS
// directory. Keep the bounded prefix probe for those and bare streams.
func wrappedExfatFiles(ctx context.Context, src *io.SectionReader) cardFiles {
	prefix := rawRead(ctx, src)(0, min(src.Size(), 2<<20))
	for offset := 0; offset+48 <= len(prefix); offset += 4096 {
		if string(prefix[offset:offset+4]) != "PFSC" {
			continue
		}
		section := io.NewSectionReader(src, int64(offset), src.Size()-int64(offset))
		if v := openPFSC(ctx, section); v != nil {
			files := exfatFiles(v.read)
			if files.param.load != nil || files.icon.load != nil {
				return files
			}
		}
	}
	return cardFiles{}
}
