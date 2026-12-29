package biz

import "time"

// ShareReplacement carries the access settings retained by an atomic update.
type ShareReplacement struct {
	Renew             bool
	Token             string
	ExpiresAt         *time.Time
	PreviousDownloads DownloadPermissions
}

type DownloadPermissions struct{ Screenshots, Videos, PDF bool }

func (g Gallery) Permissions() DownloadPermissions {
	return DownloadPermissions{g.ScreenshotDownloads, g.VideoDownloads, g.PDF != ""}
}
func (g Gallery) Files() []string { return append(append([]string{}, g.Screenshots...), g.Videos...) }

type Gallery struct {
	Videos              []string `json:"videos,omitempty"`
	VideoDownloads      bool     `json:"videoDownloads,omitempty"`
	PDF                 string   `json:"pdf,omitempty"`
	Screenshots         []string `json:"screenshots,omitempty"`
	ScreenshotDownloads bool     `json:"screenshotDownloads,omitempty"`
}

type PreparedGallery struct {
	Gallery
	Review    string
	Originals []string
}
