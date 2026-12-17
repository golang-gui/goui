package androidtext

import (
	"bytes"
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
)

func TestFontFaces(t *testing.T) {
	path := filepath.Join(t.TempDir(), "font.ttf")
	if err := os.WriteFile(path, goregular.TTF, 0600); err != nil {
		t.Fatal(err)
	}
	faces, err := fontFaces(path)
	if err != nil || len(faces) != 1 || faces[0].family != "Go" || faces[0].index != 0 || faces[0].width != 5 {
		t.Fatalf("字体族元数据错误: %+v %v", faces, err)
	}
	// TTC 各目录中的偏移以整个文件为基准；两个 face 必须都能取得族名。
	fonts := [][]byte{goregular.TTF, gobold.TTF}
	data := make([]byte, 12+len(fonts)*4)
	copy(data, "ttcf")
	binary.BigEndian.PutUint32(data[4:8], 0x10000)
	binary.BigEndian.PutUint32(data[8:12], uint32(len(fonts)))
	for i, font := range fonts {
		for len(data)%4 != 0 {
			data = append(data, 0)
		}
		base := len(data)
		binary.BigEndian.PutUint32(data[12+i*4:16+i*4], uint32(base))
		data = append(data, font...)
		for j := 0; j < int(binary.BigEndian.Uint16(font[4:6])); j++ {
			at := base + 12 + j*16 + 8
			binary.BigEndian.PutUint32(data[at:at+4], binary.BigEndian.Uint32(data[at:at+4])+uint32(base))
		}
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	faces, err = fontFaces(path)
	if err != nil || len(faces) != 2 || faces[0].family != "Go" || faces[1].family != "Go" || faces[1].index != 1 {
		t.Fatalf("TTC 字体元数据错误: %+v %v", faces, err)
	}
}

func TestFontFacesInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "bad.ttf")
	for _, data := range [][]byte{nil, []byte("not a font"), goregular.TTF[:20]} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := fontFaces(path); err == nil {
			t.Fatal("接受了无效字体")
		}
	}
}

// 只有目录和 name 表的 CFF 夹具不具备可栅格化的轮廓。匹配阶段仍应读取
// UTF-16 的传统族名和排版族名，实际字形有效性由 Android Font.Builder 检查。
func TestSystemFamilyMetadata(t *testing.T) {
	table := []byte{
		0, 0, 0, 2, 0, 30,
		0, 3, 0, 1, 4, 9, 0, 1, 0, 2, 0, 0,
		0, 3, 0, 1, 4, 9, 0, 16, 0, 4, 0, 2,
		0, 'X', 0x4e, 0x2d, 0, ',',
	}
	data := make([]byte, 28)
	copy(data, "OTTO")
	data[5] = 1
	copy(data[12:], "name")
	data[23] = 28
	data[27] = byte(len(table))
	data = append(data, table...)
	face, err := readFace(bytes.NewReader(data), 0)
	if err != nil || face.family != "中," || face.legacy != "X" {
		t.Fatalf("CFF 字体族名: %+v, %v", face, err)
	}
	for _, size := range []int{0, 12, 27, 28, 58} {
		if _, err := readFace(bytes.NewReader(data[:size]), 0); err == nil {
			t.Fatalf("接受截断目录或名称，长度 %d", size)
		}
	}
}
