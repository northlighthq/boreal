package backup

import (
	"os"
	"testing"

	"github.com/windgatesh/windgate/internal/platform/keyring"
)

func TestMain(m *testing.M) {
	keyring.UseMemory()
	os.Exit(m.Run())
}
