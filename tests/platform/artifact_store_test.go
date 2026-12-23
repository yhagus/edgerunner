package platform_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/tests/support"
)

// eachDriver runs a behavioural test once per artifact storage driver, each
// time against a stack configured for it.
func eachDriver(t *testing.T, test func(t *testing.T, stack *support.Stack)) {
	t.Helper()
	t.Run("local", func(t *testing.T) {
		t.Parallel()
		test(t, support.NewStack(t, nil))
	})
	t.Run("s3", func(t *testing.T) {
		t.Parallel()
		test(t, support.NewStack(t, support.ObjectStorage(t)))
	})
}

func TestArtifactStoreKeepsArtifacts(t *testing.T) {
	t.Parallel()
	eachDriver(t, func(t *testing.T, stack *support.Stack) {
		store := stack.Artifacts(t)
		run := biz.ArtifactOwner{Type: "test_run", ID: "01930000-0000-7000-8000-000000000001"}
		before := time.Now()
		// Larger than one S3 upload part.
		video := bytes.Repeat([]byte("0123456789abcdef"), 17<<16)
		put, err := store.Put(t.Context(), biz.NewArtifact{Kind: biz.ArtifactVideo, Name: "checkout.webm", Owner: run}, bytes.NewReader(video))
		if err != nil {
			t.Fatal(err)
		}
		if put.ContentType != "video/webm" || put.Size != int64(len(video)) || put.Owner != run {
			t.Errorf("Put = %+v, want a %d byte video/webm of the run", put, len(video))
		}
		if put.ExpiresAt == nil || put.ExpiresAt.Before(before.Add(30*24*time.Hour)) || put.ExpiresAt.After(time.Now().Add(30*24*time.Hour)) {
			t.Errorf("Put expires at %v, want the default of 30 days", put.ExpiresAt)
		}

		got, content, err := store.Open(t.Context(), put.ID, "checkout.webm")
		if err != nil {
			t.Fatal(err)
		}
		defer content.Close()
		if got.ID != put.ID || got.Kind != biz.ArtifactVideo || got.Size != put.Size || got.Owner != run {
			t.Errorf("Open = %+v, want %+v", got, put)
		}
		all, err := io.ReadAll(content)
		if err != nil || !bytes.Equal(all, video) {
			t.Errorf("content = %d bytes, %v, want the %d stored bytes", len(all), err, len(video))
		}
		const offset = 16<<20 + 5
		if at, err := content.Seek(offset, io.SeekStart); at != offset || err != nil {
			t.Fatalf("Seek = %d, %v", at, err)
		}
		part := make([]byte, 6)
		if _, err := io.ReadFull(content, part); err != nil || string(part) != "56789a" {
			t.Errorf("content at %d = %q, %v, want %q", offset, part, err, "56789a")
		}
		if size, err := content.Seek(0, io.SeekEnd); size != put.Size || err != nil {
			t.Errorf("Seek to the end = %d, %v, want %d", size, err, put.Size)
		}

		if err := store.Delete(t.Context(), put.ID); err != nil {
			t.Fatal(err)
		}
		if _, _, err := store.Open(t.Context(), put.ID, "checkout.webm"); !errors.Is(err, biz.NotFound) {
			t.Errorf("Open after Delete = %v, want NotFound", err)
		}
		if err := store.Delete(t.Context(), put.ID); err != nil {
			t.Errorf("second Delete = %v, want nil", err)
		}
	})
}

func TestArtifactStoreKeepsNothingOfAFailedPut(t *testing.T) {
	t.Parallel()
	eachDriver(t, func(t *testing.T, stack *support.Stack) {
		blobs := &watchedBlobs{BlobStore: stack.Blobs(t)}
		store := stack.Artifacts(t)
		store.Blobs = blobs
		// A cut connection reads as io.ErrUnexpectedEOF, which must not pass
		// for the end of the content, however much came before it.
		for _, before := range []int{10, 17 << 20} {
			content := io.MultiReader(bytes.NewReader(make([]byte, before)), iotest.ErrReader(io.ErrUnexpectedEOF))
			if _, err := store.Put(t.Context(), biz.NewArtifact{Kind: biz.ArtifactLog, Name: "run.log"}, content); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Errorf("Put cut after %d bytes = %v, want %v", before, err, io.ErrUnexpectedEOF)
			}
		}
		if len(blobs.keys) != 2 {
			t.Fatalf("stored under %q, want two keys", blobs.keys)
		}
		for _, key := range blobs.keys {
			if _, err := stack.Blobs(t).Open(t.Context(), key); !errors.Is(err, biz.ErrBlobMissing) {
				t.Errorf("blob after a failed Put = %v, want ErrBlobMissing", err)
			}
		}
		if n := artifactRows(t, stack); n != 0 {
			t.Errorf("%d metadata records after a failed Put, want none", n)
		}
	})
}

func TestArtifactStoreRefusesInvalidArtifacts(t *testing.T) {
	t.Parallel()
	store := support.NewStack(t, nil).Artifacts(t)
	for name, in := range map[string]biz.NewArtifact{
		"unknown kind": {Kind: "holiday_photo", Name: "a.png"},
		"no name":      {Kind: biz.ArtifactLog},
		"path outside": {Kind: biz.ArtifactLog, Name: "../run.log"},
		"control byte": {Kind: biz.ArtifactLog, Name: "run\n.log"},
		"content type": {Kind: biz.ArtifactLog, Name: "run.log", ContentType: "text plain"},
	} {
		if _, err := store.Put(t.Context(), in, strings.NewReader("x")); err == nil {
			t.Errorf("%s: Put(%+v) succeeded, want an error", name, in)
		}
	}
}

// watchedBlobs records the keys written and fails deletions on demand.
type watchedBlobs struct {
	biz.BlobStore
	keys       []string
	failDelete error
}

func (b *watchedBlobs) Put(ctx context.Context, key string, content io.Reader) (int64, error) {
	b.keys = append(b.keys, key)
	return b.BlobStore.Put(ctx, key, content)
}

func (b *watchedBlobs) Delete(ctx context.Context, key string) error {
	if b.failDelete != nil {
		return b.failDelete
	}
	return b.BlobStore.Delete(ctx, key)
}

// artifactRows counts the metadata records of the stack.
func artifactRows(t *testing.T, stack *support.Stack) (n int) {
	t.Helper()
	if err := stack.OpenDB(t).QueryRowContext(t.Context(), "SELECT count(*) FROM artifacts").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
