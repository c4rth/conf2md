// Package bufpool shares bytes.Buffers between renderers to avoid regrowing a buffer for every node.
package bufpool

import (
	"bytes"
	"sync"
)

// maxPooledCap keeps one very large page from pinning memory in the pool.
const maxPooledCap = 1 << 20

var pool = sync.Pool{New: func() any { return new(bytes.Buffer) }}

// Get returns an empty buffer. Bytes obtained from it are only valid until Put.
func Get() *bytes.Buffer {
	buf := pool.Get().(*bytes.Buffer)
	buf.Reset()
	return buf
}

// Put returns buf to the pool; the caller must not use buf or slices of its content afterwards.
func Put(buf *bytes.Buffer) {
	if buf == nil || buf.Cap() > maxPooledCap {
		return
	}
	pool.Put(buf)
}
