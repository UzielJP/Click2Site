package explorer

import (
	"encoding/binary"
	"sort"
	"strings"
	"unicode/utf16"
)

// Constantes del formato binario Android XML (AXML / ResChunk_header).
const (
	resStringPoolType      = 0x0001
	resXMLType             = 0x0003
	resXMLStartElementType = 0x0102
	resStringFlagUTF8      = 1 << 8
	axmlAttrTypeString     = 0x03
	axmlAttrTypeIntDec     = 0x10
	axmlAttrTypeIntHex     = 0x11
)

// AXMLManifestInfo contiene los campos decodificados de AndroidManifest.xml (H7-06 etapa 2).
type AXMLManifestInfo struct {
	PackageName string   `json:"packageName,omitempty"`
	VersionName string   `json:"versionName,omitempty"`
	Permissions []string `json:"permissions,omitempty"`
}

// ParseAndroidBinaryManifest decodifica AndroidManifest.xml en formato binario AXML
// usando únicamente Go stdlib para extraer paquete, versión y permisos declarados.
func ParseAndroidBinaryManifest(data []byte) (AXMLManifestInfo, bool) {
	if len(data) < 8 {
		return AXMLManifestInfo{}, false
	}
	rootType := binary.LittleEndian.Uint16(data[0:2])
	rootHdrSize := int(binary.LittleEndian.Uint16(data[2:4]))
	if rootType != resXMLType || rootHdrSize < 8 || rootHdrSize > len(data) {
		return AXMLManifestInfo{}, false
	}

	var stringsPool []string
	var info AXMLManifestInfo
	permSet := map[string]bool{}

	pos := rootHdrSize
	const maxAXMLChunks = 100000
	const maxAXMLAttrs = 10000
	for chunks := 0; pos+8 <= len(data) && chunks < maxAXMLChunks; chunks++ {
		chunkType := binary.LittleEndian.Uint16(data[pos : pos+2])
		hdrSize := int(binary.LittleEndian.Uint16(data[pos+2 : pos+4]))
		chunkSize := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		if chunkSize < 8 || pos+chunkSize > len(data) {
			break
		}
		chunk := data[pos : pos+chunkSize]

		switch chunkType {
		case resStringPoolType:
			stringsPool = decodeAXMLStringPool(chunk, hdrSize)
		case resXMLStartElementType:
			if len(stringsPool) > 0 && len(chunk) >= 36 {
				nameIdx := int32(binary.LittleEndian.Uint32(chunk[20:24]))
				attrStart := int(binary.LittleEndian.Uint16(chunk[24:26]))
				attrSize := int(binary.LittleEndian.Uint16(chunk[26:28]))
				attrCount := int(binary.LittleEndian.Uint16(chunk[28:30]))
				elemName := axmlStr(stringsPool, nameIdx)

				// Los atributos arrancan en hdrSize + attrStart (estándar: 16 + 20 = 36).
				base := hdrSize + attrStart
				if attrSize >= 20 && base >= 0 {
					if attrCount > maxAXMLAttrs {
						attrCount = maxAXMLAttrs
					}
					for i := 0; i < attrCount; i++ {
						off := base + i*attrSize
						if off+20 > len(chunk) {
							break
						}
						aNameIdx := int32(binary.LittleEndian.Uint32(chunk[off+4 : off+8]))
						aRawIdx := int32(binary.LittleEndian.Uint32(chunk[off+8 : off+12]))
						aValType := chunk[off+15]
						aValData := int32(binary.LittleEndian.Uint32(chunk[off+16 : off+20]))

						attrName := axmlStr(stringsPool, aNameIdx)
						attrVal := ""
						if aRawIdx >= 0 {
							attrVal = axmlStr(stringsPool, aRawIdx)
						} else if aValType == axmlAttrTypeString {
							attrVal = axmlStr(stringsPool, aValData)
						}

						switch elemName {
						case "manifest":
							if attrName == "package" && attrVal != "" {
								info.PackageName = attrVal
							} else if attrName == "versionName" && attrVal != "" {
								info.VersionName = attrVal
							}
						case "uses-permission", "uses-permission-sdk-23":
							if attrName == "name" && attrVal != "" && !permSet[attrVal] {
								permSet[attrVal] = true
								info.Permissions = append(info.Permissions, attrVal)
							}
						}
					}
				}
			}
		}
		pos += chunkSize
	}

	sort.Strings(info.Permissions)
	return info, len(stringsPool) > 0
}

func decodeAXMLStringPool(chunk []byte, hdrSize int) []string {
	if len(chunk) < 28 || hdrSize < 28 {
		return nil
	}
	strCount := int(binary.LittleEndian.Uint32(chunk[8:12]))
	flags := binary.LittleEndian.Uint32(chunk[16:20])
	stringsStart := int(binary.LittleEndian.Uint32(chunk[20:24]))
	isUTF8 := (flags & resStringFlagUTF8) != 0

	if strCount <= 0 || strCount > 200000 || hdrSize+strCount*4 > len(chunk) || stringsStart > len(chunk) {
		return nil
	}
	out := make([]string, strCount)
	for i := 0; i < strCount; i++ {
		relOff := int(binary.LittleEndian.Uint32(chunk[hdrSize+i*4 : hdrSize+(i+1)*4]))
		off := stringsStart + relOff
		if off < stringsStart || off >= len(chunk) {
			continue
		}
		if isUTF8 {
			_, n1 := readAXMLLen8(chunk[off:])
			off += n1
			if off >= len(chunk) {
				continue
			}
			byteLen, n2 := readAXMLLen8(chunk[off:])
			off += n2
			if off+byteLen <= len(chunk) {
				out[i] = string(chunk[off : off+byteLen])
			}
		} else {
			charLen, n1 := readAXMLLen16(chunk[off:])
			off += n1
			if off+charLen*2 <= len(chunk) {
				u16 := make([]uint16, charLen)
				for j := 0; j < charLen; j++ {
					u16[j] = binary.LittleEndian.Uint16(chunk[off+j*2 : off+(j+1)*2])
				}
				out[i] = string(utf16.Decode(u16))
			}
		}
	}
	return out
}

func readAXMLLen8(b []byte) (int, int) {
	if len(b) == 0 {
		return 0, 0
	}
	v := int(b[0])
	if (v&0x80) != 0 && len(b) >= 2 {
		return ((v & 0x7F) << 8) | int(b[1]), 2
	}
	return v, 1
}

func readAXMLLen16(b []byte) (int, int) {
	if len(b) < 2 {
		return 0, 0
	}
	v := int(binary.LittleEndian.Uint16(b[0:2]))
	if (v&0x8000) != 0 && len(b) >= 4 {
		lo := int(binary.LittleEndian.Uint16(b[2:4]))
		return ((v & 0x7FFF) << 16) | lo, 4
	}
	return v, 2
}

func axmlStr(pool []string, idx int32) string {
	if idx < 0 || int(idx) >= len(pool) {
		return ""
	}
	return strings.TrimSpace(pool[idx])
}
