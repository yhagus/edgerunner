package support

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"

	tc "github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

// Credentials and bucket of the Garage test container.
const (
	garageAccessKey = "GK5f1c0d9e8b7a69584736251403f2e1d0"
	garageSecretKey = "c1a7f3e95b2d8046a9e1c7354f0b6d82e4937a5cb18f2d6093e7a4c5d1b80f62"
	garageBucket    = "qa-artifacts"
	garageRegion    = "garage"
	garageConfig    = `
metadata_dir = "/tmp/meta"
data_dir = "/tmp/data"
db_engine = "sqlite"
replication_factor = 1
rpc_bind_addr = "[::]:3901"
rpc_public_addr = "127.0.0.1:3901"
rpc_secret = "7d3a1f0c9b8e6d5a4c3b2a1908f7e6d5c4b3a29181706f5e4d3c2b1a09f8e7d6"
[s3_api]
s3_region = "` + garageRegion + `"
api_bind_addr = "[::]:3900"
[admin]
api_bind_addr = "[::]:3903"
`
)

// objectStorage is the package's S3-compatible server, started by the first
// test that needs it and removed by Main.
type objectStorage struct {
	once     sync.Once
	endpoint string
	err      error
}

// ObjectStorage returns the settings that select the s3 artifact driver on an
// S3-compatible server. The tests of a package share its bucket: artifact
// keys never collide.
func ObjectStorage(t *testing.T) map[string]string {
	t.Helper()
	p := requirePlatform(t)
	p.objects.once.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), platformStartTimeout)
		defer cancel()
		var c tc.Container
		c, p.objects.endpoint, p.objects.err = runGarage(ctx)
		p.objectContainer = c
	})
	if p.objects.err != nil {
		t.Fatal(p.objects.err)
	}
	return map[string]string{
		"ARTIFACT_DRIVER": "s3", "ARTIFACT_S3_ENDPOINT": p.objects.endpoint, "ARTIFACT_S3_REGION": garageRegion,
		"ARTIFACT_S3_BUCKET": garageBucket, "ARTIFACT_S3_ACCESS_KEY_ID": garageAccessKey, "ARTIFACT_S3_SECRET_ACCESS_KEY": garageSecretKey,
	}
}

func runGarage(ctx context.Context) (tc.Container, string, error) {
	c, err := tc.Run(ctx, "dxflrs/garage:v2.6.0", tc.WithExposedPorts("3900/tcp", "3903/tcp"),
		tc.WithCmd("/garage", "server", "--single-node", "--default-bucket"),
		tc.WithEnv(map[string]string{"GARAGE_DEFAULT_ACCESS_KEY": garageAccessKey, "GARAGE_DEFAULT_SECRET_KEY": garageSecretKey,
			"GARAGE_DEFAULT_BUCKET": garageBucket}),
		tc.WithFiles(tc.ContainerFile{Reader: strings.NewReader(garageConfig), ContainerFilePath: "/etc/garage.toml", FileMode: 0o644}),
		tc.WithWaitStrategy(wait.ForHTTP("/health").WithPort("3903/tcp")))
	if err != nil {
		return c, "", fmt.Errorf("start garage: %w", err)
	}
	endpoint, err := c.PortEndpoint(ctx, "3900/tcp", "http")
	return c, endpoint, err
}
