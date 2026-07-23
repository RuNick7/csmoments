// Package storage abstracts blob storage behind an S3-compatible interface,
// so that swapping SeaweedFS (Phase 1) for Yandex Object Storage (Phase 2) is
// a configuration change, not a code change.
package storage

import (
	"context"
	"io"
	"time"
)

// ObjectInfo is the metadata a HEAD request returns without transferring
// the object's body.
type ObjectInfo struct {
	Size        int64
	ContentType string
	ETag        string
}

type Storage interface {
	// Put uploads r (exactly size bytes) to key, replacing any existing object.
	Put(ctx context.Context, key string, r io.Reader, size int64, contentType string) error

	// PresignGet returns a time-limited URL for downloading key directly from
	// the client, without proxying bytes through the API server. downloadFilename
	// sets the filename the browser will save the object as.
	PresignGet(ctx context.Context, key string, expiry time.Duration, downloadFilename string) (string, error)

	// PresignHead returns a time-limited URL for a HEAD request against key —
	// e.g. so a client or CDN-diagnostic tooling can check existence, size,
	// or cache status without downloading the body. Signed separately from
	// PresignGet: SigV4 presigned URLs are bound to one specific HTTP method,
	// so a GET-presigned URL can't be reused for HEAD.
	PresignHead(ctx context.Context, key string, expiry time.Duration) (string, error)

	// Delete removes key. It is not an error if key does not exist.
	Delete(ctx context.Context, key string) error

	// Head returns key's metadata, or (nil, nil) if it does not exist.
	Head(ctx context.Context, key string) (*ObjectInfo, error)
}
