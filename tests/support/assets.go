package support

import (
	"testing"

	"edgerunner/internal/gitstore"
)

// QAAssets returns the QA Asset repositories that the stack's servers use,
// for tests of what happens around an agent turn.
func (s *Stack) QAAssets(t *testing.T) gitstore.Assets {
	t.Helper()
	return gitstore.Assets{Root: s.Env["QA_ASSET_ROOT"], Lock: OpenStore(t, storageConfig(s.Env)).LockProject}
}
