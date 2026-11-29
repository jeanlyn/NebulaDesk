package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"nebula_client/internal/updater"
)

func TestSoftwareUpdateNativeLifecycleUI(t *testing.T) {
	a := newTestApp(t)
	a.CurrentTab().Graph.Simulating = false

	var relaunched bool
	var installCalled bool
	a.Updater = &updater.Service{
		Repo:           "jeanlyn/NebulaDesk",
		CurrentVersion: func() string { return "0.2.0" },
		NativeEnabled:  func() bool { return true },
		NativeCheck: func(_ context.Context, _ bool) (*updater.ReleaseInfo, error) {
			return &updater.ReleaseInfo{
				Version:        "0.3.0",
				Notes:          "## Highlights\n- Signed delta auto-updates\n- Improved graph zoom",
				Date:           time.Date(2026, 11, 29, 10, 0, 0, 0, time.UTC),
				HTMLURL:        "https://github.com/jeanlyn/NebulaDesk/releases/tag/v0.3.0",
				CanAutoInstall: true,
			}, nil
		},
		NativeInstall: func(_ context.Context, info *updater.ReleaseInfo, progress func(downloaded, total int64)) error {
			installCalled = true
			if progress != nil {
				progress(512*1024, 1024*1024)
				progress(1024*1024, 1024*1024)
			}
			return nil
		},
		Relaunch: func() { relaunched = true },
	}

	tt := ui.NewTesterWith(a.View, 1380, 860, ui.TesterOptions{Dark: true})

	// 1. Initial status bar shows current version pill
	if !tt.HasText("v0.2.0") {
		t.Fatalf("expected status bar to display current version v0.2.0")
	}

	// 2. Background check discovers v0.3.0 without interrupting with a modal
	a.CheckForUpdates(false)
	tt.Frame()
	if a.UpdateModalOpen {
		t.Fatalf("background update check should not pop open a modal")
	}
	if !tt.HasText("↑ v0.3.0") {
		t.Fatalf("expected status bar badge ↑ v0.3.0 after background check")
	}

	// 3. Clicking the status bar badge opens the Software Update modal with release notes
	if err := tt.Click("↑ v0.3.0"); err != nil {
		t.Fatalf("click update badge: %v", err)
	}
	tt.Frame()
	if !a.UpdateModalOpen {
		t.Fatalf("expected UpdateModalOpen to be true")
	}
	for _, want := range []string{"Software Update", "NebulaDesk v0.3.0 is available", "Signed delta auto-updates", "Download & Install"} {
		if !tt.HasText(want) {
			t.Errorf("expected update modal to contain %q", want)
		}
	}

	// 4. Clicking Download & Install downloads, verifies, and transitions to ReadyToRestart
	if err := tt.Click("Download & Install"); err != nil {
		t.Fatalf("click Download & Install: %v", err)
	}
	tt.Frame()
	if !installCalled {
		t.Fatalf("expected NativeInstall to be invoked")
	}
	if a.UpdateStatus != UpdateReadyToRestart {
		t.Fatalf("expected UpdateReadyToRestart, got %v", a.UpdateStatus)
	}
	if !tt.HasText("Restart Now") || !tt.HasText("↻ Restart to v0.3.0") {
		t.Errorf("expected Restart Now button and status bar restart pill")
	}

	// 5. Clicking Restart Now triggers Relaunch
	if err := tt.Click("Restart Now"); err != nil {
		t.Fatalf("click Restart Now: %v", err)
	}
	if !relaunched {
		t.Fatalf("expected Relaunch to be invoked")
	}
}

func TestSoftwareUpdateSkipAndFallbackUI(t *testing.T) {
	a := newTestApp(t)
	a.CurrentTab().Graph.Simulating = false

	var openedURL string
	a.Updater = &updater.Service{
		Repo:           "jeanlyn/NebulaDesk",
		CurrentVersion: func() string { return "0.2.0" },
		NativeEnabled:  func() bool { return true },
		NativeCheck: func(_ context.Context, _ bool) (*updater.ReleaseInfo, error) {
			return &updater.ReleaseInfo{
				Version:        "0.3.0",
				Notes:          "- Manual download fallback test",
				HTMLURL:        "https://github.com/jeanlyn/NebulaDesk/releases/tag/v0.3.0",
				CanAutoInstall: false,
			}, nil
		},
		OpenExternal: func(url string) error {
			openedURL = url
			return nil
		},
	}

	tt := ui.NewTesterWith(a.View, 1380, 860, ui.TesterOptions{Dark: true})

	// Manual check opens modal and shows GitHub download button when CanAutoInstall is false
	a.OpenUpdateModal(true)
	tt.Frame()
	if !tt.HasText("Download on GitHub ↗") {
		t.Fatalf("expected manual download button when CanAutoInstall is false")
	}

	if err := tt.Click("Download on GitHub ↗"); err != nil {
		t.Fatalf("click Download on GitHub: %v", err)
	}
	if openedURL != "https://github.com/jeanlyn/NebulaDesk/releases/tag/v0.3.0" {
		t.Fatalf("unexpected opened URL: %q", openedURL)
	}

	// Skip Version persists choice and suppresses background re-notifications for v0.3.0
	if err := tt.Click("Skip Version"); err != nil {
		t.Fatalf("click Skip Version: %v", err)
	}
	tt.Frame()
	if a.Config.Update.SkippedVersion != "0.3.0" {
		t.Fatalf("expected SkippedVersion=0.3.0, got %q", a.Config.Update.SkippedVersion)
	}
	a.CheckForUpdates(false)
	tt.Frame()
	if a.UpdateStatus == UpdateAvailable {
		t.Fatalf("background check should ignore skipped version 0.3.0")
	}

	// Manual check still surfaces the skipped version if the user asks explicitly
	a.OpenUpdateModal(true)
	tt.Frame()
	if a.UpdateStatus != UpdateAvailable {
		t.Fatalf("manual check should show skipped version 0.3.0, got status %v", a.UpdateStatus)
	}
}
