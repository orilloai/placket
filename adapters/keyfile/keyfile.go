// Package keyfile reads and writes key files: an Ed25519 seed, 32 bytes, as 64 lowercase hex digits
// and a line feed, in a file of mode 0600. A key file is a door format, not a frozen one: no receipt
// carries it and no verifier reads it. A mediator's key file holds its pair: the ML-DSA-87 key's
// seed is derived from the file's seed (ParsePair).
//
// A seed never leaves this package but as a signing.Key or a signing.Pair, each of which prints as a
// fixed text (secrets-never-print), and no error of this package holds a byte of the file.
package keyfile

import (
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/orilloai/placket/adapters/internal/lines"
	"github.com/orilloai/placket/core/signing"
)

// Code says why a key file could not be read or written.
type Code string

// The codes of Error.
const (
	// CodeKey: the file is not one seed of 32 bytes as 64 lowercase hex digits and a line feed.
	CodeKey Code = "key"
	// CodeRead: the file could not be read.
	CodeRead Code = "key-read"
	// CodeExists: a key file is already there; it is never overwritten.
	CodeExists Code = "key-exists"
	// CodeWrite: the file could not be written.
	CodeWrite Code = "key-write"
	// CodeMode: the key file can be read or written by others (any of mode 0077 is set), or another
	// user owns it (keys-on-disk).
	CodeMode Code = "key-mode"
)

// Error is a key file that could not be read or written. It names the code only.
type Error struct{ Code Code }

func (e *Error) Error() string { return "keyfile: " + string(e.Code) }

// seedBytes is the length of an Ed25519 seed (RFC 8032).
const seedBytes = 32

// Parse reads a key file's bytes: 64 lowercase hex digits and a line feed, and nothing else.
func Parse(b []byte) (signing.Key, error) {
	seed, err := parseSeed(b)
	if err != nil {
		return signing.Key{}, err
	}
	defer clear(seed)
	k, err := signing.NewKey(seed)
	if err != nil {
		return signing.Key{}, &Error{Code: CodeKey}
	}
	return k, nil
}

// parseSeed reads a key file's seed: 64 lowercase hex digits and a line feed, and nothing else.
func parseSeed(b []byte) ([]byte, error) {
	if len(b) != 2*seedBytes+1 || b[2*seedBytes] != '\n' {
		return nil, &Error{Code: CodeKey}
	}
	for _, c := range b[:2*seedBytes] {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return nil, &Error{Code: CodeKey}
		}
	}
	seed := make([]byte, seedBytes)
	if _, err := hex.Decode(seed, b[:2*seedBytes]); err != nil {
		return nil, &Error{Code: CodeKey}
	}
	return seed, nil
}

// mlInfo is HKDF's info for the ML-DSA-87 seed of a mediator's pair, derived from its key file's
// seed (docs/adr/0017-two-signatures-on-every-receipt.md).
const mlInfo = "placket ml-dsa-87 seed"

// ParsePair reads a key file's bytes as a mediator's pair (signing-5): the Ed25519 key of its seed,
// and the ML-DSA-87 key whose seed is HKDF-SHA-256 of that seed, with no salt and the info
// "placket ml-dsa-87 seed", 32 bytes (RFC 5869). One file holds the pair, so the two keys change
// together.
func ParsePair(b []byte) (signing.Pair, error) {
	seed, err := parseSeed(b)
	if err != nil {
		return signing.Pair{}, err
	}
	defer clear(seed)
	ed, err := signing.NewKey(seed)
	if err != nil {
		return signing.Pair{}, &Error{Code: CodeKey}
	}
	mlSeed, err := hkdf.Key(sha256.New, seed, nil, mlInfo, seedBytes)
	if err != nil {
		return signing.Pair{}, &Error{Code: CodeKey}
	}
	defer clear(mlSeed)
	ml, err := signing.NewMLDSAKey(mlSeed)
	if err != nil {
		return signing.Pair{}, &Error{Code: CodeKey}
	}
	p, err := signing.NewPair(ed, ml)
	if err != nil {
		return signing.Pair{}, &Error{Code: CodeKey}
	}
	return p, nil
}

// maxFile is the most Read reads of a key file. A key file is 65 bytes; anything longer is refused
// as CodeKey without reading it all.
const maxFile = 4 << 10

// getuid is os.Getuid, a variable so a test can show the owner check.
var getuid = os.Getuid

// ReadPair reads the key file at path as a mediator's pair, as Read reads it and ParsePair parses
// it.
func ReadPair(path string) (signing.Pair, error) {
	b, err := readPrivate(path)
	defer clear(b)
	if err != nil {
		return signing.Pair{}, err
	}
	return ParsePair(b)
}

// Read reads the key file at path. It follows a symbolic link and checks the file it reaches: a file
// that is not regular is CodeRead, and one whose mode lets others read or write it, or that another
// user owns, is CodeMode (keys-on-disk). It opens the file as lines.Open does, which checks the path
// before it opens it, so a FIFO or a device never holds it, and checks the file it opened again, so a
// swap in between is refused.
func Read(path string) (signing.Key, error) {
	b, err := readPrivate(path)
	defer clear(b)
	if err != nil {
		return signing.Key{}, err
	}
	return Parse(b)
}

// readPrivate reads at most maxFile bytes of the key file at path, as Read describes.
func readPrivate(path string) ([]byte, error) {
	f, err := lines.Open(path)
	if err != nil {
		return nil, &Error{Code: CodeRead}
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil {
		return nil, &Error{Code: CodeRead}
	}
	if err := private(opened); err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFile))
	if err != nil {
		clear(b)
		return nil, &Error{Code: CodeRead}
	}
	return b, nil
}

// private refuses a file that is not regular (CodeRead), or that lines.Private refuses: one that
// others may read or write, or that another user owns (CodeMode).
func private(fi fs.FileInfo) error {
	if !fi.Mode().IsRegular() {
		return &Error{Code: CodeRead}
	}
	if !lines.Private(fi, getuid()) {
		return &Error{Code: CodeMode}
	}
	return nil
}

// Reference returns the actor reference of the key in the file at path (signing-1).
func Reference(path string) (string, error) {
	k, err := Read(path)
	if err != nil {
		return "", err
	}
	return k.Reference(), nil
}

// New writes a new key file at path, mode 0600, from 32 bytes of rand, and returns the key. An
// existing file is never overwritten (CodeExists), and a write that fails leaves no file (CodeWrite).
func New(path string, rand io.Reader) (signing.Key, error) {
	seed := make([]byte, seedBytes)
	defer clear(seed)
	if _, err := io.ReadFull(rand, seed); err != nil {
		return signing.Key{}, &Error{Code: CodeWrite}
	}
	k, err := signing.NewKey(seed)
	if err != nil {
		return signing.Key{}, &Error{Code: CodeWrite}
	}
	line := make([]byte, 2*seedBytes+1)
	defer clear(line)
	hex.Encode(line, seed)
	line[2*seedBytes] = '\n'
	if err := write(path, line); err != nil {
		return signing.Key{}, err
	}
	return k, nil
}

// write puts line in a new file at path, atomically: it writes a temporary file of mode 0600 in the
// same directory, syncs it, links it to path, removes the temporary name and syncs the directory. A
// crash leaves either no file at path or the whole key, and the link never replaces an existing file.
func write(path string, line []byte) error {
	dir := filepath.Dir(path)
	f, err := os.CreateTemp(dir, ".key-*")
	if err != nil {
		return &Error{Code: CodeWrite}
	}
	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }()
	if _, err := f.Write(line); err != nil {
		_ = f.Close()
		return &Error{Code: CodeWrite}
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return &Error{Code: CodeWrite}
	}
	if err := f.Close(); err != nil {
		return &Error{Code: CodeWrite}
	}
	if err := os.Link(tmp, path); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return &Error{Code: CodeExists}
		}
		return &Error{Code: CodeWrite}
	}
	if err := os.Remove(tmp); err != nil {
		_ = os.Remove(path)
		return &Error{Code: CodeWrite}
	}
	if err := syncDir(dir); err != nil {
		_ = os.Remove(path)
		return &Error{Code: CodeWrite}
	}
	return nil
}

// syncDir syncs the directory dir, so the new name in it survives a crash.
func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	if err := d.Sync(); err != nil {
		_ = d.Close()
		return err
	}
	return d.Close()
}
