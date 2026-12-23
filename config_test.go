package main

import (
	"go-rustdesk-server/transport"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestEmbeddedConfig(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("RUSTDESK_CONFIG", "")
	load := func(path string) transport.RuntimeConfig {
		t.Helper()
		if err := transport.LoadConfig(defaultConfig, path); err != nil {
			t.Fatal(err)
		}
		return transport.Config
	}
	defaults := load("")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if defaults.DataDirectory != filepath.Dir(exe) || defaults.LogPath != filepath.Join(filepath.Dir(exe), "rdks.log") {
		t.Fatalf("expected portable paths next to executable, got %q and %q", defaults.DataDirectory, defaults.LogPath)
	}
	if defaults.IDPort != 21116 || defaults.RelayPort != 21117 || !defaults.EnforceKey || defaults.AlwaysUseRelay || len(defaults.RelayServers) != 0 {
		t.Fatalf("unexpected defaults: %+v", defaults)
	}
	if defaults.SingleBandwidth != 128 || defaults.TotalBandwidth != 1024 || defaults.MaxFrameSize != 65536 {
		t.Fatalf("unexpected original-compatible defaults: %+v", defaults)
	}
	if _, err := os.Stat("config.toml"); !os.IsNotExist(err) {
		t.Fatal("unexpected config file")
	}
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(name, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("config.toml", "[log]\nlog_color = false\n")
	want := defaults
	want.LogColor = false
	if got := load(""); !reflect.DeepEqual(got, want) {
		t.Fatalf("partial override changed unrelated settings: %+v", got)
	}
	t.Setenv("RUSTDESK_CONFIG", "custom.toml")
	if transport.LoadConfig(defaultConfig, "") == nil {
		t.Fatal("missing explicit config accepted")
	}
	write("custom.toml", "[base]\ndata_dir = 'data'\n[log]\nlog_path = 'custom.log'\n")
	if got := load(""); got.DataDirectory != filepath.Join(dir, "data") || got.LogPath != filepath.Join(dir, "custom.log") || !got.LogColor {
		t.Fatal(got)
	}
	if load("config.toml").LogColor {
		t.Fatal("explicit path did not override environment")
	}
	write("invalid.toml", "[base]\nunknown_option = 1")
	if transport.LoadConfig(defaultConfig, "invalid.toml") == nil {
		t.Fatal("unknown option accepted")
	}
}

func TestLANGroups(t *testing.T) {
	old := transport.Config
	defer func() { transport.Config = old }()
	path := filepath.Join(t.TempDir(), "lan.toml")
	for _, cidr := range []string{"2001:db8::/64", "bad", "::/0", "2001:db8::1/64"} {
		if err := os.WriteFile(path, []byte("[extra]\nlan_groups = [['192.0.2.1/32','"+cidr+"']]\n"), 0600); err != nil {
			t.Fatal(err)
		}
		err := transport.LoadConfig(defaultConfig, path)
		if cidr == "2001:db8::/64" {
			if err != nil || len(transport.Config.LANGroups) != 1 || len(transport.Config.LANGroups[0]) != 2 {
				t.Fatalf("loading group: %v", err)
			}
		} else if err == nil {
			t.Errorf("accepted %q", cidr)
		}
	}
}
