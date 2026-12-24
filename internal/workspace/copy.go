package workspace

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"edgerunner/internal/biz"
)

// Bounds of a working copy. They leave room for more than the QA Assets of a
// Project may be, because an agent can write whatever it wants.
const (
	maxCopyBytes = 200 << 20
	maxCopyFiles = 10_000
)

// workingCopy is the directory of an agent that is still writing to it. Its
// content is untrusted. It implements AssetSource.
type workingCopy string

// CheckOut copies the regular files. There is no commit to return.
func (from workingCopy) CheckOut(ctx context.Context, _, dir string) (string, error) {
	source, err := os.OpenRoot(string(from))
	if err != nil {
		return "", err
	}
	defer source.Close()
	target, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer target.Close()
	files, bytes := 0, int64(0)
	return "", fs.WalkDir(source.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err = errors.Join(err, ctx.Err()); err != nil {
			return err
		}
		switch {
		case name != "." && biz.AssetPathIgnored(name) && entry.IsDir():
			return fs.SkipDir
		case name == ".":
			return nil
		case entry.IsDir():
			return target.Mkdir(name, 0o755)
		case !entry.Type().IsRegular():
			return nil // Playwright would follow a link out of the QA Assets.
		}
		copied, err := copyFile(target, source, name, maxCopyBytes-bytes)
		files, bytes = files+1, bytes+copied
		if err == nil && (files > maxCopyFiles || bytes >= maxCopyBytes) {
			return fmt.Errorf("the QA Assets are over %d files or %d bytes", maxCopyFiles, maxCopyBytes)
		}
		return err
	})
}

func copyFile(target, source *os.Root, name string, limit int64) (int64, error) {
	in, err := source.Open(name)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := target.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, err
	}
	copied, err := io.Copy(out, io.LimitReader(in, limit))
	return copied, errors.Join(err, out.Close())
}
