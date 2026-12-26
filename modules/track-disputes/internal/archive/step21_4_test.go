package archive

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"strings"
	"testing"
	"time"
)

const (
	courier = "delivered 20 February to R. Okafor, 14 Harbour Street, Flat 3, signed for"
	photo   = "a photo of the parcel at the door of 9 Mill Lane"
)

func may() time.Time { return time.Date(2027, time.May, 3, 9, 0, 0, 0, time.UTC) }

func seal(t *testing.T, k *Keys, owner, text string) Sealed {
	t.Helper()
	s, err := k.Seal(owner, text)
	if err != nil {
		t.Fatalf("Seal(%q) returned %v", owner, err)
	}
	return s
}

func wantText(t *testing.T, k *Keys, s Sealed, want string) {
	t.Helper()
	if got, err := k.Open(s); err != nil || got != want {
		t.Errorf("Open for %s returned %q and the error %v; want %q", s.Owner, got, err, want)
	}
}

func TestKeys(t *testing.T) {
	t.Run("a sealed text comes back, also from a file and after a restart", func(t *testing.T) {
		d := newTestDisk()
		line, err := json.Marshal(seal(t, NewKeys(d, may), "D-17", courier))
		if err != nil {
			t.Fatal(err)
		}
		var s Sealed
		if err := json.Unmarshal(line, &s); err != nil {
			t.Fatal(err)
		}
		wantText(t, NewKeys(d, may), s, courier)
	})
	t.Run("the box doesn't show the text, and looks different each time", func(t *testing.T) {
		k := NewKeys(newTestDisk(), may)
		a, b := seal(t, k, "D-17", courier), seal(t, k, "D-17", courier)
		if bytes.Contains(a.Box, []byte("Okafor")) {
			t.Errorf("the box has the name in it: %q", a.Box)
		}
		if bytes.Equal(a.Box, b.Box) {
			t.Error("the same text was sealed twice, and both boxes have the same bytes")
		}
	})
	t.Run("after Erase, the texts of that owner can't be read", func(t *testing.T) {
		d := newTestDisk()
		k := NewKeys(d, may)
		s, other := seal(t, k, "D-17", courier), seal(t, k, "D-18", photo)
		if err := k.Erase("D-17"); err != nil {
			t.Fatalf("Erase returned %v", err)
		}
		for name, k := range map[string]*Keys{"right away": k, "after a restart": NewKeys(d, may)} {
			if got, err := k.Open(s); !errors.Is(err, ErrErased) || got != "" {
				t.Errorf("D-17 was erased. %s, Open returned %q and the error %v; want no text and ErrErased", name, got, err)
			}
			wantText(t, k, other, photo)
		}
	})
	t.Run("nothing that is left in the folder opens the box", func(t *testing.T) {
		d := newTestDisk()
		k := NewKeys(d, may)
		s := seal(t, k, "D-17", courier)
		seal(t, k, "D-18", photo)
		if err := k.Erase("D-17"); err != nil {
			t.Fatal(err)
		}
		entries, err := fs.ReadDir(d.Files(), ".")
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			key, err := fs.ReadFile(d.Files(), e.Name())
			if err != nil || len(key) != 32 {
				continue
			}
			lock, err := lockFor(key)
			if err != nil {
				t.Fatal(err)
			}
			if text, err := lock.Open(nil, nil, s.Box, nil); err == nil {
				t.Errorf("D-17 was erased, and the file %s still opens its text: %q", e.Name(), text)
			}
		}
	})
	t.Run("whoever was erased never gets a new key", func(t *testing.T) {
		k := NewKeys(newTestDisk(), may)
		seal(t, k, "D-17", courier)
		if err := k.Erase("D-17"); err != nil {
			t.Fatal(err)
		}
		if _, err := k.Seal("D-17", "a letter that came late"); !errors.Is(err, ErrErased) {
			t.Errorf("D-17 was erased, and Seal returned the error %v; want ErrErased", err)
		}
	})
	t.Run("a key that's missing for no reason is something else", func(t *testing.T) {
		s := seal(t, NewKeys(newTestDisk(), may), "D-17", courier)
		if _, err := NewKeys(newTestDisk(), may).Open(s); !errors.Is(err, ErrNoKey) || errors.Is(err, ErrErased) {
			t.Errorf("the folder of keys is empty, and nobody was erased. Open returned %v; want ErrNoKey", err)
		}
	})
	t.Run("a box that was changed is refused", func(t *testing.T) {
		k := NewKeys(newTestDisk(), may)
		s := seal(t, k, "D-17", courier)
		s.Box[len(s.Box)/2] ^= 1
		if got, err := k.Open(s); err == nil || errors.Is(err, ErrErased) {
			t.Errorf("one bit in the box has changed. Open returned %q and the error %v; want an error that isn't ErrErased", got, err)
		}
	})
	t.Run("the power goes during Erase: a yes holds, and after a no a second try works", func(t *testing.T) {
		for cut := 1; ; cut++ {
			d := newTestDisk()
			s := seal(t, NewKeys(d, may), "D-17", courier)
			d.cut = len(d.steps) + cut
			first := NewKeys(d, may).Erase("D-17")
			for _, left := range d.afterPowerCut() {
				k := NewKeys(left, may)
				if text, err := k.Open(s); first == nil && !errors.Is(err, ErrErased) {
					t.Fatalf("%s\nErase returned nil. After the restart, Open returns %q and the error %v", d.story(), text, err)
				}
				if first == nil {
					continue
				}
				if err := k.Erase("D-17"); err != nil {
					t.Fatalf("%s\nAfter the restart, Erase returns %v", d.story(), err)
				}
				if text, err := k.Open(s); !errors.Is(err, ErrErased) {
					t.Fatalf("%s\nAfter the restart and a second Erase, Open returns %q and the error %v", d.story(), text, err)
				}
			}
			if !d.out {
				return
			}
		}
	})
	t.Run("the power goes while the first text is sealed: a text that was sealed can be opened", func(t *testing.T) {
		for cut := 1; ; cut++ {
			d := newTestDisk()
			d.cut = cut
			s, err := NewKeys(d, may).Seal("D-17", courier)
			for _, left := range d.afterPowerCut() {
				k := NewKeys(left, may)
				if err == nil {
					wantText(t, k, s, courier)
				}
				wantText(t, k, seal(t, k, "D-17", photo), photo)
			}
			if !d.out || t.Failed() {
				return
			}
		}
	})
	t.Run("an owner's name can't lead out of the folder", func(t *testing.T) {
		k := NewKeys(newTestDisk(), may)
		for _, owner := range []string{"", "../D-17", "d-17", "D 17"} {
			if _, err := k.Seal(owner, photo); err == nil || !strings.Contains(err.Error(), "own a key") {
				t.Errorf("Seal(%q) returned the error %v; want a refusal", owner, err)
			}
		}
	})
}
