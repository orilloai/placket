// Package lines reads the files placket is handed rather than writes itself: a journal being
// verified, logged or reconciled, and a state directory's files; keyfile opens a key file through it
// too, and the window its openings. Such a file is read only when it is
// a regular file, so a FIFO or a device never holds a command, and each of its lines is read with a
// cap. The file as a whole has none, since a journal grows for as long as its Accord runs. Private is
// the rule a key file and an opening are both held to (keys-on-disk, setup-contract-13).
//
// Open, Read and ReadAll follow a symbolic link, as a key file named on the command line may be one.
// OpenOwn, ReadOwn and ReadAllOwn are for a file of a directory placket keeps, a journal or a state
// directory, whose own names never leave it: they never follow a link at the file's name, and
// refuse it as not a regular file. The directory itself may be reached through a link.
package lines

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"syscall"
)

// ErrNotRegular is a path that names something other than a regular file.
var ErrNotRegular = errors.New("lines: not a regular file")

// NotRegular returns err, a package's own error for the file at a path that is not a regular file,
// so that errors.As still finds err in it and errors.Is finds ErrNotRegular too. Its text is err's.
func NotRegular(err error) error { return notRegular{err} }

type notRegular struct{ error }

func (n notRegular) Unwrap() []error { return []error{n.error, ErrNotRegular} }

// A File is what Read found in a file: its whole lines, without their line feeds, in order.
type File struct {
	Lines [][]byte
	// Cut is true when the file ends in a line with no line feed, which is left out of Lines.
	Cut bool
	// Long is the number, from 1, of the first line longer than the cap; the lines before it are
	// read and none after. It is 0 when no line is.
	Long int
}

// Read reads the regular file at path, each line at most max bytes before its line feed. A path
// that does not exist gives an error that matches fs.ErrNotExist, and one that is not a regular file,
// after following links, ErrNotRegular. Read checks the path before it opens it, and checks again
// that what it opened is the file it checked.
func Read(path string, max int) (File, error) {
	f, err := Open(path)
	if err != nil {
		return File{}, err
	}
	return readLines(f, max)
}

// ReadOwn reads the file at path as Read does, but opened by OpenOwn: a symbolic link at path is
// ErrNotRegular, never followed.
func ReadOwn(path string, max int) (File, error) {
	f, err := OpenOwn(path, os.O_RDONLY, 0)
	if err != nil {
		return File{}, err
	}
	return readLines(f, max)
}

// EachOwn reads the file at path as ReadOwn does, but hands each whole line to each, in order, and
// keeps none: a file of many lines is read in the memory of its longest. The File it returns has no
// Lines; its Cut and Long are ReadOwn's, and each has been handed the lines before a long one.
func EachOwn(path string, max int, each func([]byte)) (File, error) {
	f, err := OpenOwn(path, os.O_RDONLY, 0)
	if err != nil {
		return File{}, err
	}
	return eachLine(f, max, each)
}

// readLines reads f's lines as Read says, and closes it.
func readLines(f *os.File, max int) (File, error) {
	var ls [][]byte
	out, err := eachLine(f, max, func(l []byte) { ls = append(ls, l) })
	if err != nil {
		return File{}, err
	}
	out.Lines = ls
	return out, nil
}

// eachLine hands each whole line of f to each, as EachOwn says, and closes f.
func eachLine(f *os.File, max int, each func([]byte)) (File, error) {
	defer func() { _ = f.Close() }()
	var out File
	br := bufio.NewReader(f)
	for n := 1; ; n++ {
		l, cut, long, err := line(br, max)
		switch {
		case err != nil:
			return File{}, err
		case long:
			out.Long = n
			return out, nil
		case l == nil:
			return out, nil
		case cut:
			out.Cut = true
			return out, nil
		}
		each(l)
	}
}

// ReadAll reads the whole regular file at path, as Read checks it, when it holds at most max bytes;
// a longer one gives ok false.
func ReadAll(path string, max int) (b []byte, ok bool, err error) {
	f, err := Open(path)
	if err != nil {
		return nil, false, err
	}
	return readAll(f, max)
}

// ReadAllOwn reads the file at path as ReadAll does, but opened by OpenOwn: a symbolic link at path
// is ErrNotRegular, never followed.
func ReadAllOwn(path string, max int) (b []byte, ok bool, err error) {
	f, err := OpenOwn(path, os.O_RDONLY, 0)
	if err != nil {
		return nil, false, err
	}
	return readAll(f, max)
}

// readAll reads f as ReadAll says, and closes it.
func readAll(f *os.File, max int) (b []byte, ok bool, err error) {
	defer func() { _ = f.Close() }()
	b, err = io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil {
		return nil, false, err
	}
	return b, len(b) <= max, nil
}

// Private reports whether fi is a regular file that only its owner may read or write, and that the
// user uid owns: none of mode 0077 is set. A key file and an opening are read only when it holds
// (keys-on-disk, setup-contract-13).
func Private(fi fs.FileInfo, uid int) bool {
	st, ok := fi.Sys().(*syscall.Stat_t)
	return ok && fi.Mode().IsRegular() && fi.Mode().Perm()&0o077 == 0 && int64(st.Uid) == int64(uid)
}

// openFile is os.OpenFile, a variable so a test can swap the file between the check and the open.
var openFile = os.OpenFile

// Open opens the regular file at path for reading, following links: ErrNotRegular for anything
// else, checked before it is opened and again on what was opened.
func Open(path string) (*os.File, error) {
	fi, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, ErrNotRegular
	}
	// O_NONBLOCK: should a FIFO take the path's place after the check, the open does not wait for a
	// writer, and the check of the opened file below refuses it.
	f, err := openFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	opened, err := f.Stat()
	if err != nil || !os.SameFile(fi, opened) {
		_ = f.Close()
		return nil, ErrNotRegular
	}
	return f, nil
}

// OpenOwn opens the file at path, a file of a directory placket keeps, with flag, and perm when flag
// makes it, never following a symbolic link at path: the open itself refuses one, so no other file
// takes the name between a check and the open. What was opened is then checked to be a regular
// file. A link, dangling or not, or anything but a regular file, is ErrNotRegular, and a missing
// path without os.O_CREATE matches fs.ErrNotExist. Where the open fails on a FIFO for want of a
// reader or writer, the FIFO is never waited on.
func OpenOwn(path string, flag int, perm fs.FileMode) (*os.File, error) {
	// O_NONBLOCK: a FIFO at path is opened without waiting for its other end, or refused, and the
	// check of the opened file below refuses it. A regular file ignores the flag.
	f, err := openFile(path, flag|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, perm)
	if err != nil {
		if notRegularName(path) {
			return nil, ErrNotRegular
		}
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		_ = f.Close()
		return nil, ErrNotRegular
	}
	return f, nil
}

// notRegularName reports whether path names something other than a regular file, without following
// a link: what made an open fail as ErrNotRegular, rather than the system's error, which differs by
// system (ELOOP or EMLINK for a link, ENXIO for a FIFO with no reader, EISDIR for a directory). It is
// asked only after the open failed.
func notRegularName(path string) bool {
	fi, err := os.Lstat(path)
	return err == nil && !fi.Mode().IsRegular()
}

// line reads one line of br: the line without its line feed, cut when it ended without one, long
// when it ran past max bytes. At the end of the input it returns a nil line.
func line(br *bufio.Reader, max int) (l []byte, cut, long bool, err error) {
	var b []byte
	for {
		chunk, err := br.ReadSlice('\n')
		b = append(b, chunk...)
		switch {
		case len(b) > max+1 || (len(b) > max && (err != nil || b[len(b)-1] != '\n')):
			return nil, false, true, nil
		case err == nil:
			return b[: len(b)-1 : len(b)-1], false, false, nil
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case errors.Is(err, io.EOF):
			if len(b) == 0 {
				return nil, false, false, nil
			}
			return b, true, false, nil
		default:
			return nil, false, false, err
		}
	}
}
