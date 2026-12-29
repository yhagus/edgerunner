package biz

type Gallery struct {
	Screenshots         []string `json:"screenshots,omitempty"`
	ScreenshotDownloads bool     `json:"screenshotDownloads,omitempty"`
}

type PreparedGallery struct {
	Gallery
	Review    string
	Originals []string
}
