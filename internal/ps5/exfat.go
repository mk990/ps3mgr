package ps5

import "strings"

type exfatVolume struct {
	read                   imageRead
	fat, heap, clusterSize int64
	clusters, root         uint32
}

func exfatFiles(read imageRead) cardFiles {
	b := read(0, 512)
	if b == nil || string(b[3:11]) != "EXFAT   " || le.Uint16(b[510:]) != 0xaa55 {
		return cardFiles{}
	}
	shift := b[108]
	if shift < 9 || shift > 12 || b[109] > 25-shift {
		return cardFiles{}
	}
	v := &exfatVolume{
		read:        read,
		fat:         int64(le.Uint32(b[80:])) << shift,
		heap:        int64(le.Uint32(b[88:])) << shift,
		clusterSize: 1 << (shift + b[109]),
		clusters:    le.Uint32(b[92:]),
		root:        le.Uint32(b[96:]),
	}

	root := v.contents(exfatEntry{cluster: v.root, size: dirLimit, dir: true}, dirLimit)
	sys := findEntry(root, "sce_sys")
	if !sys.dir {
		return cardFiles{}
	}
	dir := v.contents(sys, dirLimit)

	file := func(name string) imageFile {
		entry := findEntry(dir, name)
		if entry.dir || entry.size <= 0 {
			return imageFile{}
		}
		return imageFile{entry.size, func() []byte { return v.contents(entry, entry.size) }}
	}
	return cardFiles{file("param.json"), file("icon0.png")}
}

type exfatEntry struct {
	cluster         uint32
	size            int64
	contiguous, dir bool
}

func (v *exfatVolume) contents(e exfatEntry, limit int64) []byte {
	if e.size <= 0 || (!e.dir && e.size > limit) {
		return nil
	}
	remaining := min(e.size, limit)
	var data []byte
	cluster := e.cluster
	for steps := 0; remaining > 0 && steps < 4096; steps++ {
		if cluster < 2 || cluster-2 >= v.clusters {
			return nil
		}
		count := min(remaining, v.clusterSize)
		part := v.read(v.heap+int64(cluster-2)*v.clusterSize, count)
		if part == nil {
			return nil
		}
		data = append(data, part...)
		remaining -= count
		if e.dir {
			for i := 0; i < len(part); i += 32 {
				if part[i] == 0 {
					return data
				}
			}
		}
		if remaining == 0 {
			return data
		}
		if e.contiguous {
			cluster++
			continue
		}
		next := v.read(v.fat+4*int64(cluster), 4)
		if next == nil {
			return nil
		}
		cluster = le.Uint32(next)
		if e.dir && cluster >= 0xfffffff8 {
			return data
		}
	}
	return nil
}

// All three names needed here fit in one exFAT File Name entry.
func findEntry(dir []byte, name string) exfatEntry {
	for len(dir) >= 96 && dir[0] != 0 {
		file, stream, filename := dir[:32], dir[32:64], dir[64:96]
		dir = dir[32:]
		if file[0] != 0x85 || file[1] < 2 || stream[0] != 0xc0 || int(stream[3]) != len(name) || filename[0] != 0xc1 {
			continue
		}
		var chars [15]rune
		for i := range chars {
			chars[i] = rune(le.Uint16(filename[2+i*2:]))
		}
		if strings.EqualFold(string(chars[:len(name)]), name) {
			return exfatEntry{cluster: le.Uint32(stream[20:]), size: int64(le.Uint64(stream[24:])), contiguous: stream[1]&2 != 0, dir: file[4]&0x10 != 0}
		}
	}
	return exfatEntry{}
}
