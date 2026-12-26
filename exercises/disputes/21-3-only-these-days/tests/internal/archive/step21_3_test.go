package archive

import (
	"context"
	"fmt"
	"io/fs"
	"iter"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"testing/synctest"
	"time"

	"meridian/internal/messaging"
)

var march1 = time.Date(2027, time.March, 1, 0, 0, 0, 0, time.UTC)

// at returns a moment in March 2027.
func at(day, hour int) time.Time {
	return march1.AddDate(0, 0, day-1).Add(time.Duration(hour) * time.Hour)
}

func record(id string, happened time.Time, subject string) Record {
	return Record{ID: id, Subject: subject, Time: happened, KeptAt: happened.Add(time.Second), Data: []byte(`{}`)}
}

// A shelf is the archive's files, and knows which of them were opened. When gate isn't
// nil, a day's files open only when the test says so.
type shelf struct {
	files  fstest.MapFS
	mu     sync.Mutex
	opened map[string]bool // by folder
	gate   func(folder string)
}

// march puts two events for each of the first days of March on a shelf, one at 9 and one
// at 15 o'clock, each in a file of its own.
func march(t *testing.T, days int) *shelf {
	t.Helper()
	s := &shelf{files: fstest.MapFS{}, opened: map[string]bool{}}
	for d := 1; d <= days; d++ {
		s.put(t, "b", record(fmt.Sprintf("%d-early", d), at(d, 9), "event.a"))
		s.put(t, "a", record(fmt.Sprintf("%d-late", d), at(d, 15), "event.b"))
	}
	return s
}

func (s *shelf) put(t *testing.T, name string, records ...Record) {
	t.Helper()
	content, err := pack(records)
	if err != nil {
		t.Fatal(err)
	}
	s.files[folderOf(records[0].Time)+"/"+name+ending] = &fstest.MapFile{Data: content, Mode: 0o644}
}

func (s *shelf) Open(name string) (fs.File, error) {
	if folder, file, ok := strings.Cut(name, "/"); ok && strings.HasSuffix(file, ending) {
		s.mu.Lock()
		first := !s.opened[folder]
		s.opened[folder] = true
		gate := s.gate
		s.mu.Unlock()
		if first && gate != nil {
			gate(folder)
		}
	}
	return s.files.Open(name)
}

func (s *shelf) days() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var days []string
	for day := range s.opened {
		days = append(days, strings.TrimPrefix(day, "day=2027-"))
	}
	slices.Sort(days)
	return days
}

func idsOf(t *testing.T, events iter.Seq2[Record, error]) []string {
	t.Helper()
	var ids []string
	for r, err := range events {
		if err != nil {
			t.Fatalf("Read: %v", err)
		}
		ids = append(ids, r.ID)
	}
	return ids
}

func TestRead(t *testing.T) {
	t.Run("the events come in the order in which they happened", func(t *testing.T) {
		want := []string{"1-early", "1-late", "2-early", "2-late", "3-early", "3-late"}
		if got := idsOf(t, New(march(t, 3), 2).Read(t.Context(), at(1, 0), at(4, 0))); !slices.Equal(got, want) {
			t.Errorf("Read handed out %v; want %v", got, want)
		}
	})
	t.Run("from is part of the span and to isn't", func(t *testing.T) {
		want := []string{"2-early", "2-late", "3-early"}
		if got := idsOf(t, New(march(t, 5), 2).Read(t.Context(), at(2, 9), at(3, 15))); !slices.Equal(got, want) {
			t.Errorf("from 2 March 09:00 to 3 March 15:00, Read handed out %v; want %v", got, want)
		}
	})
	t.Run("only the folders of the days in question are opened", func(t *testing.T) {
		s := march(t, 30)
		idsOf(t, New(s, 4).Read(t.Context(), at(10, 0), at(13, 0)))
		if want := []string{"03-10", "03-11", "03-12"}; !slices.Equal(s.days(), want) {
			t.Errorf("the question was about 10 to 12 March, and Read opened files of %v", s.days())
		}
	})
	t.Run("an event that was written twice comes once", func(t *testing.T) {
		s := march(t, 1)
		s.put(t, "c", record("1-early", at(1, 9), "event.a"))
		if got := idsOf(t, New(s, 1).Read(t.Context(), at(1, 0), at(2, 0))); len(got) != 2 {
			t.Errorf("the files have 1-early twice and 1-late once, and Read handed out %v", got)
		}
	})
	t.Run("with subjects, only those come", func(t *testing.T) {
		if got := idsOf(t, New(march(t, 2), 1).Read(t.Context(), at(1, 0), at(3, 0), "event.b")); !slices.Equal(got, []string{"1-late", "2-late"}) {
			t.Errorf("asked for event.b, Read handed out %v; want [1-late 2-late]", got)
		}
	})
	t.Run("four days are read at the same time, and a fifth waits until the first is handed out", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			s, open := march(t, 10), make(chan struct{})
			s.gate = func(string) { <-open }
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			next, stop := iter.Pull2(New(s, 4).Read(ctx, at(1, 0), at(11, 0)))
			defer stop()
			got := make(chan string)
			go func() {
				for r, _, ok := next(); ok; r, _, ok = next() {
					got <- r.ID
				}
				close(got)
			}()
			synctest.Wait() // until nobody can do anything more without the test
			if n := len(s.days()); n != 4 {
				t.Errorf("4 days may be read at once, and none has finished. Read has opened %d: %v", n, s.days())
			}
			close(open)
			synctest.Wait()
			if n := len(s.days()); n > 4 {
				t.Errorf("nobody has taken an event yet, and Read has opened %d days; want 4, or a year fills the memory", n)
			}
			for i := 1; i <= 20; i++ {
				<-got
				synctest.Wait()
				if day, n := (i+1)/2, len(s.days()); n > day+4 {
					t.Fatalf("the reader is at day %d, and Read has opened %d days; want at most 4 more", day, n)
				}
			}
			for range got {
			}
		})
	})
	t.Run("the order holds, also when the first day takes longest", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			s := march(t, 3)
			s.gate = func(folder string) {
				if strings.HasSuffix(folder, "01") {
					time.Sleep(time.Minute)
				}
			}
			got := idsOf(t, New(s, 3).Read(t.Context(), at(1, 0), at(4, 0)))
			if want := []string{"1-early", "1-late", "2-early", "2-late", "3-early", "3-late"}; !slices.Equal(got, want) {
				t.Errorf("1 March took a minute, and the others no time. Read handed out %v; want %v", got, want)
			}
		})
	})
	t.Run("whoever has seen enough can stop", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			s := march(t, 30)
			for range New(s, 3).Read(t.Context(), at(1, 0), at(31, 0)) {
				break
			}
			synctest.Wait()
			if n := len(s.days()); n > 3 {
				t.Errorf("the loop ended at the first event, and Read opened %d days; want 3 at most", n)
			}
		})
	})
	t.Run("a file that was cut off is an error that names it, and not a shorter answer", func(t *testing.T) {
		s := march(t, 3)
		broken := s.files["day=2027-03-02/a"+ending]
		broken.Data = broken.Data[:len(broken.Data)/2]
		var ids []string
		var failed error
		for r, err := range New(s, 3).Read(t.Context(), at(1, 0), at(4, 0)) {
			if err != nil {
				failed = err
				break
			}
			ids = append(ids, r.ID)
		}
		if failed == nil || !strings.Contains(failed.Error(), "day=2027-03-02/a") {
			t.Errorf("half of the file day=2027-03-02/a%s is gone. Read handed out %v and the error %v; want an error with its name", ending, ids, failed)
		}
		if !slices.Equal(ids, []string{"1-early", "1-late"}) {
			t.Errorf("before the error, Read handed out %v; want the two events of 1 March", ids)
		}
	})
}

const march1Folder = "day=2027-03-01"

func TestMerge(t *testing.T) {
	fill := func(t *testing.T) *testDisk {
		d := newTestDisk()
		for _, r := range []Record{record("a", at(24, 9), "x"), record("b", at(24, 8), "x"), record("a", at(24, 9), "x"), record("c", at(25, 7), "x")} {
			if err := saveRecords(d, folderOf(r.Time), []Record{r}); err != nil {
				t.Fatal(err)
			}
		}
		return d
	}
	read := func(t *testing.T, d *testDisk) []string {
		return idsOf(t, New(d.Files(), 2).Read(t.Context(), at(1, 0), at(31, 0)))
	}
	want := []string{"b", "a", "c"}

	t.Run("each past day becomes one file, and today stays as it is", func(t *testing.T) {
		d := fill(t)
		if err := Merge(t.Context(), d, at(25, 12)); err != nil {
			t.Fatal(err)
		}
		if got := read(t, d); !slices.Equal(got, want) || len(d.shown()) != 2 {
			t.Errorf("after Merge there are %d files with %v; want 2 with %v", len(d.shown()), got, want)
		}
	})
	t.Run("the power goes at any moment: no event is lost, and none comes twice", func(t *testing.T) {
		for cut := 1; ; cut++ {
			d := fill(t)
			d.cut = len(d.steps) + cut
			err := Merge(t.Context(), d, at(25, 12))
			for _, left := range d.afterPowerCut() {
				if got := read(t, left); !slices.Equal(got, want) {
					t.Fatalf("%s\nAfter the restart, Read hands out %v; want %v", d.story(), got, want)
				}
			}
			if !d.out {
				if err != nil {
					t.Errorf("Merge returned %v", err)
				}
				return
			}
		}
	})
	t.Run("somebody who reads during Merge misses nothing", func(t *testing.T) {
		d := fill(t)
		d.look = func(step string) {
			if got := read(t, d); !slices.Equal(got, want) {
				t.Errorf("after %q, Read hands out %v; want %v", step, got, want)
			}
		}
		if err := Merge(t.Context(), d, at(25, 12)); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("a file that Merge takes away while somebody reads makes them look again", func(t *testing.T) {
		s := march(t, 1)
		s.gate = func(string) { // after the list was made, and before a file was opened
			s.gate = nil
			delete(s.files, march1Folder+"/a"+ending)
			delete(s.files, march1Folder+"/b"+ending)
			s.put(t, "c", record("1-early", at(1, 9), "event.a"), record("1-late", at(1, 15), "event.b"))
		}
		if got := idsOf(t, New(s, 1).Read(t.Context(), at(1, 0), at(2, 0))); !slices.Equal(got, []string{"1-early", "1-late"}) {
			t.Errorf("Read handed out %v; want [1-early 1-late]", got)
		}
	})
	t.Run("a day without files gives nothing", func(t *testing.T) {
		if err := Merge(t.Context(), newTestDisk(), at(25, 12)); err != nil {
			t.Errorf("Merge of an empty archive returned %v", err)
		}
	})
}

func TestReplay(t *testing.T) {
	t.Run("the handler gets each event with its old id and time, and no more than 10 in a second", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			var got []string
			start := time.Now()
			done, err := Replay(t.Context(), New(march(t, 10), 2).Read(t.Context(), at(1, 0), at(11, 0)), 10,
				func(_ context.Context, m messaging.Message) error {
					got = append(got, m.ID+" "+m.Time.Format("15:04"))
					return nil
				})
			if err != nil || done != 20 || got[0] != "1-early 09:00" || got[19] != "10-late 15:00" {
				t.Errorf("Replay did %d events with the error %v: %v", done, err, got)
			}
			if took := time.Since(start); took < 1900*time.Millisecond {
				t.Errorf("20 events with 10 in a second took %v; want about 2 seconds", took)
			}
		})
	})
	t.Run("it stops at the first event that the handler can't deal with", func(t *testing.T) {
		done, err := Replay(t.Context(), New(march(t, 3), 2).Read(t.Context(), at(1, 0), at(4, 0)), 1000,
			func(_ context.Context, m messaging.Message) error {
				if m.ID == "2-early" {
					return fs.ErrPermission
				}
				return nil
			})
		if done != 2 || err == nil || !strings.Contains(err.Error(), "2-early") {
			t.Errorf("the third event failed. Replay did %d and returned %v; want 2 done, and an error that names 2-early", done, err)
		}
	})
	t.Run("a handler with the Silent publisher can't tell anybody", func(t *testing.T) {
		if err := (Silent{}).Publish(t.Context(), messaging.Message{Subject: "command.notify.mail"}); err == nil {
			t.Error("Silent published a command")
		}
	})
}

func TestImport(t *testing.T) {
	d := newTestDisk()
	old := []Record{record("import-D-9", at(24, 9), "x"), record("import-D-3", at(24, 9), "x")}
	for range 2 { // somebody runs it again
		if err := Import(d, "rows of 24 March", at(26, 9), old); err != nil {
			t.Fatal(err)
		}
	}
	var got []string
	for r, err := range New(d.Files(), 1).Read(t.Context(), at(1, 0), at(31, 0)) {
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, r.ID+" from "+r.Imported)
	}
	if want := []string{"import-D-3 from rows of 24 March", "import-D-9 from rows of 24 March"}; !slices.Equal(got, want) {
		t.Errorf("after the same import twice, Read hands out %v; want %v", got, want)
	}
}

func TestCount(t *testing.T) {
	kept, err := New(march(t, 2), 1).Count(t.Context(), at(1, 0), at(3, 0))
	if err != nil {
		t.Fatal(err)
	}
	published := Counts{}
	for _, happened := range []time.Time{at(1, 9), at(2, 9), at(2, 10)} {
		published.Add(happened, "event.a")
	}
	published.Add(at(1, 15), "event.b")
	published.Add(at(2, 15), "event.b")
	if got, want := Differ(published, kept), []string{"2027-03-02 event.a: 2 published, 1 kept"}; !slices.Equal(got, want) {
		t.Errorf("Differ says %q; want %q", got, want)
	}
}
