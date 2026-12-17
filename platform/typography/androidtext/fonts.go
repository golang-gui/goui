package androidtext

import (
	"encoding/binary"
	"fmt"
	"io"
	"os"
	"unicode/utf16"
)

// Font.Builder owns outline validation. Reading just the directory, names
// and width also supports native CFF faces that Go cannot rasterize.
type fontFace struct {
	family, legacy string
	index, width   int32
}

func fontFaces(path string) ([]fontFace, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var header [12]byte
	if _, err = file.ReadAt(header[:], 0); err != nil {
		return nil, err
	}
	offsets := []uint32{0}
	if string(header[:4]) == "ttcf" {
		count := binary.BigEndian.Uint32(header[8:])
		if count == 0 || count > 4096 {
			return nil, fmt.Errorf("androidtext: invalid font collection size %d", count)
		}
		offsets = make([]uint32, count)
		if err := binary.Read(io.NewSectionReader(file, 12, int64(count)*4), binary.BigEndian, offsets); err != nil {
			return nil, err
		}
	}
	faces := make([]fontFace, len(offsets))
	for i, offset := range offsets {
		face, err := readFace(file, int64(offset))
		if err != nil {
			return nil, fmt.Errorf("androidtext: face %d: %w", i, err)
		}
		face.index = int32(i)
		faces[i] = face
	}
	return faces, nil
}

func readFace(file io.ReaderAt, offset int64) (fontFace, error) {
	face := fontFace{width: 5}
	var header [12]byte
	if _, err := file.ReadAt(header[:], offset); err != nil {
		return face, err
	}
	switch string(header[:4]) {
	case "\x00\x01\x00\x00", "OTTO", "true":
	default:
		return face, fmt.Errorf("invalid font directory")
	}
	count := int(binary.BigEndian.Uint16(header[4:]))
	tables := make([]byte, count*16)
	if _, err := file.ReadAt(tables, offset+12); err != nil {
		return face, err
	}
	for len(tables) > 0 {
		entry := tables[:16]
		tables = tables[16:]
		start := int64(binary.BigEndian.Uint32(entry[8:]))
		size := int64(binary.BigEndian.Uint32(entry[12:]))
		table := io.NewSectionReader(file, start, size)
		switch string(entry[:4]) {
		case "OS/2":
			var field [2]byte
			if _, err := table.ReadAt(field[:], 6); err != nil {
				return face, err
			}
			if width := int32(binary.BigEndian.Uint16(field[:])); width >= 1 && width <= 9 {
				face.width = width
			}
		case "name":
			// Both the storage offset and each string offset/length are uint16.
			buf, err := io.ReadAll(io.LimitReader(table, 3<<16))
			if err != nil {
				return face, err
			}
			face.family, face.legacy = familyNames(buf)
		}
	}
	if face.family == "" {
		return face, fmt.Errorf("missing font family")
	}
	return face, nil
}

// Prefer the typographic family (name ID 16), then the legacy family (1).
// Unicode and Windows records store UTF-16BE strings.
func familyNames(table []byte) (string, string) {
	if len(table) < 6 {
		return "", ""
	}
	u16 := binary.BigEndian.Uint16
	start, count := int(u16(table[4:])), int(u16(table[2:]))
	if start < 6+12*count || start > len(table) {
		return "", ""
	}
	var names [2]string
	for i := range count {
		rec := table[6+12*i:]
		platform, id := u16(rec), u16(rec[6:])
		if platform != 0 && platform != 3 || id != 1 && id != 16 {
			continue
		}
		slot := 0
		if id == 1 {
			slot = 1
		}
		if names[slot] != "" && u16(rec[4:]) != 0x409 {
			continue
		}
		n, pos := int(u16(rec[8:])), start+int(u16(rec[10:]))
		if n == 0 || n%2 != 0 || pos+n > len(table) {
			continue
		}
		units := make([]uint16, n/2)
		for j := range units {
			units[j] = u16(table[pos+2*j:])
		}
		names[slot] = string(utf16.Decode(units))
	}
	if names[0] == "" {
		names[0] = names[1]
	}
	return names[0], names[1]
}
