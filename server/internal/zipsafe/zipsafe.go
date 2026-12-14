// Package zipsafe reads zip files that come from people. A zip file can
// name very many entries, and it can say that an entry is small and then
// give much more data. The package puts a limit on both.
package zipsafe

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

var (
	// ErrNotZip means the data is not a zip file that can be read.
	ErrNotZip = errors.New("zipsafe: not a zip file")
	// ErrTooLarge means the file has too many entries, or an entry is over its limit.
	ErrTooLarge = errors.New("zipsafe: the file is too large")
)

// maxDirectory is the largest list of entries, in bytes.
const maxDirectory = 1 << 20

// directory examines the end of a zip file before the zip reader makes
// an item in memory for each entry.
func directory(r io.ReaderAt, size int64, maxEntries int) error {
	// The record is the last 22 bytes, or it is before a comment of at most 65535 bytes.
	const record, maxComment = 22, 65535
	n := min(size, int64(record+maxComment))
	if n < record {
		return ErrNotZip
	}
	tail := make([]byte, n)
	if _, err := r.ReadAt(tail, size-n); err != nil && err != io.EOF {
		return ErrNotZip
	}
	at := bytes.LastIndex(tail, []byte{'P', 'K', 5, 6})
	if at < 0 || at+record > len(tail) {
		return ErrNotZip
	}
	entries := binary.LittleEndian.Uint16(tail[at+10:])
	bytesOfDirectory := binary.LittleEndian.Uint32(tail[at+12:])
	// 0xffff means a zip64 file, which is for more entries or more bytes
	// than the callers of this package accept.
	if int(entries) > maxEntries || bytesOfDirectory > maxDirectory {
		return ErrTooLarge
	}
	return nil
}

// NewReader opens a zip file with at most maxEntries entries.
func NewReader(r io.ReaderAt, size int64, maxEntries int) (*zip.Reader, error) {
	if err := directory(r, size, maxEntries); err != nil {
		return nil, err
	}
	zr, err := zip.NewReader(r, size)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotZip, err)
	}
	if len(zr.File) > maxEntries {
		return nil, ErrTooLarge
	}
	return zr, nil
}

// Open opens an entry. The reader gives ErrTooLarge when the entry has
// more than limit bytes.
func Open(f *zip.File, limit int64) (io.ReadCloser, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrNotZip, err)
	}
	return &capped{rc: rc, left: limit}, nil
}

// ReadAll reads an entry of at most limit bytes.
func ReadAll(f *zip.File, limit int64) ([]byte, error) {
	rc, err := Open(f, limit)
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	data, err := io.ReadAll(rc)
	if err != nil {
		if errors.Is(err, ErrTooLarge) {
			return nil, ErrTooLarge
		}
		return nil, fmt.Errorf("%w: %v", ErrNotZip, err)
	}
	return data, nil
}

// capped reads at most left bytes and then gives ErrTooLarge if there is more.
type capped struct {
	rc   io.ReadCloser
	left int64
}

func (c *capped) Read(p []byte) (int, error) {
	if c.left <= 0 {
		var one [1]byte
		for {
			n, err := c.rc.Read(one[:])
			if n > 0 {
				return 0, ErrTooLarge
			}
			if err != nil {
				return 0, err
			}
		}
	}
	if int64(len(p)) > c.left {
		p = p[:c.left]
	}
	n, err := c.rc.Read(p)
	c.left -= int64(n)
	return n, err
}

func (c *capped) Close() error { return c.rc.Close() }
