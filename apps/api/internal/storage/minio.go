// Package storage wraps the MinIO object store admin uploads write to. It
// is the write side of apps/web/src/routes/api/media/$.ts, which already
// reads from the same buckets (lesson-audio, stories, toeic, ielts).
package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"engflex-api/config"
)

// Client uploads objects to a MinIO bucket. Buckets are provisioned ahead
// of time (docker-compose's minio-init) with anonymous download already
// set — Client only ever writes, never creates or configures a bucket.
//
// It holds two underlying MinIO clients against the same store: mc talks to
// the docker-network-internal endpoint (fast, used for every server-side
// read/write), while presignMC is pointed at the public endpoint purely so
// the *signed URL string* it returns embeds a host a browser can reach —
// presignMC itself never makes a network call.
type Client struct {
	mc        *minio.Client
	presignMC *minio.Client
}

func NewClient(cfg config.MinioConfig) (*Client, error) {
	endpoint, secure := splitEndpoint(cfg.Endpoint)
	mc, err := minio.New(endpoint, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
		Secure: secure || cfg.UseSSL,
	})
	if err != nil {
		return nil, err
	}
	presignMC := mc
	if cfg.PublicEndpoint != cfg.Endpoint {
		publicEndpoint, publicSecure := splitEndpoint(cfg.PublicEndpoint)
		presignMC, err = minio.New(publicEndpoint, &minio.Options{
			Creds:  credentials.NewStaticV4(cfg.AccessKey, cfg.SecretKey, ""),
			Secure: publicSecure || cfg.UseSSL,
		})
		if err != nil {
			return nil, err
		}
	}
	return &Client{mc: mc, presignMC: presignMC}, nil
}

// splitEndpoint strips the scheme minio-go doesn't want in its host arg,
// reporting whether the scheme implies TLS.
func splitEndpoint(raw string) (host string, secure bool) {
	switch {
	case len(raw) >= 8 && raw[:8] == "https://":
		return raw[8:], true
	case len(raw) >= 7 && raw[:7] == "http://":
		return raw[7:], false
	default:
		return raw, false
	}
}

// Exists reports whether an object is already in the bucket. A missing object
// is a normal false, not an error; any other MinIO failure is returned.
func (c *Client) Exists(ctx context.Context, bucket, key string) (bool, error) {
	_, err := c.mc.StatObject(ctx, bucket, key, minio.StatObjectOptions{})
	if err == nil {
		return true, nil
	}
	if minio.ToErrorResponse(err).Code == "NoSuchKey" {
		return false, nil
	}
	return false, err
}

// Upload writes one object, overwriting any existing object at the same
// key. Returns the key unchanged — callers map it to a public URL
// themselves (see stories' /api/media/stories/{key} convention).
func (c *Client) Upload(ctx context.Context, bucket, key string, reader io.Reader, size int64, contentType string) error {
	_, err := c.mc.PutObject(ctx, bucket, key, reader, size, minio.PutObjectOptions{
		ContentType: contentType,
	})
	return err
}

// PresignedPutURL returns a one-time URL the browser can PUT a file's bytes
// to directly, bypassing the API server entirely for the upload body. The
// caller is responsible for verifying the result afterward (see HashObject)
// — a presigned PUT does not let the server see or constrain what bytes
// actually land at the key.
func (c *Client) PresignedPutURL(ctx context.Context, bucket, key string, expiry time.Duration) (string, error) {
	u, err := c.presignMC.PresignedPutObject(ctx, bucket, key, expiry)
	if err != nil {
		return "", err
	}
	return u.String(), nil
}

// HashObject downloads an object and returns the hex SHA-256 of its bytes,
// streamed rather than buffered — this is how a presigned-upload caller
// verifies what a browser actually wrote matches what was expected, since
// the server never saw the bytes in transit.
func (c *Client) HashObject(ctx context.Context, bucket, key string) (string, error) {
	obj, err := c.mc.GetObject(ctx, bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return "", err
	}
	defer obj.Close()
	h := sha256.New()
	if _, err := io.Copy(h, obj); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Remove deletes one object. It is the first building block toward B10/F1's
// registry-driven cleanup — deliberately not called from any delete/update
// path yet, since removing on a hunch risks deleting a file another row
// still references; wiring this up needs the registry (ref-counted by id),
// not a per-content-type guess at which key to remove.
func (c *Client) Remove(ctx context.Context, bucket, key string) error {
	return c.mc.RemoveObject(ctx, bucket, key, minio.RemoveObjectOptions{})
}
