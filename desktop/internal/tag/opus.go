package tag

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"os"

	"github.com/go-flac/flacvorbis"
	flac "github.com/go-flac/go-flac"
)

// Ogg Opus tagging (issue 112: Opus files had every tag FFmpeg wrote but no cover).
// The OpusTags packet carries the same Vorbis comments as FLAC; the cover is a
// METADATA_BLOCK_PICTURE comment holding the base64 of a FLAC picture block.
// Only the tags packet is rewritten: the head page and every audio page are copied
// byte for byte, with their sequence numbers and CRCs renewed.

const pictureKey = "METADATA_BLOCK_PICTURE"

var errNotOpus = errors.New("tag: not an Ogg Opus file")

type oggPage struct {
	head []byte // 27-byte header
	segs []byte // lacing values
	body []byte
}

func (p *oggPage) serial() uint32 { return binary.LittleEndian.Uint32(p.head[14:18]) }

func readOggPage(r io.Reader) (*oggPage, error) {
	h := make([]byte, 27)
	if _, err := io.ReadFull(r, h); err != nil {
		return nil, err
	}
	if !bytes.Equal(h[:4], []byte("OggS")) || h[4] != 0 {
		return nil, errNotOpus
	}
	segs := make([]byte, int(h[26]))
	if _, err := io.ReadFull(r, segs); err != nil {
		return nil, err
	}
	n := 0
	for _, s := range segs {
		n += int(s)
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return &oggPage{h, segs, body}, nil
}

var oggCRCTable = func() (t [256]uint32) {
	for i := range t {
		r := uint32(i) << 24
		for j := 0; j < 8; j++ {
			if r&0x80000000 != 0 {
				r = r<<1 ^ 0x04c11db7
			} else {
				r <<= 1
			}
		}
		t[i] = r
	}
	return
}()

// bytes renders the page with seq and a fresh CRC.
func (p *oggPage) bytes(seq uint32) []byte {
	out := make([]byte, 0, 27+len(p.segs)+len(p.body))
	out = append(out, p.head...)
	binary.LittleEndian.PutUint32(out[18:22], seq)
	binary.LittleEndian.PutUint32(out[22:26], 0)
	out[26] = byte(len(p.segs))
	out = append(out, p.segs...)
	out = append(out, p.body...)
	var crc uint32
	for _, b := range out {
		crc = crc<<8 ^ oggCRCTable[byte(crc>>24)^b]
	}
	binary.LittleEndian.PutUint32(out[22:26], crc)
	return out
}

// opusFile is the parsed start of an Ogg Opus file: the head page and the tags packet;
// the reader is left at the first audio page.
type opusFile struct {
	headPage *oggPage
	tags     []byte // the OpusTags packet
}

func openOpus(r io.Reader) (*opusFile, error) {
	head, err := readOggPage(r)
	if err != nil {
		return nil, err
	}
	if head.head[5]&0x02 == 0 || !bytes.HasPrefix(head.body, []byte("OpusHead")) || len(head.segs) != 1 {
		return nil, errNotOpus
	}
	o := &opusFile{headPage: head}
	for pages := 1; ; pages++ {
		p, err := readOggPage(r)
		if err != nil {
			return nil, err
		}
		if p.serial() != head.serial() || len(p.segs) == 0 || pages > 4096 {
			return nil, errNotOpus // chained or multiplexed streams are not ours to rewrite
		}
		o.tags = append(o.tags, p.body...)
		if p.segs[len(p.segs)-1] < 255 {
			// The packet ends here. RFC 7845: audio starts on a new page, so no other packet may share this one.
			for _, s := range p.segs[:len(p.segs)-1] {
				if s < 255 {
					return nil, errNotOpus
				}
			}
			break
		}
	}
	if !bytes.HasPrefix(o.tags, []byte("OpusTags")) {
		return nil, errNotOpus
	}
	return o, nil
}

func (o *opusFile) meta() (*flacMeta, error) {
	vc, err := flacvorbis.ParseFromMetaDataBlock(flac.MetaDataBlock{Type: flac.VorbisComment, Data: o.tags[8:]})
	if err != nil {
		return nil, err
	}
	return &flacMeta{vc: vc}, nil
}

// tagPages splits a tags packet into the pages after the head page (granule 0, same serial).
func (o *opusFile) tagPages(packet []byte) []*oggPage {
	var lace []byte
	for n := len(packet); ; n -= 255 {
		if n < 255 {
			lace = append(lace, byte(n)) // a packet of a multiple of 255 ends with a 0
			break
		}
		lace = append(lace, 255)
	}
	var pages []*oggPage
	off := 0
	for i := 0; i < len(lace); i += 255 {
		segs := lace[i:min(i+255, len(lace))]
		n := 0
		for _, s := range segs {
			n += int(s)
		}
		h := append([]byte(nil), o.headPage.head...)
		h[5] = 0
		if i > 0 {
			h[5] = 0x01 // continues the packet from the previous page
		}
		binary.LittleEndian.PutUint64(h[6:14], 0)
		pages = append(pages, &oggPage{h, append([]byte(nil), segs...), packet[off : off+n]})
		off += n
	}
	return pages
}

func editOpus(path string, edit func(m *flacMeta, pic *[]byte) error) error {
	return replaceFile(path, func(w io.Writer) error {
		src, err := os.Open(path)
		if err != nil {
			return err
		}
		defer src.Close()
		o, err := openOpus(src)
		if err != nil {
			return err
		}
		m, err := o.meta()
		if err != nil {
			return err
		}
		var pic []byte
		if err := edit(m, &pic); err != nil {
			return err
		}
		if pic != nil {
			m.set(pictureKey, base64.StdEncoding.EncodeToString(pic))
		}
		packet := append([]byte("OpusTags"), m.vc.Marshal().Data...)
		if _, err := w.Write(o.headPage.bytes(0)); err != nil {
			return err
		}
		seq := uint32(1)
		for _, p := range o.tagPages(packet) {
			if _, err := w.Write(p.bytes(seq)); err != nil {
				return err
			}
			seq++
		}
		for {
			p, err := readOggPage(src)
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			if _, err := w.Write(p.bytes(seq)); err != nil {
				return err
			}
			seq++
		}
	})
}

func writeOpus(path string, f Fields, o Options) error {
	return editOpus(path, func(m *flacMeta, pic *[]byte) error { return fillVorbis(m, pic, f, o) })
}

func readOpus(path string) (Fields, error) {
	src, err := os.Open(path)
	if err != nil {
		return Fields{}, err
	}
	defer src.Close()
	o, err := openOpus(src)
	if err != nil {
		return Fields{}, err
	}
	m, err := o.meta()
	if err != nil {
		return Fields{}, err
	}
	f := vorbisFields(m)
	for _, v := range m.get(pictureKey) {
		b, err := base64.StdEncoding.DecodeString(v)
		if err != nil {
			continue
		}
		if c, typ, ok := parseFLACPicture(b); ok && (f.Cover == nil || typ == 3) {
			cc := c
			f.Cover = &cc
		}
	}
	return f, nil
}
