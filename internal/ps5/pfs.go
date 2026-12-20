package ps5

import (
	"context"
	"io"
	"strings"
)

// Unsigned MkPFS images use contiguous extents and 32-bit block pointers.
type pfsNode struct {
	read imageRead
	size int64
	dir  bool
}

func (n pfsNode) directory() []byte {
	if !n.dir || n.size <= 0 || n.size > dirLimit {
		return nil
	}
	return n.read(0, n.size)
}

func pfsFiles(ctx context.Context, src *io.SectionReader) cardFiles {
	read := rawRead(ctx, src)
	header := read(0, 72)
	if header == nil || le.Uint64(header[8:]) != 20130315 || le.Uint16(header[28:])&5 != 0 {
		return cardFiles{}
	}
	block := int64(le.Uint32(header[32:]))
	if block < 4096 || block > 1<<20 || block&(block-1) != 0 {
		return cardFiles{}
	}
	count := le.Uint64(header[48:])
	inode := func(num uint32) pfsNode {
		const inodeSize = 0xa8
		perBlock := block / inodeSize
		index := int64(num)
		if uint64(num) >= count || uint64(index/perBlock) >= le.Uint64(header[64:]) {
			return pfsNode{}
		}
		data := read((1+index/perBlock)*block+(index%perBlock)*inodeSize, inodeSize)
		if data == nil {
			return pfsNode{}
		}
		offset := int64(le.Uint32(data[0x64:])) * block
		size := int64(le.Uint64(data[8:]))
		if size <= 0 || size > src.Size()-offset {
			return pfsNode{}
		}
		section := io.NewSectionReader(src, offset, size)
		node := pfsNode{rawRead(ctx, section), size, le.Uint16(data)&0x4000 != 0}
		if le.Uint32(data[4:])&1 != 0 {
			v := openPFSC(ctx, section)
			if v == nil {
				return pfsNode{}
			}
			node.read = v.read
			node.size = int64(le.Uint64(data[16:]))
		}
		return node
	}
	lookup := func(dir []byte, name string) pfsNode {
		for len(dir) >= 16 {
			length, record := le.Uint32(dir[8:]), le.Uint32(dir[12:])
			if record < 17 || record > uint32(len(dir)) || length > record-16 {
				break
			}
			entry := string(dir[16 : 16+length])
			if strings.EqualFold(entry, name) || (name == ".exfat" && strings.HasSuffix(strings.ToLower(entry), name)) {
				return inode(le.Uint32(dir))
			}
			dir = dir[record:]
		}
		return pfsNode{}
	}
	root := lookup(inode(0).directory(), "uroot").directory()
	sys := lookup(root, "sce_sys").directory()
	if sys == nil {
		// A single wrapped exFAT file may be raw or PFSC-compressed.
		if inner := lookup(root, ".exfat"); inner.read != nil && !inner.dir {
			return exfatFiles(inner.read)
		}
		return cardFiles{}
	}
	file := func(name string) imageFile {
		node := lookup(sys, name)
		if node.dir || node.read == nil {
			return imageFile{}
		}
		return imageFile{node.size, func() []byte { return node.read(0, node.size) }}
	}
	return cardFiles{file("param.json"), file("icon0.png")}
}
