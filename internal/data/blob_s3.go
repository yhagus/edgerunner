package data

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
)

const (
	// s3PartSize is the memory one upload uses, and with the protocol's limit
	// of 10,000 parts bounds a blob to 160 GB.
	s3PartSize = 16 << 20
	// s3Attempts keeps an unreachable service from stalling a request.
	s3Attempts = 3
	// s3NoSuchKey is the error code of a missing object.
	s3NoSuchKey = "NoSuchKey"
)

// s3Blobs keeps each blob in an object of one bucket. The bucket must exist.
type s3Blobs struct {
	client *minio.Client
	bucket string
}

func openS3(cfg *conf.S3) (*s3Blobs, error) {
	endpoint, err := url.Parse(cfg.Endpoint)
	if err != nil {
		return nil, fmt.Errorf("artifact S3 endpoint: %w", err)
	}
	client, err := minio.New(endpoint.Host, &minio.Options{
		Creds:  credentials.NewStaticV4(cfg.AccessKeyId, cfg.SecretAccessKey, ""),
		Secure: endpoint.Scheme == "https", Region: cfg.Region, MaxRetries: s3Attempts,
	})
	if err != nil {
		return nil, fmt.Errorf("artifact S3 client: %w", err)
	}
	return &s3Blobs{client: client, bucket: cfg.Bucket}, nil
}

// Put implements biz.BlobStore. S3 shows an object only once it is complete.
func (s *s3Blobs) Put(ctx context.Context, key string, content io.Reader) (int64, error) {
	// A blob that fits one part is sent in one request instead of three.
	content = uploadReader{content}
	var first bytes.Buffer
	size, err := io.CopyN(&first, content, s3PartSize)
	switch {
	case errors.Is(err, io.EOF):
		content = &first
	case err != nil:
		return 0, err
	default:
		content, size = io.MultiReader(&first, content), -1
	}
	info, err := s.client.PutObject(ctx, s.bucket, key, content, size, minio.PutObjectOptions{PartSize: s3PartSize})
	if err != nil {
		return 0, err
	}
	return info.Size, nil
}

// Open implements biz.BlobStore. It asks for the object's size; content is
// requested from the current offset once read.
func (s *s3Blobs) Open(ctx context.Context, key string) (io.ReadSeekCloser, error) {
	object, err := s.client.GetObject(ctx, s.bucket, key, minio.GetObjectOptions{})
	if err != nil {
		return nil, err
	}
	if _, err := object.Stat(); err != nil {
		_ = object.Close() // Nothing was read.
		if response := minio.ToErrorResponse(err); response.StatusCode == http.StatusNotFound && response.Code == s3NoSuchKey {
			return nil, biz.ErrBlobMissing
		}
		return nil, err
	}
	return object, nil
}

// Delete implements biz.BlobStore. It also aborts an upload that a crash
// interrupted, whose parts the bucket would keep and charge for.
func (s *s3Blobs) Delete(ctx context.Context, key string) error {
	if err := s.client.RemoveObject(ctx, s.bucket, key, minio.RemoveObjectOptions{}); err != nil {
		return err
	}
	return s.client.RemoveIncompleteUpload(ctx, s.bucket, key)
}

// uploadReader keeps the client from taking content that broke off for
// content that ended: it treats a bare io.ErrUnexpectedEOF as the end.
type uploadReader struct{ content io.Reader }

func (r uploadReader) Read(p []byte) (int, error) {
	n, err := r.content.Read(p)
	if err != nil && err != io.EOF {
		err = fmt.Errorf("read content: %w", err)
	}
	return n, err
}
