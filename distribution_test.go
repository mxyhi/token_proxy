package main

import (
	"path/filepath"
	"testing"

	"github.com/yetone/magpie/internal/appdir"
	"github.com/yetone/magpie/internal/gateway"
	"github.com/yetone/magpie/internal/settings"
	"github.com/yetone/magpie/internal/testenv"
	"github.com/yetone/magpie/internal/update"
)

func TestDistributionGatewayPort(t *testing.T) {
	home := t.TempDir()
	testenv.SetHome(t, home)
	// XDG wins over HOME; a caller's config must not survive between runs.
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	appdir.UseExecutable("")
	oldName, oldPort, oldManual, oldFork := appdir.Name, settings.DefaultPort, update.ManualOnly, update.TokenProxy
	t.Cleanup(func() {
		appdir.Name, settings.DefaultPort, update.ManualOnly, update.TokenProxy = oldName, oldPort, oldManual, oldFork
	})
	t.Setenv("MAGPIE_ADDR", "")
	configureDistribution()
	if got := gateway.Addr(); got != "127.0.0.1:9208" {
		t.Fatalf("default gateway=%s; want TP port 9208", got)
	}
	s := settings.Load()
	s.Port = 19208
	if err := settings.Save(s); err != nil {
		t.Fatal(err)
	}
	if got := gateway.Addr(); got != "127.0.0.1:19208" {
		t.Fatal("saved port lost", got)
	}
	t.Setenv("MAGPIE_ADDR", "127.0.0.1:19209")
	if got := gateway.Addr(); got != "127.0.0.1:19209" {
		t.Fatal("explicit address lost", got)
	}
}
