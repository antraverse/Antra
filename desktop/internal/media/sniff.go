// Package media tells what kind of audio file a body is from its first bytes.
package media

import "bytes"

type Kind int

const (
	Unknown Kind = iota
	FLAC
	MP4
	MP3
	Ogg
	WebM
	MP4Lossy // an MP4 whose sample entry is a lossy or encrypted codec (only MP4Probe says so)
)

func (k Kind) String() string {
	return [...]string{"unknown", "flac", "mp4", "mp3", "ogg", "webm", "mp4 (lossy)"}[k]
}

// Sniff looks at the first bytes (12 are enough).
func Sniff(h []byte) Kind {
	switch {
	case bytes.HasPrefix(h, []byte("fLaC")):
		return FLAC
	case len(h) >= 8 && string(h[4:8]) == "ftyp":
		return MP4
	case bytes.HasPrefix(h, []byte("ID3")), len(h) >= 2 && h[0] == 0xFF && h[1]&0xE0 == 0xE0:
		return MP3
	case bytes.HasPrefix(h, []byte("OggS")):
		return Ogg
	case bytes.HasPrefix(h, []byte{0x1A, 0x45, 0xDF, 0xA3}):
		return WebM
	}
	return Unknown
}

// MP4Probe reads the audio sample entry of an MP4 from its first bytes (the moov comes first in a
// fragmented or "faststart" file, TIDAL's included): MP4 for FLAC or ALAC, MP4Lossy for AAC, AC-3, E-AC-3,
// Opus or an encrypted entry. ok is false while the sample entry is not in b (a moov at the end, or not
// enough bytes yet).
func MP4Probe(b []byte) (k Kind, codec string, ok bool) {
	for off := 0; ; {
		i := bytes.Index(b[off:], []byte("stsd"))
		if i < 0 {
			return MP4, "", false
		}
		i += off
		if i >= 4 && len(b) >= i+20 { // size, "stsd", version+flags, entry count, entry size, entry type
			switch c := string(b[i+16 : i+20]); c {
			case "fLaC", "alac":
				return MP4, c, true
			case "mp4a", "ac-3", "ec-3", "Opus", "enca", "mha1", "mhm1":
				return MP4Lossy, c, true
			}
		}
		off = i + 4
	}
}
