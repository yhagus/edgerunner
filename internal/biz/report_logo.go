package biz

import (
	"bytes"
	"encoding/base64"
	"image"
	_ "image/jpeg"
	"image/png"
	"strings"
)

// NormalizeReportLogo accepts bounded raster images and strips metadata by re-encoding.
func NormalizeReportLogo(value string) (string, bool) {
	if value == "" {
		return "", true
	}
	prefix, encoded, found := strings.Cut(value, ",")
	if !found || (prefix != "data:image/png;base64" && prefix != "data:image/jpeg;base64") || len(encoded) > 350000 {
		return "", false
	}
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(raw) > 262144 {
		return "", false
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 2048 || config.Height > 2048 || (format != "png" && format != "jpeg") {
		return "", false
	}
	decoded, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", false
	}
	var output bytes.Buffer
	if png.Encode(&output, decoded) != nil || output.Len() > 262144 {
		return "", false
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(output.Bytes()), true
}
