package biz

import (
	"bytes"
	"image"
	"image/draw"
	"image/png"
	"io"
)

const (
	maxImageMasks = 100
	// maxImagePixels bounds what decoding one picture allocates.
	maxImagePixels = 24_000_000
)

// MaskImage returns a PNG of the picture in file with every mask painted black,
// so that nothing under a mask, no metadata and no further frame remains. It
// returns DraftChanged for a file that is no picture within the size limit and
// for a mask that is empty or leaves the picture.
func MaskImage(file io.ReadSeeker, masks []image.Rectangle) ([]byte, error) {
	config, _, err := image.DecodeConfig(file)
	if err != nil || int64(config.Width)*int64(config.Height) > maxImagePixels || len(masks) > maxImageMasks {
		return nil, DraftChanged
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	src, _, err := image.Decode(file)
	if err != nil {
		return nil, DraftChanged
	}
	dst := image.NewRGBA(src.Bounds())
	draw.Draw(dst, dst.Bounds(), src, src.Bounds().Min, draw.Src)
	for _, m := range masks {
		if m.Empty() || !m.In(dst.Bounds()) {
			return nil, DraftChanged
		}
		draw.Draw(dst, m, image.Black, image.Point{}, draw.Src)
	}
	var buf bytes.Buffer
	err = png.Encode(&buf, dst)
	return buf.Bytes(), err
}
