package direct

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/anandprtp/Antra/desktop/internal/format"
	"github.com/anandprtp/Antra/desktop/internal/meta"
	"github.com/anandprtp/Antra/desktop/internal/slskd"
)

// fakeSlskd answers the slskd API calls the source makes. A transfer from "bad" is rejected; any other
// succeeds on the second poll, after the file is written where slskd would put it.
type fakeSlskd struct {
	mu        sync.Mutex
	dir       string
	responses []slskd.Response
	deleted   []string
	cancelled []string
	enqueued  []string
	polls     map[string]int
	files     map[string]slskd.File
	unsaved   int  // the first N responses reads come back empty, as while slskd is still saving a stopped search
	early     bool // the search was deleted while its responses were still unsaved
	gradual   bool // a transfer is queued (#3), then half done, then finished
}

func (f *fakeSlskd) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Header.Get("X-API-Key") != "k" {
		w.WriteHeader(401)
		return
	}
	p := strings.TrimPrefix(r.URL.Path, "/api/v0")
	seg := strings.Split(strings.Trim(p, "/"), "/")
	switch {
	case r.Method == "POST" && p == "/searches":
		w.WriteHeader(200)
	case r.Method == "GET" && seg[0] == "searches" && len(seg) == 2:
		json.NewEncoder(w).Encode(slskd.SearchState{IsComplete: true, ResponseCount: len(f.responses)})
	case r.Method == "GET" && seg[0] == "searches" && len(seg) == 3:
		if f.unsaved > 0 {
			f.unsaved--
			w.Write([]byte("[]"))
			return
		}
		json.NewEncoder(w).Encode(f.responses)
	case r.Method == "DELETE" && seg[0] == "searches":
		f.early = f.early || f.unsaved > 0
		f.deleted = append(f.deleted, seg[1])
	case r.Method == "POST" && seg[0] == "transfers":
		var body []slskd.File
		json.NewDecoder(r.Body).Decode(&body)
		user := seg[2]
		f.enqueued = append(f.enqueued, user)
		f.files[user] = body[0]
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(map[string]any{"enqueued": []slskd.Transfer{{ID: "t-" + user, Username: user, Filename: body[0].Filename}}})
	case r.Method == "GET" && seg[0] == "transfers":
		user := seg[2]
		f.polls[user]++
		st, done, place := "Queued, Remotely", int64(0), (*int)(nil)
		file := f.files[user]
		switch {
		case f.gradual && f.polls[user] == 1:
			place = new(int)
			*place = 3
		case f.gradual && f.polls[user] == 2:
			st, done = "InProgress", file.Size/2
		}
		if user == "bad" {
			st = "Completed, Rejected"
		} else if f.polls[user] > 1 && !(f.gradual && f.polls[user] == 2) {
			parts := split(file.Filename)
			d := filepath.Join(f.dir, parts[len(parts)-2])
			os.MkdirAll(d, 0o755)
			os.WriteFile(filepath.Join(d, parts[len(parts)-1]), []byte(strings.Repeat("x", int(file.Size))), 0o644)
			st = "Completed, Succeeded"
		}
		json.NewEncoder(w).Encode(slskd.Transfer{ID: seg[3], Username: user, State: st, BytesTransferred: done, PlaceInQueue: place})
	case r.Method == "DELETE" && seg[0] == "transfers":
		f.cancelled = append(f.cancelled, seg[2])
	default:
		w.WriteHeader(404)
	}
}

func fastSoulseek(get func(ctx context.Context) (*slskd.Client, string, error)) *Soulseek {
	s := NewSoulseek(get)
	s.poll, s.settle, s.searchMax, s.queueMax, s.stallMax, s.totalMax, s.saveMax = 10*time.Millisecond, 0, time.Second, time.Second, time.Second, 5*time.Second, time.Second
	return s
}

func TestSoulseekPicksMatchesAndFallsBack(t *testing.T) {
	file := func(name string, length, depth int, size int64) slskd.File {
		return slskd.File{Filename: name, Size: size, Length: length, BitDepth: depth, SampleRate: 44100}
	}
	fk := &fakeSlskd{dir: t.TempDir(), polls: map[string]int{}, files: map[string]slskd.File{}, responses: []slskd.Response{
		{Username: "slow", QueueLength: 50, Files: []slskd.File{file(`Music\Daft Punk\Discovery\01 - One More Time.flac`, 320, 16, 100)}},
		{Username: "bad", HasFreeUploadSlot: true, Files: []slskd.File{file(`@@x\Daft Punk - Discovery (2001)\01. Daft Punk - One More Time.flac`, 321, 24, 200)}},
		{Username: "good", HasFreeUploadSlot: true, QueueLength: 1, Files: []slskd.File{file(`D:/Share/Daft Punk/Discovery [24-96]/01 One More Time.flac`, 320, 24, 300)}},
		{Username: "drum", HasFreeUploadSlot: true, Files: []slskd.File{file(`Daft Punk\Discovery (Drumless Edition)\01 - One More Time.flac`, 320, 24, 9)}},
		{Username: "live", HasFreeUploadSlot: true, Files: []slskd.File{file(`Daft Punk\Alive 2007 (Live)\01 - One More Time.flac`, 320, 24, 9)}},
		{Username: "kara", HasFreeUploadSlot: true, Files: []slskd.File{file(`Karaoke\Daft Punk\One More Time (Karaoke Version).flac`, 320, 24, 1)}},
		{Username: "wrong", HasFreeUploadSlot: true, Files: []slskd.File{file(`Other Band\Hits\01 - One More Time.flac`, 320, 24, 1)}},
		{Username: "mp3", HasFreeUploadSlot: true, Files: []slskd.File{{Filename: `Daft Punk\Discovery\01 - One More Time.mp3`, Size: 1, Length: 320, BitRate: 320}}},
		{Username: "short", HasFreeUploadSlot: true, Files: []slskd.File{file(`Daft Punk\Discovery\01 - One More Time.flac`, 200, 24, 1)}},
	}}
	srv := httptest.NewServer(fk)
	defer srv.Close()
	c := slskd.NewClient(srv.URL, "k")
	s := fastSoulseek(func(context.Context) (*slskd.Client, string, error) { return c, fk.dir, nil })
	tr := meta.Track{Title: "One More Time", Artists: []string{"Daft Punk"}, Album: "Discovery", DurationMs: 320_000}

	rs, err := s.Search(context.Background(), tr, format.FLAC)
	if err != nil || len(rs) != 1 {
		t.Fatalf("search: %v %v", rs, err)
	}
	if rs[0].Extra["user"] != "bad" {
		t.Fatalf("best = %s, want the free 24-bit peer with no queue", rs[0].Extra["user"])
	}
	if alts := s.alts[rs[0].ID]; len(alts) != 2 || alts[0].user != "good" || alts[1].user != "slow" {
		t.Fatalf("fallbacks: %+v", alts)
	}
	if len(fk.deleted) != 1 {
		t.Fatalf("search not deleted from slskd: %v", fk.deleted)
	}

	st, err := s.Open(context.Background(), rs[0], 50)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	b, _ := io.ReadAll(st.Body)
	if len(b) != 300 || st.Start != 0 || st.Total != 300 {
		t.Fatalf("got %d bytes start %d total %d: want the fallback file from 0", len(b), st.Start, st.Total)
	}
	st.Body.Close()
	if left, _ := os.ReadDir(fk.dir); len(left) != 0 {
		t.Fatalf("slskd's copy left behind: %v", left)
	}
	if strings.Join(fk.enqueued, ",") != "bad,good" || strings.Join(fk.cancelled, ",") != "bad,good" {
		t.Fatalf("enqueued %v cancelled %v", fk.enqueued, fk.cancelled)
	}
}

// QA301-B2: slskd reports a stopped search complete before its responses are saved. The source waits for
// them instead of reading an empty list ("no match") and deleting the search mid-save.
func TestSoulseekWaitsForSavedResponses(t *testing.T) {
	fk := &fakeSlskd{dir: t.TempDir(), polls: map[string]int{}, files: map[string]slskd.File{}, unsaved: 3, responses: []slskd.Response{
		{Username: "good", HasFreeUploadSlot: true, Files: []slskd.File{{Filename: `Daft Punk\Discovery\01 - One More Time.flac`,
			Size: 300, Length: 320, BitDepth: 16, SampleRate: 44100}}},
	}}
	srv := httptest.NewServer(fk)
	defer srv.Close()
	c := slskd.NewClient(srv.URL, "k")
	s := fastSoulseek(func(context.Context) (*slskd.Client, string, error) { return c, fk.dir, nil })
	tr := meta.Track{Title: "One More Time", Artists: []string{"Daft Punk"}, Album: "Discovery", DurationMs: 320_000}
	rs, err := s.Search(context.Background(), tr, format.FLAC)
	if err != nil || len(rs) != 1 {
		t.Fatalf("search: %v %v", rs, err)
	}
	if fk.early || len(fk.deleted) != 1 {
		t.Fatalf("deleted %v, while unsaved %v", fk.deleted, fk.early)
	}
}

// QA301-B3: the peer transfer is reported while it runs: the upload-queue place, then the bytes.
func TestSoulseekReportsPeerTransfer(t *testing.T) {
	fk := &fakeSlskd{dir: t.TempDir(), polls: map[string]int{}, files: map[string]slskd.File{}, gradual: true, responses: []slskd.Response{
		{Username: "good", HasFreeUploadSlot: true, Files: []slskd.File{{Filename: `Daft Punk\Discovery\01 - One More Time.flac`,
			Size: 300, Length: 320, BitDepth: 16, SampleRate: 44100}}},
	}}
	srv := httptest.NewServer(fk)
	defer srv.Close()
	c := slskd.NewClient(srv.URL, "k")
	s := fastSoulseek(func(context.Context) (*slskd.Client, string, error) { return c, fk.dir, nil })
	tr := meta.Track{Title: "One More Time", Artists: []string{"Daft Punk"}, Album: "Discovery", DurationMs: 320_000}
	rs, err := s.Search(context.Background(), tr, format.FLAC)
	if err != nil || len(rs) != 1 {
		t.Fatalf("search: %v %v", rs, err)
	}
	var log []string
	ctx := WithPeerReport(context.Background(), PeerReport{
		Queued:   func(peer string, place int) { log = append(log, fmt.Sprintf("queued %s #%d", peer, place)) },
		Progress: func(d, tot int64) { log = append(log, fmt.Sprintf("%d/%d", d, tot)) },
	})
	st, err := s.Open(ctx, rs[0], 0)
	if err != nil {
		t.Fatal(err)
	}
	st.Body.Close()
	if strings.Join(log, ", ") != "queued good #3, 150/300" {
		t.Fatalf("reports: %v", log)
	}
}

func TestSoulseekPathParsing(t *testing.T) {
	tr := meta.Track{Title: "Bohemian Rhapsody", Artists: []string{"Queen"}, Album: "A Night at the Opera"}
	for path, want := range map[string]string{
		`Music\Queen\A Night at the Opera\11 - Bohemian Rhapsody.flac`:                   "Bohemian Rhapsody|Queen",
		`/home/x/Queen - A Night at the Opera (1975)/11. Queen - Bohemian Rhapsody.flac`: "Bohemian Rhapsody|Queen",
		`share/Various/Hits/1-11 Bohemian Rhapsody.flac`:                                 "Bohemian Rhapsody|Various",
		`Queen - A Night at the Opera - 11 - Bohemian Rhapsody.flac`:                     "Bohemian Rhapsody|Queen",
	} {
		c := candidate(tr, slskd.File{Filename: path})
		if got := c.Title + "|" + strings.Join(c.Artists, ","); got != want {
			t.Errorf("%s: %s, want %s", path, got, want)
		}
	}
	if q := slskQueries(meta.Track{Title: "Song (feat. X) - 2011 Remaster", Artists: []string{"AC/DC"}, Album: "Back in Black"}); strings.Join(q, ";") != "ac dc song;ac dc back in black" {
		t.Errorf("queries: %q", q)
	}
}

func TestSoulseekSkipsVinylRips(t *testing.T) { // QA O10: an upgrade took a vinyl transfer
	for name, want := range map[string]bool{
		`Music\Daft Punk\Discovery (2001) [Vinyl 24-96]\04 Harder.flac`: false,
		`Music\Daft Punk - Discovery (LP-Rip 24bit)\04 Harder.flac`:     false,
		`Music\Daft Punk - Discovery [needle drop]\04 Harder.flac`:      false,
		`Music\Daft Punk\Discovery (2001) [WEB 24-96]\04 Harder.flac`:   true,
		`Music\Vinylmania\04 Harder.flac`:                               true,
	} {
		if got := usable(format.FLAC24, slskd.File{Filename: name}); got != want {
			t.Errorf("%s: usable %v, want %v", name, got, want)
		}
	}
}
