package updater

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const (
	// DefaultGitHubRepo is the canonical GitHub repository hosting NebulaDesk releases.
	DefaultGitHubRepo = "jeanlyn/NebulaDesk"
	// ReleasesPageURL is the human-facing GitHub Releases page.
	ReleasesPageURL = "https://github.com/" + DefaultGitHubRepo + "/releases"
	// DefaultAPIBaseURL is the GitHub REST API origin.
	DefaultAPIBaseURL = "https://api.github.com"
)

// FallbackVersion is used when mygo.App.Version() is empty (e.g., `go run .` or bare `go build`).
// It can be overridden at link time with:
//   -ldflags "-X nebula_client/internal/updater.FallbackVersion=0.3.0"
var FallbackVersion = "0.3.0"

// ReleaseInfo describes a newer release discovered either from mygo's signed update
// manifest or from the GitHub Releases API fallback.
type ReleaseInfo struct {
	Version        string
	Notes          string
	Date           time.Time
	HTMLURL        string
	Prerelease     bool
	CanAutoInstall bool

	nativeUpdate *mygo.Update
}

// Service manages update checking, verified in-place installation, and fallback
// release discovery when self-updating is unavailable (dev builds, .deb/.rpm, etc.).
type Service struct {
	Repo           string
	APIBaseURL     string
	HTTPClient     *http.Client
	CurrentVersion func() string
	NativeEnabled  func() bool
	NativeCheck    func(ctx context.Context, includePrereleases bool) (*ReleaseInfo, error)
	NativeInstall  func(ctx context.Context, info *ReleaseInfo, progress func(downloaded, total int64)) error
	Relaunch       func()
	OpenExternal   func(url string) error
}

// NewDefaultService constructs a Service wired to MyGo's signed native updater
// and GitHub Releases fallback.
func NewDefaultService() *Service {
	s := &Service{
		Repo:       DefaultGitHubRepo,
		APIBaseURL: DefaultAPIBaseURL,
		HTTPClient: &http.Client{
			Timeout: 15 * time.Second,
			Transport: &http.Transport{
				Proxy: http.ProxyFromEnvironment,
			},
		},
		CurrentVersion: func() string {
			if v := strings.TrimSpace(mygo.App.Version()); v != "" {
				return NormalizeVersion(v)
			}
			return NormalizeVersion(FallbackVersion)
		},
		NativeEnabled: func() bool {
			return mygo.Updater.Enabled()
		},
		Relaunch: func() {
			mygo.App.Relaunch()
		},
		OpenExternal: func(url string) error {
			return mygo.Shell.OpenExternal(url)
		},
	}

	s.NativeCheck = func(ctx context.Context, includePrereleases bool) (*ReleaseInfo, error) {
		mygo.Updater.SetPrereleases(includePrereleases)
		up, err := mygo.Updater.Check(ctx)
		if err != nil {
			return nil, err
		}
		if up == nil {
			return nil, nil
		}
		ver := NormalizeVersion(up.Version)
		return &ReleaseInfo{
			Version:        ver,
			Notes:          strings.TrimSpace(up.Notes),
			Date:           up.Date,
			HTMLURL:        s.TagURL(ver),
			Prerelease:     IsPrerelease(ver),
			CanAutoInstall: true,
			nativeUpdate:   up,
		}, nil
	}

	s.NativeInstall = func(ctx context.Context, info *ReleaseInfo, progress func(downloaded, total int64)) error {
		if info == nil || info.nativeUpdate == nil {
			return errors.New("in-app update package is not available for this build")
		}
		return info.nativeUpdate.Install(ctx, progress)
	}

	return s
}

// Version returns the normalized current application version (without leading "v").
func (s *Service) Version() string {
	if s != nil && s.CurrentVersion != nil {
		if v := NormalizeVersion(s.CurrentVersion()); v != "" {
			return v
		}
	}
	return NormalizeVersion(FallbackVersion)
}

// CanSelfUpdate reports whether this build can download, verify, and swap itself in-place.
func (s *Service) CanSelfUpdate() bool {
	if s == nil || s.NativeEnabled == nil {
		return false
	}
	return s.NativeEnabled()
}

// TagURL returns the GitHub release page URL for a version tag.
func (s *Service) TagURL(version string) string {
	repo := s.repo()
	v := NormalizeVersion(version)
	if v == "" {
		return "https://github.com/" + repo + "/releases"
	}
	return "https://github.com/" + repo + "/releases/tag/v" + v
}

// ReleasesURL returns the repository's GitHub Releases index URL.
func (s *Service) ReleasesURL() string {
	return "https://github.com/" + s.repo() + "/releases"
}

func (s *Service) repo() string {
	if s != nil && strings.TrimSpace(s.Repo) != "" {
		return strings.TrimSpace(s.Repo)
	}
	return DefaultGitHubRepo
}

func (s *Service) apiBase() string {
	if s != nil && strings.TrimSpace(s.APIBaseURL) != "" {
		return strings.TrimRight(strings.TrimSpace(s.APIBaseURL), "/")
	}
	return DefaultAPIBaseURL
}

func (s *Service) httpClient() *http.Client {
	if s != nil && s.HTTPClient != nil {
		return s.HTTPClient
	}
	return &http.Client{Timeout: 15 * time.Second}
}

// Check inspects the configured update channel and returns a ReleaseInfo if a newer
// version exists, or nil when the running version is already up to date.
//
// When MyGo's signed native updater is enabled, Check queries the signed manifest.
// Otherwise (development builds, package-manager installs such as .deb/.rpm, or
// unsigned builds), Check gracefully falls back to the GitHub Releases API so users
// are still notified and can open the release page with one click.
func (s *Service) Check(ctx context.Context, includePrereleases bool) (*ReleaseInfo, error) {
	if s == nil {
		return nil, errors.New("updater service is nil")
	}
	if s.CanSelfUpdate() && s.NativeCheck != nil {
		info, err := s.NativeCheck(ctx, includePrereleases)
		if err != nil {
			if errors.Is(err, mygo.ErrUpdatesDisabled) {
				return s.checkGitHubFallback(ctx, includePrereleases)
			}
			return nil, err
		}
		if info == nil {
			return nil, nil
		}
		info.Version = NormalizeVersion(info.Version)
		if info.HTMLURL == "" {
			info.HTMLURL = s.TagURL(info.Version)
		}
		if CompareVersions(info.Version, s.Version()) <= 0 {
			return nil, nil
		}
		return info, nil
	}
	return s.checkGitHubFallback(ctx, includePrereleases)
}

// Install downloads, verifies (Ed25519 + SHA-256), and stages the update in-place.
func (s *Service) Install(ctx context.Context, info *ReleaseInfo, progress func(downloaded, total int64)) error {
	if s == nil || s.NativeInstall == nil {
		return errors.New("in-app installation is not available for this build")
	}
	if info == nil || !info.CanAutoInstall {
		return errors.New("this release cannot be installed automatically in the current environment")
	}
	return s.NativeInstall(ctx, info, progress)
}

// OpenReleasePage opens the given release URL (or the repository releases index) in the user's browser.
func (s *Service) OpenReleasePage(url string) error {
	if strings.TrimSpace(url) == "" {
		url = s.ReleasesURL()
	}
	if s != nil && s.OpenExternal != nil {
		return s.OpenExternal(url)
	}
	return mygo.Shell.OpenExternal(url)
}

type ghRelease struct {
	TagName     string `json:"tag_name"`
	Name        string `json:"name"`
	Body        string `json:"body"`
	Draft       bool   `json:"draft"`
	Prerelease  bool   `json:"prerelease"`
	HTMLURL     string `json:"html_url"`
	PublishedAt string `json:"published_at"`
}

func (s *Service) checkGitHubFallback(ctx context.Context, includePrereleases bool) (*ReleaseInfo, error) {
	current := s.Version()
	if !includePrereleases {
		url := fmt.Sprintf("%s/repos/%s/releases/latest", s.apiBase(), s.repo())
		rel, status, err := s.fetchSingleRelease(ctx, url)
		if err != nil {
			if status == http.StatusNotFound {
				return nil, nil
			}
			return nil, err
		}
		return s.releaseToInfo(rel, current), nil
	}

	url := fmt.Sprintf("%s/repos/%s/releases?per_page=15", s.apiBase(), s.repo())
	rels, status, err := s.fetchReleaseList(ctx, url)
	if err != nil {
		if status == http.StatusNotFound {
			return nil, nil
		}
		return nil, err
	}

	var best *ghRelease
	for i := range rels {
		r := &rels[i]
		if r.Draft {
			continue
		}
		ver := NormalizeVersion(r.TagName)
		if ver == "" {
			continue
		}
		if best == nil || CompareVersions(ver, NormalizeVersion(best.TagName)) > 0 {
			best = r
		}
	}
	if best == nil {
		return nil, nil
	}
	return s.releaseToInfo(best, current), nil
}

func (s *Service) releaseToInfo(rel *ghRelease, current string) *ReleaseInfo {
	if rel == nil || rel.Draft {
		return nil
	}
	ver := NormalizeVersion(rel.TagName)
	if ver == "" || CompareVersions(ver, current) <= 0 {
		return nil
	}
	published, _ := time.Parse(time.RFC3339, rel.PublishedAt)
	htmlURL := strings.TrimSpace(rel.HTMLURL)
	if htmlURL == "" {
		htmlURL = s.TagURL(ver)
	}
	return &ReleaseInfo{
		Version:        ver,
		Notes:          strings.TrimSpace(rel.Body),
		Date:           published,
		HTMLURL:        htmlURL,
		Prerelease:     rel.Prerelease || IsPrerelease(ver),
		CanAutoInstall: false,
	}
}

func (s *Service) doGitHubGet(ctx context.Context, url string) ([]byte, int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "NebulaDesk/"+s.Version())

	resp, err := s.httpClient().Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, resp.StatusCode, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("GitHub Releases API returned %s", resp.Status)
	}
	return body, resp.StatusCode, nil
}

func (s *Service) fetchSingleRelease(ctx context.Context, url string) (*ghRelease, int, error) {
	body, status, err := s.doGitHubGet(ctx, url)
	if err != nil {
		return nil, status, err
	}
	var rel ghRelease
	if err := json.Unmarshal(body, &rel); err != nil {
		return nil, status, fmt.Errorf("decode GitHub release: %w", err)
	}
	return &rel, status, nil
}

func (s *Service) fetchReleaseList(ctx context.Context, url string) ([]ghRelease, int, error) {
	body, status, err := s.doGitHubGet(ctx, url)
	if err != nil {
		return nil, status, err
	}
	var rels []ghRelease
	if err := json.Unmarshal(body, &rels); err != nil {
		return nil, status, fmt.Errorf("decode GitHub releases: %w", err)
	}
	return rels, status, nil
}

// NormalizeVersion strips whitespace and a leading "v" or "V" prefix.
func NormalizeVersion(v string) string {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	v = strings.TrimPrefix(v, "V")
	return v
}

// IsPrerelease reports whether a semver string carries a pre-release suffix (e.g. "0.3.0-beta.1").
func IsPrerelease(v string) bool {
	v = NormalizeVersion(v)
	v, _, _ = strings.Cut(v, "+")
	_, pre, has := strings.Cut(v, "-")
	return has && strings.TrimSpace(pre) != ""
}

// CompareVersions compares semantic version strings (with or without leading "v").
// It returns -1 if a < b, 0 if a == b, and +1 if a > b.
// Pre-release versions sort before their corresponding final release (e.g. 0.3.0-beta.2 < 0.3.0-beta.10 < 0.3.0).
func CompareVersions(a, b string) int {
	a = NormalizeVersion(a)
	b = NormalizeVersion(b)
	a, _, _ = strings.Cut(a, "+")
	b, _, _ = strings.Cut(b, "+")

	aMain, aPre, aHasPre := strings.Cut(a, "-")
	bMain, bPre, bHasPre := strings.Cut(b, "-")

	if cmp := compareDotParts(aMain, bMain, true); cmp != 0 {
		return cmp
	}
	if !aHasPre && !bHasPre {
		return 0
	}
	if !aHasPre {
		return 1
	}
	if !bHasPre {
		return -1
	}
	return compareDotParts(aPre, bPre, false)
}

func compareDotParts(a, b string, padZero bool) int {
	ap := strings.Split(a, ".")
	bp := strings.Split(b, ".")
	n := max(len(ap), len(bp))
	for i := 0; i < n; i++ {
		if i >= len(ap) {
			if padZero {
				if v, err := strconv.Atoi(bp[i]); err == nil && v == 0 {
					continue
				}
			}
			return -1
		}
		if i >= len(bp) {
			if padZero {
				if v, err := strconv.Atoi(ap[i]); err == nil && v == 0 {
					continue
				}
			}
			return 1
		}
		ai, aErr := strconv.Atoi(ap[i])
		bi, bErr := strconv.Atoi(bp[i])
		switch {
		case aErr == nil && bErr == nil:
			if ai < bi {
				return -1
			}
			if ai > bi {
				return 1
			}
		case aErr == nil && bErr != nil:
			// Per SemVer 2.0.0: numeric identifiers have lower precedence than non-numeric.
			return -1
		case aErr != nil && bErr == nil:
			return 1
		default:
			if ap[i] < bp[i] {
				return -1
			}
			if ap[i] > bp[i] {
				return 1
			}
		}
	}
	return 0
}

// FormatBytes formats a byte count into a compact human-readable string (e.g. "3.4 MB").
func FormatBytes(n int64) string {
	if n < 0 {
		return "0 B"
	}
	const (
		kb = 1024
		mb = 1024 * kb
		gb = 1024 * mb
	)
	switch {
	case n >= gb:
		return fmt.Sprintf("%.2f GB", float64(n)/float64(gb))
	case n >= mb:
		return fmt.Sprintf("%.1f MB", float64(n)/float64(mb))
	case n >= kb:
		return fmt.Sprintf("%.0f KB", float64(n)/float64(kb))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
