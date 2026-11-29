package updater

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestCompareVersions(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"0.2.0", "0.2.0", 0},
		{"v0.2.0", "0.2.0", 0},
		{"0.2.0", "0.2", 0},
		{"0.2.0", "0.3.0", -1},
		{"0.10.0", "0.2.0", 1},
		{"1.0.0", "0.9.9", 1},
		{"0.3.0-beta.1", "0.3.0", -1},
		{"0.3.0", "0.3.0-beta.1", 1},
		{"0.3.0-beta.2", "0.3.0-beta.10", -1},
		{"0.3.0-alpha.1", "0.3.0-beta.1", -1},
		{"0.3.0+build.1", "0.3.0+build.2", 0},
	}
	for _, tc := range cases {
		got := CompareVersions(tc.a, tc.b)
		if got != tc.want {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCheckGitHubFallbackStable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/jeanlyn/NebulaDesk/releases/latest" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(ghRelease{
			TagName:     "v0.3.0",
			Body:        "## Highlights\n- Auto-update support",
			HTMLURL:     "https://github.com/jeanlyn/NebulaDesk/releases/tag/v0.3.0",
			PublishedAt: "2026-11-29T10:00:00Z",
		})
	}))
	defer srv.Close()

	svc := &Service{
		Repo:           "jeanlyn/NebulaDesk",
		APIBaseURL:     srv.URL,
		HTTPClient:     srv.Client(),
		CurrentVersion: func() string { return "0.2.0" },
		NativeEnabled:  func() bool { return false },
	}

	info, err := svc.Check(context.Background(), false)
	if err != nil {
		t.Fatalf("Check failed: %v", err)
	}
	if info == nil {
		t.Fatalf("expected release info, got nil")
	}
	if info.Version != "0.3.0" {
		t.Errorf("Version = %q, want 0.3.0", info.Version)
	}
	if info.CanAutoInstall {
		t.Errorf("expected CanAutoInstall=false in fallback mode")
	}
	if info.HTMLURL != "https://github.com/jeanlyn/NebulaDesk/releases/tag/v0.3.0" {
		t.Errorf("unexpected HTMLURL: %q", info.HTMLURL)
	}
	if info.Date.Year() != 2026 {
		t.Errorf("unexpected Date: %v", info.Date)
	}

	// Same version returns nil (up to date)
	svc.CurrentVersion = func() string { return "0.3.0" }
	info, err = svc.Check(context.Background(), false)
	if err != nil {
		t.Fatalf("Check up-to-date failed: %v", err)
	}
	if info != nil {
		t.Fatalf("expected nil when already up to date, got %+v", info)
	}
}

func TestCheckGitHubFallbackPrereleases(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/jeanlyn/NebulaDesk/releases" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode([]ghRelease{
			{TagName: "v0.4.0-draft", Draft: true},
			{TagName: "v0.3.0-beta.2", Prerelease: true, Body: "Beta notes", HTMLURL: "https://example.com/beta2"},
			{TagName: "v0.2.0", Prerelease: false, Body: "Stable notes"},
		})
	}))
	defer srv.Close()

	svc := &Service{
		Repo:           "jeanlyn/NebulaDesk",
		APIBaseURL:     srv.URL,
		HTTPClient:     srv.Client(),
		CurrentVersion: func() string { return "0.2.0" },
		NativeEnabled:  func() bool { return false },
	}

	info, err := svc.Check(context.Background(), true)
	if err != nil {
		t.Fatalf("Check prereleases failed: %v", err)
	}
	if info == nil || info.Version != "0.3.0-beta.2" || !info.Prerelease {
		t.Fatalf("expected 0.3.0-beta.2 prerelease, got %+v", info)
	}
}

func TestCheckNativePreferredAndInstall(t *testing.T) {
	var installedVer string
	svc := &Service{
		Repo:           "jeanlyn/NebulaDesk",
		CurrentVersion: func() string { return "0.2.0" },
		NativeEnabled:  func() bool { return true },
		NativeCheck: func(_ context.Context, pre bool) (*ReleaseInfo, error) {
			return &ReleaseInfo{
				Version:        "0.3.0",
				Notes:          "- Faster graph rendering",
				Date:           time.Now(),
				CanAutoInstall: true,
			}, nil
		},
		NativeInstall: func(_ context.Context, info *ReleaseInfo, progress func(downloaded, total int64)) error {
			installedVer = info.Version
			if progress != nil {
				progress(512, 1024)
				progress(1024, 1024)
			}
			return nil
		},
	}

	info, err := svc.Check(context.Background(), false)
	if err != nil || info == nil {
		t.Fatalf("Check native failed: info=%v err=%v", info, err)
	}
	if !info.CanAutoInstall || info.Version != "0.3.0" {
		t.Fatalf("unexpected native info: %+v", info)
	}

	var lastDone, lastTotal int64
	if err := svc.Install(context.Background(), info, func(d, tot int64) {
		lastDone, lastTotal = d, tot
	}); err != nil {
		t.Fatalf("Install failed: %v", err)
	}
	if installedVer != "0.3.0" || lastDone != 1024 || lastTotal != 1024 {
		t.Fatalf("unexpected install result: ver=%q progress=%d/%d", installedVer, lastDone, lastTotal)
	}
}

func TestFormatBytes(t *testing.T) {
	if got := FormatBytes(512); got != "512 B" {
		t.Errorf("got %q", got)
	}
	if got := FormatBytes(2048); got != "2 KB" {
		t.Errorf("got %q", got)
	}
	if got := FormatBytes(3 * 1024 * 1024); got != "3.0 MB" {
		t.Errorf("got %q", got)
	}
}
