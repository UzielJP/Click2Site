package explorer

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"io"
	"strings"
	"unicode/utf16"
)

// AudioMeta contiene etiquetas ID3 y carátula embebida de pistas de audio (H9-02).
type AudioMeta struct {
	RelPath      string `json:"relPath"`
	Title        string `json:"title,omitempty"`
	Artist       string `json:"artist,omitempty"`
	Album        string `json:"album,omitempty"`
	Year         string `json:"year,omitempty"`
	Track        string `json:"track,omitempty"`
	CoverDataURI string `json:"coverDataUri,omitempty"`
}

// ReadAudioMeta lee etiquetas ID3v2.3/2.4 (incluyendo carátula APIC) con
// respaldo a ID3v1 en Go stdlib puro (H9-02).
func (s *Store) ReadAudioMeta(relPath string) (AudioMeta, error) {
	f, entry, err := s.OpenRead(relPath)
	if err != nil {
		return AudioMeta{}, err
	}
	defer f.Close()

	meta := AudioMeta{RelPath: entry.RelPath}
	var hdr [10]byte
	if _, err := io.ReadFull(f, hdr[:]); err == nil && string(hdr[0:3]) == "ID3" {
		verMajor := hdr[3]
		tagSize := syncsafeToInt(hdr[6:10])
		if tagSize > 0 && tagSize <= 8<<20 {
			tagBuf := make([]byte, tagSize)
			if _, rerr := io.ReadFull(f, tagBuf); rerr == nil {
				parseID3v2Frames(tagBuf, verMajor, &meta)
			}
		}
	}

	// Respaldo ID3v1 (últimos 128 bytes) si faltan título/artista.
	if meta.Title == "" && entry.Size >= 128 {
		if _, serr := f.Seek(-128, io.SeekEnd); serr == nil {
			var tail [128]byte
			if _, rerr := io.ReadFull(f, tail[:]); rerr == nil && string(tail[0:3]) == "TAG" {
				meta.Title = trimNull(tail[3:33])
				meta.Artist = trimNull(tail[33:63])
				meta.Album = trimNull(tail[63:93])
				meta.Year = trimNull(tail[93:97])
			}
		}
	}
	return meta, nil
}

func parseID3v2Frames(buf []byte, verMajor byte, meta *AudioMeta) {
	if verMajor < 3 || verMajor > 4 {
		return
	}
	pos := 0
	for pos+10 <= len(buf) {
		if buf[pos] == 0 {
			break
		}
		frameID := string(buf[pos : pos+4])
		var size int
		if verMajor == 4 {
			size = syncsafeToInt(buf[pos+4 : pos+8])
		} else {
			size = int(binary.BigEndian.Uint32(buf[pos+4 : pos+8]))
		}
		if size <= 0 || pos+10+size > len(buf) {
			break
		}
		payload := buf[pos+10 : pos+10+size]
		pos += 10 + size

		switch frameID {
		case "TIT2":
			meta.Title = decodeID3Text(payload)
		case "TPE1":
			meta.Artist = decodeID3Text(payload)
		case "TALB":
			meta.Album = decodeID3Text(payload)
		case "TYER", "TDRC":
			if meta.Year == "" {
				meta.Year = decodeID3Text(payload)
			}
		case "TRCK":
			meta.Track = decodeID3Text(payload)
		case "APIC":
			if meta.CoverDataURI == "" {
				meta.CoverDataURI = decodeID3APIC(payload)
			}
		}
	}
}

func decodeID3Text(b []byte) string {
	if len(b) < 2 {
		return ""
	}
	enc := b[0]
	raw := b[1:]
	switch enc {
	case 0, 3: // ISO-8859-1 / UTF-8
		return strings.TrimSpace(strings.TrimRight(string(raw), "\x00"))
	case 1, 2: // UTF-16 (con o sin BOM)
		bigEndian := enc == 2
		if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
			bigEndian = false
			raw = raw[2:]
		} else if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
			bigEndian = true
			raw = raw[2:]
		}
		u16 := make([]uint16, 0, len(raw)/2)
		for i := 0; i+1 < len(raw); i += 2 {
			var v uint16
			if bigEndian {
				v = binary.BigEndian.Uint16(raw[i : i+2])
			} else {
				v = binary.LittleEndian.Uint16(raw[i : i+2])
			}
			if v == 0 {
				break
			}
			u16 = append(u16, v)
		}
		return strings.TrimSpace(string(utf16.Decode(u16)))
	default:
		return strings.TrimSpace(strings.TrimRight(string(raw), "\x00"))
	}
}

func decodeID3APIC(b []byte) string {
	if len(b) < 6 {
		return ""
	}
	enc := b[0]
	rest := b[1:]
	nul := bytes.IndexByte(rest, 0)
	if nul < 0 || nul+2 >= len(rest) {
		return ""
	}
	mimeType := string(rest[:nul])
	if mimeType == "" || mimeType == "image/jpg" {
		mimeType = "image/jpeg"
	}
	if !strings.HasPrefix(mimeType, "image/") {
		return ""
	}
	// Saltar mime + NUL + pictureType (1 byte) + descripción terminada en NUL.
	afterType := rest[nul+2:]
	var imgData []byte
	if enc == 1 || enc == 2 {
		// UTF-16: buscar 0x00 0x00 alineado a 2 bytes.
		for i := 0; i+1 < len(afterType); i += 2 {
			if afterType[i] == 0 && afterType[i+1] == 0 {
				imgData = afterType[i+2:]
				break
			}
		}
	} else {
		if dEnd := bytes.IndexByte(afterType, 0); dEnd >= 0 {
			imgData = afterType[dEnd+1:]
		}
	}
	if len(imgData) == 0 || len(imgData) > 2<<20 {
		return ""
	}
	return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(imgData)
}

func syncsafeToInt(b []byte) int {
	return int(b[0]&0x7F)<<21 | int(b[1]&0x7F)<<14 | int(b[2]&0x7F)<<7 | int(b[3]&0x7F)
}

func trimNull(b []byte) string {
	return strings.TrimSpace(strings.TrimRight(string(b), "\x00 "))
}
