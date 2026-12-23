package support

import (
	"strconv"
	"testing"
	"time"

	"edgerunner/internal/biz"
	"edgerunner/internal/conf"
	"edgerunner/internal/data"
)

// Artifacts returns the artifact store that the stack's servers read, for
// tests that need stored artifacts. Nothing uploads artifacts through the API:
// Test Runs and Chat Threads store them from inside the platform.
func (s *Stack) Artifacts(t *testing.T) *biz.ArtifactStore {
	t.Helper()
	settings := s.artifactSettings(t)
	return &biz.ArtifactStore{Repo: OpenStore(t, storageConfig(s.Env)), Blobs: s.Blobs(t),
		Driver: settings.Driver, Retention: time.Duration(settings.RetentionDays) * 24 * time.Hour}
}

// Blobs returns the blob storage of the stack's ARTIFACT_DRIVER.
func (s *Stack) Blobs(t *testing.T) biz.BlobStore {
	t.Helper()
	blobs, err := data.OpenBlobs(s.artifactSettings(t))
	if err != nil {
		t.Fatal(err)
	}
	return blobs
}

// artifactSettings reads the ARTIFACT_* part of the stack's environment.
func (s *Stack) artifactSettings(t *testing.T) *conf.Artifacts {
	t.Helper()
	settings := &conf.Artifacts{Driver: conf.ArtifactDriverLocal, Root: s.Env["ARTIFACT_ROOT"], RetentionDays: 30}
	if days := s.Env["ARTIFACT_RETENTION_DAYS"]; days != "" {
		n, err := strconv.ParseInt(days, 10, 32)
		if err != nil {
			t.Fatal(err)
		}
		settings.RetentionDays = int32(n)
	}
	if s.Env["ARTIFACT_DRIVER"] == conf.ArtifactDriverS3 {
		settings.Driver = conf.ArtifactDriverS3
		settings.S3 = &conf.S3{Endpoint: s.Env["ARTIFACT_S3_ENDPOINT"], Region: s.Env["ARTIFACT_S3_REGION"], Bucket: s.Env["ARTIFACT_S3_BUCKET"],
			AccessKeyId: s.Env["ARTIFACT_S3_ACCESS_KEY_ID"], SecretAccessKey: s.Env["ARTIFACT_S3_SECRET_ACCESS_KEY"]}
	}
	return settings
}
