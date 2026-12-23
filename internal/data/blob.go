package data

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
)

// OpenBlobs returns the storage of the driver selected in cfg. The local
// driver creates its directory; the s3 driver connects when first used.
func OpenBlobs(cfg *conf.Artifacts) (biz.BlobStore, error) {
	switch cfg.Driver {
	case conf.ArtifactDriverLocal:
		return openLocalFS(cfg.Root)
	case conf.ArtifactDriverS3:
		return openS3(cfg.S3)
	default:
		return nil, fmt.Errorf("unknown artifact driver %q", cfg.Driver)
	}
}

// partialSuffix marks a file whose upload has not finished.
const partialSuffix = ".partial"

// localFS keeps each blob in a file below one directory, which every process
// that reads or writes artifacts must share.
type localFS struct{ root *os.Root }

func openLocalFS(dir string) (*localFS, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create artifact directory: %w", err)
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("open artifact directory: %w", err)
	}
	return &localFS{root: root}, nil
}

// Put implements biz.BlobStore. The file gets its final name once its bytes
// are on disk.
func (l *localFS) Put(ctx context.Context, key string, content io.Reader) (size int64, err error) {
	if err := l.root.MkdirAll(path.Dir(key), 0o700); err != nil {
		return 0, err
	}
	partial := key + partialSuffix
	file, err := l.root.OpenFile(partial, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return 0, err
	}
	defer func() {
		if err != nil {
			_ = l.root.Remove(partial) // Delete removes it otherwise.
		}
	}()
	size, err = io.Copy(file, contextReader{ctx, content})
	if err == nil {
		err = file.Sync()
	}
	if err = errors.Join(err, file.Close()); err != nil {
		return 0, err
	}
	if err := l.root.Rename(partial, key); err != nil {
		return 0, err
	}
	return size, l.syncDir(path.Dir(key))
}

// syncDir makes a rename inside dir survive a power failure.
func (l *localFS) syncDir(dir string) error {
	d, err := l.root.Open(dir)
	if err != nil {
		return err
	}
	return errors.Join(d.Sync(), d.Close())
}

// Open implements biz.BlobStore.
func (l *localFS) Open(_ context.Context, key string) (io.ReadSeekCloser, error) {
	file, err := l.root.Open(key)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, biz.ErrBlobMissing
	}
	if err != nil {
		return nil, err
	}
	return file, nil
}

// Delete implements biz.BlobStore.
func (l *localFS) Delete(_ context.Context, key string) error {
	for _, name := range []string{key + partialSuffix, key} {
		if err := l.root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// contextReader stops reading once its context ends.
type contextReader struct {
	ctx     context.Context
	content io.Reader
}

func (r contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}
	return r.content.Read(p)
}
