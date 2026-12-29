// Package download writes a track's bytes to a resumable .part file.
package download

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"fmt"

	"github.com/anandprtp/Antra/desktop/internal/freelane"
	"github.com/anandprtp/Antra/desktop/internal/media"
)

var (
	ErrWrongBody = errors.New("download: body is not the wanted format")
	ErrShort     = errors.New("download: fewer bytes than announced after 3 resumes")
)

// WrongBodyError says what the body turned out to be; errors.Is(err, ErrWrongBody) matches.
type WrongBodyError struct{ Kind media.Kind }

func (e *WrongBodyError) Error() string        { return fmt.Sprintf("%v (got %v)", ErrWrongBody, e.Kind) }
func (e *WrongBodyError) Is(target error) bool { return target == ErrWrongBody }

const headLen = 12

// probeMax is how far into an MP4 the sample entry is looked for.
const probeMax = 1 << 20

// pause waits between a failed resume open and the next try (a var so tests stay fast).
var pause = func(ctx context.Context, d time.Duration) error {
	select {
	case <-time.After(d):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Opener opens the stream from byte offset from; the stream's Start says where its body really begins.
type Opener func(ctx context.Context, from int64) (*freelane.Stream, error)

const (
	chunk   = 256 << 10
	resumes = 3
)

// stallAfter is how long a stream may send nothing before its connection is dropped and resumed (a var for tests).
// Without it a source that stops mid-body holds the track forever: the transport only times out the headers.
var stallAfter = 60 * time.Second

// Fetch downloads into partPath, resuming from what is already there. It never renames; the
// caller does after success. A body whose sniffed kind accept refuses deletes the part and returns a *WrongBodyError;
// ErrShort leaves it for a later resume. Returns the final size.
func Fetch(ctx context.Context, open Opener, partPath string, accept func(media.Kind) bool, progress func(done, total int64)) (int64, error) {
	f, err := os.OpenFile(partPath, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return 0, err
	}
	closed := false
	defer func() {
		if !closed {
			f.Close()
		}
	}()
	size, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return 0, err
	}
	// F5a: the validator of the bytes on disk lives beside the part, so a resume, in this run or the next,
	// asks If-Range and a changed file restarts instead of being spliced onto the old head.
	ifr := partPath + ".ifr"
	validator := ""
	if size > 0 {
		if b, err := os.ReadFile(ifr); err == nil {
			validator = string(b)
		}
	}
	var kind media.Kind
	bad := func() (int64, error) { // wrong format: no part file stays
		f.Close()
		closed = true
		os.Remove(partPath)
		os.Remove(ifr)
		return 0, &WrongBodyError{Kind: kind}
	}
	checked, probed, final := false, false, false
	check := func() (bool, error) { // true = magic wrong
		if !checked && size >= headLen {
			head := make([]byte, headLen)
			if _, err := f.ReadAt(head, 0); err != nil {
				return false, err
			}
			checked = true
			kind = media.Sniff(head)
			if !accept(kind) {
				return true, nil
			}
		}
		// F5b: an MP4's codec is read from its head, so a lossless job stops on an AAC/E-AC-3/Opus file
		// after a few KB instead of after the whole download (the sample entry is in the first MB or never)
		if checked && kind == media.MP4 && !probed && (size >= 32<<10 || final) {
			head := make([]byte, min(size, probeMax))
			if _, err := f.ReadAt(head, 0); err != nil {
				return false, err
			}
			k, _, ok := media.MP4Probe(head)
			probed = ok || size >= probeMax || final
			if ok && !accept(k) {
				kind = k
				return true, nil
			}
		}
		return false, nil
	}
	restart := func() error {
		size, checked, probed = 0, false, false
		if err := f.Truncate(0); err != nil {
			return err
		}
		_, err := f.Seek(0, io.SeekStart)
		return err
	}
	if wrong, err := check(); err != nil {
		return 0, err
	} else if wrong {
		return bad()
	}
	finish := func() (int64, error) {
		final = true
		if wrong, err := check(); err != nil {
			return 0, err
		} else if wrong {
			return bad()
		}
		if err := f.Sync(); err != nil {
			return 0, err
		}
		closed = true
		if err := f.Close(); err != nil {
			return 0, err
		}
		os.Remove(ifr)
		if progress != nil {
			progress(size, size)
		}
		return size, nil
	}
	buf := make([]byte, chunk)
	opens := 0
	for attempt := 0; attempt <= resumes; attempt++ {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		st, err := open(freelane.WithIfRange(ctx, validator), size)
		opens++
		var br *freelane.BadRangeError
		if errors.As(err, &br) { // the part is as long as the file, or longer than it
			if size > 0 && br.Size == size {
				return finish()
			}
			if err := restart(); err != nil {
				return 0, err
			}
			continue
		}
		if err != nil {
			var le *freelane.LimitError
			if opens == 1 || ctx.Err() != nil || (errors.As(err, &le) && le.Kind != "rate_limited") {
				return 0, err
			}
			// a resume right after a break: the server may not have freed the stream slot yet
			d := time.Second
			if le != nil && le.RetryAfter > 0 {
				d = min(le.RetryAfter, 30*time.Second)
			}
			if err := pause(ctx, d); err != nil {
				return 0, err
			}
			continue
		}
		if st.Start != size && st.Start != 0 { // an answer from the wrong offset is never written
			st.Body.Close()
			continue
		}
		if st.Start != size { // the source ignored our Range, or If-Range said the file changed: start over
			if err := restart(); err != nil {
				st.Body.Close()
				return 0, err
			}
		}
		if st.Start == 0 && st.Validator != validator { // these bytes' validator, for the next resume
			if validator = st.Validator; validator == "" {
				os.Remove(ifr)
			} else if err := os.WriteFile(ifr, []byte(validator), 0o600); err != nil {
				st.Body.Close()
				return 0, err
			}
		}
		opened := size
		total := st.Total // the whole file's size (Content-Range's, for a 206), -1 if unknown
		body := st.Body
		watch := time.AfterFunc(stallAfter, func() { body.Close() }) // the blocked Read then fails and we resume
		for {
			if err := ctx.Err(); err != nil { // a cancel during the last chunk must not save the file
				st.Body.Close()
				return 0, err
			}
			n, rerr := st.Body.Read(buf)
			watch.Reset(stallAfter)
			if n > 0 {
				if _, werr := f.Write(buf[:n]); werr != nil {
					st.Body.Close()
					return 0, werr
				}
				size += int64(n)
				if wrong, err := check(); err != nil {
					st.Body.Close()
					return 0, err
				} else if wrong {
					st.Body.Close()
					return bad()
				}
				if progress != nil {
					progress(size, total)
				}
			}
			if rerr != nil {
				watch.Stop()
				st.Body.Close() // freed before the next open, or the slot answers rate_limited
				if rerr == io.EOF && (total < 0 || size == total) {
					return finish()
				}
				if rerr == io.EOF && size > opened && size < total {
					// a clean end short of the file: the source serves it in pieces (Amazon /api/audio
					// answers one fragment per request); fetch the next piece without using a resume
					attempt--
					break
				}
				if err := ctx.Err(); err != nil {
					return 0, err
				}
				if size > total && total >= 0 { // longer than announced: start over
					if err := restart(); err != nil {
						return 0, err
					}
				}
				break
			}
		}
	}
	if err := f.Sync(); err != nil {
		return 0, err
	}
	return size, ErrShort
}
