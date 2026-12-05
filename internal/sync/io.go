package sync

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"sync"
)

// Transport tuning constants for large media files (RP-01). Vars so tests can
// shrink them; treat as read-only outside _test.go files.
var (
	// ChunkSize is the unit used by the chunked upload protocol and by
	// buffered copies. 8 MiB bounds memory use while keeping throughput on
	// LAN links.
	ChunkSize = 8 << 20

	// LargeFileThreshold: files above this size are sent through the chunked
	// upload protocol instead of the single multipart push (which stays
	// capped at 512 MB total).
	LargeFileThreshold = int64(64 << 20)
)

// MaxChunkBytes bounds a single chunk request body (chunk + framing slack).
var MaxChunkBytes = ChunkSize + 1<<20

var copyBufPool = sync.Pool{
	New: func() interface{} { return make([]byte, ChunkSize) },
}

// CopyLarge copies src into dst using a pooled 8 MiB buffer so big media
// copies stay fast without allocating per call.
func CopyLarge(dst io.Writer, src io.Reader) (int64, error) {
	buf := copyBufPool.Get().([]byte)
	defer copyBufPool.Put(buf)
	return io.CopyBuffer(dst, src, buf)
}

// CopyLargeFile copies a file from disk to a writer with the pooled buffer.
func CopyLargeFile(dst io.Writer, path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	return CopyLarge(dst, f)
}

// BoundedString reads at most limit bytes from r into a string. Capability
// probes and other small reads use it so a hostile or broken peer can never
// trick them into buffering a multi-gigabyte response body. Memory stays
// proportional to limit, not to the size of the stream.
func BoundedString(r io.Reader, limit int64) string {
	var b bytes.Buffer
	if limit < 0 {
		limit = 0
	}
	_, _ = io.Copy(&b, io.LimitReader(r, limit))
	return b.String()
}

// ShortHash derives a compact ETag from any manifest payload.
func ShortHash(data string) string {
	sum := sha256.Sum256([]byte(data))
	return hex.EncodeToString(sum[:8])
}
