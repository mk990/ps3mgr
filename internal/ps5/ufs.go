package ps5

import "strings"

// UFS2 block addresses are in fragments. Inode numbers are local to
// cylinder groups after division by fs_ipg.
type ufsVolume struct {
	read                                  imageRead
	block, fragment, firstInode, ipg, fpg int64
}

func ufsFiles(read imageRead) cardFiles {
	var sb []byte
	for _, offset := range []int64{65536, 8192, 0, 262144} {
		sb = read(offset, 1376)
		if sb != nil && le.Uint32(sb[1372:]) == 0x19540119 {
			break
		}
		sb = nil
	}
	if sb == nil {
		return cardFiles{}
	}
	v := ufsVolume{
		read:       read,
		block:      int64(le.Uint32(sb[48:])),
		fragment:   int64(le.Uint32(sb[52:])),
		firstInode: int64(le.Uint32(sb[16:])),
		ipg:        int64(le.Uint32(sb[184:])),
		fpg:        int64(le.Uint32(sb[188:])),
	}
	if v.fragment < 512 || v.block < v.fragment || v.block > 65536 || v.block&(v.block-1) != 0 || v.fragment&(v.fragment-1) != 0 || v.ipg == 0 || v.fpg == 0 {
		return cardFiles{}
	}
	root := v.inode(2, true)
	if root.size <= 0 || root.size > dirLimit {
		return cardFiles{}
	}
	sys := v.inode(ufsLookup(root.load(), "sce_sys"), true)
	if sys.size <= 0 || sys.size > dirLimit {
		return cardFiles{}
	}
	dir := sys.load()
	return cardFiles{v.inode(ufsLookup(dir, "param.json"), false), v.inode(ufsLookup(dir, "icon0.png"), false)}
}

func ufsLookup(dir []byte, name string) uint32 {
	for len(dir) >= 8 {
		record, length := int(le.Uint16(dir[4:])), int(dir[7])
		if record < 8+length || record > len(dir) {
			break
		}
		if le.Uint32(dir) != 0 && strings.EqualFold(string(dir[8:8+length]), name) {
			return le.Uint32(dir)
		}
		dir = dir[record:]
	}
	return 0
}

func (v ufsVolume) inode(number uint32, dir bool) imageFile {
	const inodeSize = 256
	n := int64(number)
	if n < 2 || n/v.ipg > (1<<60/v.fragment-v.firstInode)/v.fpg {
		return imageFile{}
	}
	offset := (n/v.ipg*v.fpg+v.firstInode)*v.fragment + (n%v.ipg)*inodeSize
	data := v.read(offset, inodeSize)
	if data == nil {
		return imageFile{}
	}
	mode := le.Uint16(data) & 0xf000
	if (dir && mode != 0x4000) || (!dir && mode != 0x8000) {
		return imageFile{}
	}
	size := int64(le.Uint64(data[16:]))
	return imageFile{size, func() []byte {
		// Twelve direct blocks followed by a single indirect block cover
		// the bounded metadata files with standard UFS2 block sizes.
		pointers := data[112:208]
		var result []byte
		for i := int64(0); i < size; i += v.block {
			if i == 12*v.block {
				pointers = v.read(v.address(data[208:]), v.block)
			}
			if len(pointers) < 8 {
				return nil
			}
			part := v.read(v.address(pointers), min(v.block, size-i))
			if part == nil {
				return nil
			}
			result = append(result, part...)
			pointers = pointers[8:]
		}
		return result
	}}
}

func (v ufsVolume) address(pointer []byte) int64 {
	fragment := int64(le.Uint64(pointer))
	if fragment <= 0 || fragment > 1<<60/v.fragment {
		return -1
	}
	return fragment * v.fragment
}
