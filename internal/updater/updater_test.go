package updater

import (
	"testing"
	"time"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		current string
		latest  string
		want    int
	}{
		{"1.0.0", "1.0.0", 0},
		{"1.0.0", "v1.0.0", 0},
		{"1.0.0", "1.0.1", 1},
		{"1.0.0", "v1.2.0", 1},
		{"1.2.0", "1.1.9", -1},
		{"1.0.0", "1.0.0-rc1", 0},
		{"0.9.5", "1.0.0", 1},
		{"v1.0.0d", "v1.0.0", 1},
		{"v1.0.2d", "v1.0.1", -1},
		{"v1.0.0", "v1.0.0d", -1},
		{"v1.0.0d", "v1.0.0d", 0},
	}
	for _, tc := range cases {
		if got := CompareVersions(tc.current, tc.latest); got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d; want %d", tc.current, tc.latest, got, tc.want)
		}
	}
}

func TestDetectRuntimeModeFromEnv(t *testing.T) {
	t.Setenv("ALECE_MODE", "nas")
	if got := DetectRuntimeMode(); got != ModeDockerNAS {
		t.Fatalf("got %q, want %q", got, ModeDockerNAS)
	}
	if ModeDockerNAS.SupportsAutoUpdate() {
		t.Fatal("docker-nas should not support local auto-update")
	}

	t.Setenv("ALECE_MODE", "linux-appimage")
	if got := DetectRuntimeMode(); got != ModeLinuxAppImage {
		t.Fatalf("got %q, want %q", got, ModeLinuxAppImage)
	}
	if ModeLinuxAppImage.SupportsAutoUpdate() {
		t.Fatal("linux-appimage should leave update control to user/GearLever")
	}

	t.Setenv("ALECE_MODE", "windows-desktop")
	if got := DetectRuntimeMode(); got != ModeWindowsDesktop {
		t.Fatalf("got %q, want %q", got, ModeWindowsDesktop)
	}
	if !ModeWindowsDesktop.SupportsAutoUpdate() {
		t.Fatal("windows-desktop should support background auto-update")
	}
}

func TestSelectReleaseAssetByMode(t *testing.T) {
	assets := []ReleaseAsset{
		{Name: "alece-linux.AppImage", BrowserDownloadURL: "https://example.invalid/alece-linux.AppImage"},
		{Name: "alece-windows.exe", BrowserDownloadURL: "https://example.invalid/alece-windows.exe"},
		{Name: "checksums.txt", BrowserDownloadURL: "https://example.invalid/checksums.txt"},
	}

	if name, _ := SelectReleaseAsset(ModeWindowsDesktop, assets); name != "alece-windows.exe" {
		t.Errorf("windows asset = %q, want alece-windows.exe", name)
	}
	if name, _ := SelectReleaseAsset(ModeLinuxAppImage, assets); name != "alece-linux.AppImage" {
		t.Errorf("linux asset = %q, want alece-linux.AppImage", name)
	}
	if name, _ := SelectReleaseAsset(ModeDockerNAS, assets); name != "" {
		t.Errorf("docker-nas asset = %q, want empty", name)
	}
}

func TestConfigStateAndLockLifecycle(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ALECE_MODE", "windows-desktop")

	WriteInstalledVersion(dir, "1.0.0")
	if v := ReadInstalledVersion(dir); v != "1.0.0" {
		t.Fatalf("ReadInstalledVersion = %q, want 1.0.0", v)
	}

	cfg := Config{
		AutoUpdate:    true,
		LastCheckedAt: time.Now().UTC().Add(-25 * time.Hour).Format(time.RFC3339),
		LatestVersion: "1.1.0",
	}
	if err := SaveConfig(dir, cfg); err != nil {
		t.Fatalf("SaveConfig: %v", err)
	}
	if !ShouldCheckToday(LoadConfig(dir), time.Now().UTC()) {
		t.Fatal("expected ShouldCheckToday to be true after 25h")
	}

	if err := SaveState(dir, State{Status: "updating", Percent: 40, TargetVersion: "1.1.0"}); err != nil {
		t.Fatalf("SaveState: %v", err)
	}
	busy, st := IsInProgress(dir)
	if !busy || st.Percent != 40 {
		t.Fatalf("expected IsInProgress=true (40%%), got %v (%d%%)", busy, st.Percent)
	}

	status := BuildStatus(dir)
	if !status.UpdateAvailable || status.RuntimeMode != ModeWindowsDesktop {
		t.Fatalf("unexpected BuildStatus: %+v", status)
	}
}
