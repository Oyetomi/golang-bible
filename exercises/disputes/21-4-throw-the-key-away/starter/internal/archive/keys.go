package archive

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync"
	"time"
)

// Keys locks texts, so that nobody can read them without a key. Each text has an owner.
// Our owners are disputes. Keep the keys away from the archive, and let only one program
// at a time use a folder of keys.
type Keys struct {
	disk Disk
	now  func() time.Time
	mu   sync.Mutex // two first texts must get the same key
}

// NewKeys returns the keys in d.
func NewKeys(d Disk, now func() time.Time) *Keys { return &Keys{disk: d, now: now} }

// theKey is the name of the file with the key.
const theKey = "all.key" // TODO: one key for the texts of everybody

// Sealed is a text that nobody can read without a key.
type Sealed struct {
	Owner string `json:"owner"`
	Box   []byte `json:"box"` // in JSON it's written in base64
}

var (
	// ErrErased means that the key was thrown away, on purpose and for ever.
	ErrErased = errors.New("the key was thrown away")
	// ErrNoKey means that a key is missing and nobody has thrown it away. Find out why.
	ErrNoKey = errors.New("there's no key")
)

// Seal locks a text, and makes a key when it's the first text.
func (k *Keys) Seal(owner, text string) (Sealed, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	key, err := k.find(owner)
	if err == nil {
		err = k.disk.SyncFolder(".") // a crash may have come just before save did this
	} else if errors.Is(err, ErrNoKey) {
		key = make([]byte, 32)
		rand.Read(key) // never fails: without good random numbers, the program ends
		err = save(k.disk, ".", theKey, key)
	}
	if err != nil {
		return Sealed{}, err
	}
	lock, err := lockFor(key)
	if err != nil {
		return Sealed{}, err
	}
	return Sealed{Owner: owner, Box: lock.Seal(nil, nil, []byte(text), nil)}, nil
}

// Open returns the text in s, or ErrErased.
func (k *Keys) Open(s Sealed) (string, error) {
	key, err := k.find(s.Owner)
	if err != nil {
		return "", err
	}
	lock, err := lockFor(key)
	if err != nil {
		return "", err
	}
	text, err := lock.Open(nil, nil, s.Box, nil)
	if err != nil {
		return "", fmt.Errorf("a text of %s was changed: %w", s.Owner, err)
	}
	return string(text), nil
}

// Erase makes the owner's texts unreadable. After a nil error that's done, and there will
// never be a new text of this owner. After any other, call Erase again.
func (k *Keys) Erase(owner string) error {
	if err := check(owner); err != nil {
		return err
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	// TODO: this is a note that says "erased", and the key is still there.
	return save(k.disk, ".", owner+".erased", []byte(k.now().UTC().Format(time.RFC3339)))
}

// find reads the key for this owner.
func (k *Keys) find(owner string) ([]byte, error) {
	if err := check(owner); err != nil {
		return nil, err
	}
	if _, err := fs.Stat(k.disk.Files(), owner+".erased"); err == nil {
		return nil, fmt.Errorf("%s: %w", owner, ErrErased)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	key, err := fs.ReadFile(k.disk.Files(), theKey)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", owner, ErrNoKey)
	}
	return key, err
}

// check refuses an owner whose name can't be the name of a file everywhere.
func check(owner string) error {
	if owner == "" || strings.Trim(owner, "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-") != "" {
		return fmt.Errorf("%q can't own a key", owner)
	}
	return nil
}

// lockFor returns AES-GCM with this key. It puts new random bytes in front of each text,
// so the same text never looks the same twice, and it notices when a box was changed.
func lockFor(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
