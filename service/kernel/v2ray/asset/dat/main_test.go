package dat

import (
	"os"
	"testing"

	"github.com/v2rayA/v2rayA/common/netguard"
	"github.com/v2rayA/v2rayA/conf"
)

// The tests stand in a local transport for the provider; the download client
// reads the settings database, and the guard would resolve the fixture host
// with the system resolver.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "v2raya-dat-test-*")
	if err != nil {
		panic(err)
	}
	conf.GetEnvironmentConfig().Config = dir
	netguard.SetAllowPrivate(true)
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
