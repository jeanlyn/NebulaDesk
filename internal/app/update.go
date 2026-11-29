package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"nebula_client/internal/updater"
)

// UpdateStatus represents the lifecycle state of the in-app software updater.
type UpdateStatus int

const (
	UpdateIdle UpdateStatus = iota
	UpdateChecking
	UpdateUpToDate
	UpdateAvailable
	UpdateDownloading
	UpdateReadyToRestart
	UpdateError
)

const (
	updateStartupDelay  = 8 * time.Second
	updateCheckInterval = 24 * time.Hour
)

// AppVersion returns the normalized running version string (e.g. "0.2.0").
func (a *App) AppVersion() string {
	if a.Updater != nil {
		return a.Updater.Version()
	}
	return updater.NormalizeVersion(updater.FallbackVersion)
}

// BuildAppMenu builds the native application menu bar with a localized
// "Check for Updates…" item that keeps a live badge when an update is ready.
func (a *App) BuildAppMenu() *mygo.Menu {
	tr := a.Tr()
	checkItem := &mygo.MenuItem{
		ID:    "check-for-updates",
		Label: tr.UpdateMenuItem,
		Click: func(_ *mygo.MenuItem, _ *mygo.Window) {
			a.OpenUpdateModal(true)
			if a.Win != nil {
				a.Win.Invalidate()
			}
		},
	}
	a.UpdateMenuItem = checkItem
	a.syncUpdateMenuItem()

	return mygo.NewMenu([]*mygo.MenuItem{
		{
			Label: "NebulaDesk",
			Submenu: []*mygo.MenuItem{
				{Role: mygo.RoleAbout},
				checkItem,
				mygo.Separator(),
				{Role: mygo.RoleServices},
				mygo.Separator(),
				{Role: mygo.RoleHide},
				{Role: mygo.RoleHideOthers},
				{Role: mygo.RoleUnhide},
				mygo.Separator(),
				{Role: mygo.RoleQuit},
			},
		},
		{Role: mygo.RoleEditMenu},
		{Role: mygo.RoleWindowMenu},
	})
}

func (a *App) syncUpdateMenuItem() {
	if a.UpdateMenuItem == nil {
		return
	}
	tr := a.Tr()
	a.UpdateMenuItem.SetLabel(tr.UpdateMenuItem)
	switch a.UpdateStatus {
	case UpdateAvailable:
		if a.UpdateAvailable != nil {
			a.UpdateMenuItem.SetBadge("v" + a.UpdateAvailable.Version)
			a.UpdateMenuItem.SetBadgeShape(mygo.BadgeShapePill)
			a.UpdateMenuItem.SetBadgeColor("#6366f1")
			a.UpdateMenuItem.SetBadgeTextColor("#ffffff")
		}
	case UpdateReadyToRestart:
		if a.UpdateAvailable != nil {
			a.UpdateMenuItem.SetBadge("↻ v" + a.UpdateAvailable.Version)
			a.UpdateMenuItem.SetBadgeShape(mygo.BadgeShapePill)
			a.UpdateMenuItem.SetBadgeColor("#10b981")
			a.UpdateMenuItem.SetBadgeTextColor("#ffffff")
		}
	default:
		a.UpdateMenuItem.SetBadge("")
	}
}

// StartAutoUpdateLoop launches a low-overhead background goroutine that checks for updates
// shortly after launch and once every 24 hours while NebulaDesk remains open.
func (a *App) StartAutoUpdateLoop() {
	if a.Updater == nil {
		return
	}
	a.StopAutoUpdateLoop()

	ctx, cancel := context.WithCancel(context.Background())
	a.updateLoopCancel = cancel

	go func() {
		timer := time.NewTimer(updateStartupDelay)
		defer timer.Stop()

		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}

		a.triggerBackgroundUpdateCheck()

		ticker := time.NewTicker(updateCheckInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				a.triggerBackgroundUpdateCheck()
			}
		}
	}()
}

// StopAutoUpdateLoop stops any background update timers and cancels in-flight update I/O.
func (a *App) StopAutoUpdateLoop() {
	if a.updateLoopCancel != nil {
		a.updateLoopCancel()
		a.updateLoopCancel = nil
	}
	if a.updateCheckCancel != nil {
		a.updateCheckCancel()
		a.updateCheckCancel = nil
	}
	if a.updateInstallCancel != nil {
		a.updateInstallCancel()
		a.updateInstallCancel = nil
	}
}

func (a *App) triggerBackgroundUpdateCheck() {
	run := func() {
		if !a.Config.Update.AutoCheckEnabled() {
			return
		}
		if a.UpdateStatus == UpdateChecking || a.UpdateStatus == UpdateDownloading || a.UpdateStatus == UpdateReadyToRestart {
			return
		}
		a.CheckForUpdates(false)
	}
	if a.Win != nil {
		a.Win.Update(run)
	} else {
		run()
	}
}

// OpenUpdateModal opens the Software Update modal and optionally initiates a fresh check.
func (a *App) OpenUpdateModal(triggerCheck bool) {
	a.UpdateModalOpen = true
	if triggerCheck && a.UpdateStatus != UpdateChecking && a.UpdateStatus != UpdateDownloading && a.UpdateStatus != UpdateReadyToRestart {
		a.CheckForUpdates(true)
	}
}

// CheckForUpdates checks for a newer NebulaDesk release.
// When manual is false (background check), errors stay silent and skipped versions stay hidden.
func (a *App) CheckForUpdates(manual bool) {
	if a.Updater == nil {
		return
	}
	if a.UpdateStatus == UpdateChecking || a.UpdateStatus == UpdateDownloading || a.UpdateStatus == UpdateReadyToRestart {
		return
	}

	if a.updateCheckCancel != nil {
		a.updateCheckCancel()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	a.updateCheckCancel = cancel

	includePre := a.Config.Update.IncludePrereleases
	skipped := updater.NormalizeVersion(a.Config.Update.SkippedVersion)

	if manual {
		a.UpdateStatus = UpdateChecking
		a.UpdateError = ""
		a.syncUpdateMenuItem()
	}

	svc := a.Updater
	a.RunAsync(func() func() {
		info, err := svc.Check(ctx, includePre)
		checkedAt := time.Now().UTC().Format(time.RFC3339)

		return func() {
			a.updateCheckCancel = nil
			if errors.Is(err, context.Canceled) {
				if manual && a.UpdateStatus == UpdateChecking {
					a.UpdateStatus = UpdateIdle
				}
				return
			}
			if err != nil {
				if manual {
					a.UpdateStatus = UpdateError
					a.UpdateError = err.Error()
					a.syncUpdateMenuItem()
				}
				return
			}

			a.Config.Update.LastCheckAt = checkedAt
			_ = a.Store.Save(a.Config)

			if info == nil {
				a.UpdateAvailable = nil
				a.UpdateError = ""
				if manual || a.UpdateStatus != UpdateReadyToRestart {
					a.UpdateStatus = UpdateUpToDate
				}
				a.syncUpdateMenuItem()
				return
			}

			// Silent background checks respect the user's skipped version until a newer release ships.
			if !manual && skipped != "" && updater.CompareVersions(info.Version, skipped) <= 0 {
				a.UpdateAvailable = nil
				a.UpdateStatus = UpdateUpToDate
				a.syncUpdateMenuItem()
				return
			}

			a.UpdateAvailable = info
			a.UpdateError = ""
			a.UpdateStatus = UpdateAvailable
			a.syncUpdateMenuItem()
		}
	})
}

// StartUpdateInstall downloads, verifies, and stages the available update in-place.
func (a *App) StartUpdateInstall() {
	if a.Updater == nil || a.UpdateAvailable == nil {
		return
	}
	if !a.UpdateAvailable.CanAutoInstall {
		a.OpenUpdateReleasePage()
		return
	}
	if a.UpdateStatus == UpdateDownloading || a.UpdateStatus == UpdateReadyToRestart {
		return
	}

	if a.updateInstallCancel != nil {
		a.updateInstallCancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.updateInstallCancel = cancel

	info := a.UpdateAvailable
	a.UpdateStatus = UpdateDownloading
	a.UpdateDownloaded = 0
	a.UpdateTotal = 0
	a.UpdateError = ""
	a.syncUpdateMenuItem()

	svc := a.Updater
	var lastPush time.Time
	a.RunAsync(func() func() {
		err := svc.Install(ctx, info, func(downloaded, total int64) {
			now := time.Now()
			if now.Sub(lastPush) < 80*time.Millisecond && (total <= 0 || downloaded < total) {
				return
			}
			lastPush = now
			d, tot := downloaded, total
			if a.Win != nil {
				a.Win.Update(func() {
					a.UpdateDownloaded = d
					a.UpdateTotal = tot
				})
			} else {
				a.UpdateDownloaded = d
				a.UpdateTotal = tot
			}
		})

		return func() {
			a.updateInstallCancel = nil
			if errors.Is(err, context.Canceled) {
				a.UpdateStatus = UpdateAvailable
				a.UpdateDownloaded = 0
				a.UpdateTotal = 0
				a.syncUpdateMenuItem()
				return
			}
			if err != nil {
				a.UpdateStatus = UpdateError
				a.UpdateError = err.Error()
				a.syncUpdateMenuItem()
				return
			}
			a.UpdateStatus = UpdateReadyToRestart
			if a.UpdateTotal > 0 {
				a.UpdateDownloaded = a.UpdateTotal
			}
			a.UpdateError = ""
			a.syncUpdateMenuItem()
		}
	})
}

// CancelUpdateInstall aborts an active update download.
func (a *App) CancelUpdateInstall() {
	if a.updateInstallCancel != nil {
		a.updateInstallCancel()
	}
}

// SkipAvailableUpdate persists the offered version as skipped so background checks won't badge it again.
func (a *App) SkipAvailableUpdate() {
	if a.UpdateAvailable == nil {
		a.UpdateModalOpen = false
		return
	}
	ver := a.UpdateAvailable.Version
	a.Config.Update.SkippedVersion = ver
	_ = a.Store.Save(a.Config)
	a.UpdateAvailable = nil
	a.UpdateStatus = UpdateIdle
	a.UpdateModalOpen = false
	a.ToastQueue = fmt.Sprintf(a.Tr().UpdateSkippedToast, ver)
	a.syncUpdateMenuItem()
}

// RestartToApplyUpdate cleanly closes active database sessions and relaunches NebulaDesk into the staged update.
func (a *App) RestartToApplyUpdate() {
	if a.Client != nil {
		a.Client.Close()
	}
	a.StopAutoUpdateLoop()
	if a.Updater != nil && a.Updater.Relaunch != nil {
		a.Updater.Relaunch()
	}
}

// OpenUpdateReleasePage opens the active release page (or GitHub Releases index) in the default browser.
func (a *App) OpenUpdateReleasePage() {
	if a.Updater == nil {
		return
	}
	target := a.Updater.ReleasesURL()
	if a.UpdateAvailable != nil && a.UpdateAvailable.HTMLURL != "" {
		target = a.UpdateAvailable.HTMLURL
	}
	if err := a.Updater.OpenReleasePage(target); err != nil {
		a.setStatus(err.Error(), true)
	}
}

// renderStatusBarUpdatePill draws the VS Code / Cursor-style version & update indicator in the bottom status bar.
func (a *App) renderStatusBarUpdatePill(c *ui.Context, t *ui.Theme) {
	tr := a.Tr()
	var (
		label      string
		tip        string
		bg         ui.Color
		border     ui.Color
		textColor  ui.Color
		accentPill bool
		bold       bool
	)

	switch a.UpdateStatus {
	case UpdateReadyToRestart:
		ver := ""
		if a.UpdateAvailable != nil {
			ver = a.UpdateAvailable.Version
		}
		label = fmt.Sprintf(tr.UpdateRestartBadge, ver)
		tip = tr.UpdateRestartTip
		bg = t.Success.Alpha(0.18)
		border = t.Success.Alpha(0.55)
		textColor = t.Success
		accentPill = true
		bold = true
	case UpdateDownloading:
		pct := 0
		if a.UpdateTotal > 0 {
			pct = int(float64(a.UpdateDownloaded) * 100 / float64(a.UpdateTotal))
			if pct > 100 {
				pct = 100
			}
		}
		if a.UpdateTotal > 0 {
			label = fmt.Sprintf("↓ %d%%", pct)
		} else {
			label = "↓ …"
		}
		tip = tr.UpdateModalTitle
		bg = t.Accent.Alpha(0.18)
		border = t.Accent.Alpha(0.5)
		textColor = t.Accent
		accentPill = true
		bold = true
	case UpdateAvailable:
		ver := ""
		if a.UpdateAvailable != nil {
			ver = a.UpdateAvailable.Version
		}
		label = fmt.Sprintf(tr.UpdateAvailBadgeFmt, ver)
		tip = fmt.Sprintf(tr.UpdateAvailTipFmt, ver)
		bg = t.Accent.Alpha(0.18)
		border = t.Accent.Alpha(0.55)
		textColor = t.Accent
		accentPill = true
		bold = true
	case UpdateChecking:
		label = "⟳ " + tr.UpdateCheckingBadge
		tip = tr.UpdateVersionTip
		textColor = t.TextMuted
	default:
		label = "v" + a.AppVersion()
		tip = tr.UpdateVersionTip
		textColor = t.TextMuted
	}

	pill := ui.Row(c.Key("status-update-pill")).
		Padding(1, 7).
		Radius(4).
		AlignItems(ui.Center).
		Cursor(ui.CursorPointer).
		Tooltip(tip)
	if accentPill {
		pill.Background(bg).Border(1, border)
	}
	if pill.Hovered() {
		if accentPill {
			pill.Background(bg.Alpha(0.32))
		} else {
			pill.Background(t.SurfaceHover)
		}
	}
	pill.Children(func() {
		txt := ui.Text(c, label).FontSize(11).TextColor(textColor).SingleLine()
		if bold {
			txt.Bold()
		}
	})
	if pill.Clicked() {
		shouldCheck := a.UpdateStatus == UpdateIdle || a.UpdateStatus == UpdateUpToDate || a.UpdateStatus == UpdateError
		a.OpenUpdateModal(shouldCheck)
	}
}

// renderUpdateModal draws the native Software Update dialog styled with NebulaDesk's theme.
func (a *App) renderUpdateModal(c *ui.Context, t *ui.Theme) {
	tr := a.Tr()
	ui.Modal(c, &a.UpdateModalOpen, func() {
		ui.Column(c).Width(560).Gap(12).Children(func() {
			// Header
			ui.Row(c).FillWidth().Justify(ui.SpaceBetween).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(32, 32).Radius(8).
						Gradient(ui.Hex("#1e2959"), ui.Hex("#3b2896"), 135).
						Border(1, ui.Hex("#38e8ff").Alpha(0.45)).
						Center().
						Children(func() {
							ui.Icon(c, brandIcon).Size(20, 20).TextColor(ui.Hex("#67e8f9"))
						})
					ui.Column(c).Gap(2).Children(func() {
						ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
							ui.Text(c, tr.UpdateModalTitle).Bold().FontSize(16)
							ui.Box(c).Padding(1, 7).Radius(4).
								Background(t.SurfaceHover).Border(1, t.Border).
								Children(func() {
									ui.Text(c, "v"+a.AppVersion()).FontSize(10.5).Bold().TextColor(t.TextMuted).SingleLine()
								})
						})
						ui.Text(c, tr.UpdateModalSubtitle).FontSize(11.5).TextColor(t.TextMuted)
					})
				})
				if ui.Button(c, "✕").Padding(4, 8).Clicked() {
					a.UpdateModalOpen = false
				}
			})

			ui.Divider(c)

			// Body by status
			switch a.UpdateStatus {
			case UpdateChecking:
				ui.Column(c).FillWidth().Padding(14).Gap(10).Radius(8).
					Background(t.Surface).Border(1, t.Border).
					Children(func() {
						ui.Text(c, tr.UpdateCheckingDesc).FontSize(12.5)
						ui.Progress(c, -1).FillWidth()
					})

			case UpdateAvailable:
				info := a.UpdateAvailable
				if info != nil {
					a.renderUpdateAvailableBody(c, t, info)
				}

			case UpdateDownloading:
				a.renderUpdateDownloadingBody(c, t)

			case UpdateReadyToRestart:
				ver := ""
				if a.UpdateAvailable != nil {
					ver = a.UpdateAvailable.Version
				}
				ui.Column(c).FillWidth().Padding(14).Gap(6).Radius(8).
					Background(t.Success.Alpha(0.12)).Border(1, t.Success.Alpha(0.45)).
					Children(func() {
						ui.Text(c, "✓ "+tr.UpdateReadyTitle).Bold().FontSize(13.5).TextColor(t.Success)
						ui.Text(c, fmt.Sprintf(tr.UpdateReadyDescFmt, ver)).FontSize(12).TextColor(t.Text)
					})

			case UpdateError:
				ui.Column(c).FillWidth().Padding(12).Gap(6).Radius(8).
					Background(t.Danger.Alpha(0.12)).Border(1, t.Danger.Alpha(0.45)).
					Children(func() {
						ui.Text(c, tr.UpdateErrorTitle).Bold().FontSize(13).TextColor(t.Danger)
						ui.Text(c, a.UpdateError).FontSize(11.5).TextColor(t.Text).Selectable()
					})

			default: // UpdateIdle or UpdateUpToDate
				ui.Column(c).FillWidth().Padding(14).Gap(6).Radius(8).
					Background(t.Surface).Border(1, t.Border).
					Children(func() {
						ui.Text(c, "✓ "+tr.UpdateUpToDateTitle).Bold().FontSize(13.5).TextColor(t.Success)
						ui.Text(c, fmt.Sprintf(tr.UpdateUpToDateDesc, a.AppVersion())).FontSize(12).TextColor(t.TextMuted)
						if ts := formatLastCheckTime(a.Config.Update.LastCheckAt); ts != "" {
							ui.Text(c, fmt.Sprintf(tr.UpdateLastCheckFmt, ts)).FontSize(11).TextColor(t.TextMuted)
						}
					})
			}

			// Preferences strip (Auto-check & Beta channel)
			ui.Row(c).FillWidth().Gap(16).AlignItems(ui.Center).
				Padding(8, 10).Radius(6).Background(t.Surface).Border(1, t.Border).
				Children(func() {
					autoCheck := a.Config.Update.AutoCheckEnabled()
					if ui.Checkbox(c.Key("upd-auto-check"), &autoCheck, tr.UpdateAutoCheckLbl).Changed() {
						a.Config.Update.SetAutoCheck(autoCheck)
						_ = a.Store.Save(a.Config)
					}
					includePre := a.Config.Update.IncludePrereleases
					if ui.Checkbox(c.Key("upd-prereleases"), &includePre, tr.UpdateBetaChannelLbl).Changed() {
						a.Config.Update.IncludePrereleases = includePre
						_ = a.Store.Save(a.Config)
						if a.UpdateStatus != UpdateDownloading && a.UpdateStatus != UpdateReadyToRestart {
							a.CheckForUpdates(true)
						}
					}
				})

			// Footer Actions
			a.renderUpdateModalFooter(c, t)
		})
	})
}

func (a *App) renderUpdateAvailableBody(c *ui.Context, t *ui.Theme, info *updater.ReleaseInfo) {
	tr := a.Tr()

	// Version transition banner
	ui.Row(c).FillWidth().Padding(10, 12).Radius(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).
		Background(t.Accent.Alpha(0.12)).Border(1, t.Accent.Alpha(0.45)).
		Children(func() {
			ui.Column(c).Gap(3).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf(tr.UpdateNewVersionFmt, info.Version)).Bold().FontSize(13.5)
					if info.Prerelease {
						ui.Box(c).Padding(1, 6).Radius(4).Background(t.Warning.Alpha(0.22)).Children(func() {
							ui.Text(c, tr.UpdateBetaBadge).FontSize(10).Bold().TextColor(t.Warning).SingleLine()
						})
					}
				})
				sub := fmt.Sprintf("v%s  →  v%s", a.AppVersion(), info.Version)
				if !info.Date.IsZero() {
					sub += "  •  " + info.Date.Local().Format("2006-01-02")
				}
				ui.Text(c, sub).FontSize(11.5).TextColor(t.TextMuted)
			})
		})

	// Release notes card
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Text(c, tr.UpdateReleaseNotes).FontSize(10.5).Bold().TextColor(t.TextMuted)
		ui.Scroll(c.Key("upd-notes-scroll")).
			FillWidth().Height(200).
			Padding(10, 12).Radius(6).
			Background(t.Background).Border(1, t.Border).
			Children(func() {
				renderReleaseNotes(c, t, info.Notes, tr.UpdateNoNotes)
			})
	})

	if !info.CanAutoInstall {
		ui.Box(c).FillWidth().Padding(8, 10).Radius(6).
			Background(t.Warning.Alpha(0.10)).Border(1, t.Warning.Alpha(0.35)).
			Children(func() {
				ui.Text(c, tr.UpdateManualHint).FontSize(11).TextColor(t.TextMuted)
			})
	}
}

func (a *App) renderUpdateDownloadingBody(c *ui.Context, t *ui.Theme) {
	tr := a.Tr()
	val := -1.0
	pct := 0
	if a.UpdateTotal > 0 {
		val = float64(a.UpdateDownloaded) / float64(a.UpdateTotal)
		if val > 1 {
			val = 1
		}
		pct = int(val * 100)
	}

	ui.Column(c).FillWidth().Padding(14).Gap(10).Radius(8).
		Background(t.Surface).Border(1, t.Border).
		Children(func() {
			if a.UpdateTotal > 0 {
				ui.Text(c, fmt.Sprintf(
					tr.UpdateDownloadingFmt,
					updater.FormatBytes(a.UpdateDownloaded),
					updater.FormatBytes(a.UpdateTotal),
					pct,
				)).Bold().FontSize(12.5)
			} else {
				ui.Text(c, tr.UpdateCheckingBadge).Bold().FontSize(12.5)
			}
			ui.Progress(c, val).FillWidth()
			ui.Text(c, tr.UpdateVerifyHint).FontSize(11).TextColor(t.TextMuted)
		})
}

func (a *App) renderUpdateModalFooter(c *ui.Context, t *ui.Theme) {
	tr := a.Tr()
	ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		if ui.Button(c, tr.UpdateViewGitHubBtn).Clicked() {
			a.OpenUpdateReleasePage()
		}

		ui.Spacer(c)

		switch a.UpdateStatus {
		case UpdateChecking:
			if ui.Button(c, tr.CancelBtn).Clicked() {
				if a.updateCheckCancel != nil {
					a.updateCheckCancel()
				}
				a.UpdateModalOpen = false
			}

		case UpdateDownloading:
			if ui.Button(c, tr.UpdateCancelDlBtn).Clicked() {
				a.CancelUpdateInstall()
			}

		case UpdateReadyToRestart:
			if ui.Button(c, tr.UpdateLaterBtn).Clicked() {
				a.UpdateModalOpen = false
			}
			if ui.PrimaryButton(c, tr.UpdateRestartNowBtn).Clicked() {
				a.RestartToApplyUpdate()
			}

		case UpdateAvailable:
			if ui.Button(c, tr.UpdateSkipBtn).Clicked() {
				a.SkipAvailableUpdate()
			}
			if ui.Button(c, tr.UpdateLaterBtn).Clicked() {
				a.UpdateModalOpen = false
			}
			if a.UpdateAvailable != nil && a.UpdateAvailable.CanAutoInstall {
				if ui.PrimaryButton(c, tr.UpdateInstallBtn).Clicked() {
					a.StartUpdateInstall()
				}
			} else {
				if ui.PrimaryButton(c, tr.UpdateDownloadExtBtn).Clicked() {
					a.OpenUpdateReleasePage()
				}
			}

		default: // Idle, UpToDate, Error
			if ui.Button(c, tr.CancelBtn).Clicked() {
				a.UpdateModalOpen = false
			}
			if ui.PrimaryButton(c, tr.UpdateCheckNowBtn).Clicked() {
				a.CheckForUpdates(true)
			}
		}
	})
}

// renderReleaseNotes renders Markdown release notes cleanly in native GPU UI
// (headings, bullet lists, and paragraphs with selectable text).
func renderReleaseNotes(c *ui.Context, t *ui.Theme, raw, emptyText string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		ui.Text(c, emptyText).FontSize(12).TextColor(t.TextMuted)
		return
	}

	ui.Column(c).FillWidth().Gap(5).Children(func() {
		lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			switch {
			case strings.HasPrefix(trimmed, "### "):
				ui.Text(c, stripInlineMarkdown(strings.TrimPrefix(trimmed, "### "))).
					Bold().FontSize(12.5).TextColor(t.Text).Margin(4, 0, 0, 0).Selectable()
			case strings.HasPrefix(trimmed, "## "):
				ui.Text(c, stripInlineMarkdown(strings.TrimPrefix(trimmed, "## "))).
					Bold().FontSize(13.5).TextColor(t.Text).Margin(6, 0, 0, 0).Selectable()
			case strings.HasPrefix(trimmed, "# "):
				ui.Text(c, stripInlineMarkdown(strings.TrimPrefix(trimmed, "# "))).
					Bold().FontSize(14).TextColor(t.Text).Margin(6, 0, 0, 0).Selectable()
			case strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* "):
				body := stripInlineMarkdown(strings.TrimSpace(trimmed[2:]))
				ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Start).Children(func() {
					ui.Text(c, "•").FontSize(12).TextColor(t.Accent).Shrink(0)
					ui.Text(c, body).FontSize(12).TextColor(t.Text).Grow(1).Selectable()
				})
			default:
				ui.Text(c, stripInlineMarkdown(trimmed)).FontSize(12).TextColor(t.TextMuted).Selectable()
			}
		}
	})
}

func stripInlineMarkdown(s string) string {
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	return s
}

func formatLastCheckTime(rfc3339 string) string {
	if strings.TrimSpace(rfc3339) == "" {
		return ""
	}
	ts, err := time.Parse(time.RFC3339, rfc3339)
	if err != nil {
		return ""
	}
	return ts.Local().Format("2006-01-02 15:04")
}
