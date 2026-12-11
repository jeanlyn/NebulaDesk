# Changelog

All notable changes to NebulaDesk are documented in this file.
Format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).
During tagged releases, `mygo build` embeds the matching `## <version>` section into signed update manifests (`update-<target>.json`).

## 0.3.0

### Added
- **In-App Auto-Update**: VS Code / Cursor-style status bar version & update pill, native theme-matched Software Update dialog with Markdown release notes, live download progress, Ed25519 + SHA-256 signature verification, `bsdiff` delta updates, skip-version & Beta channel preferences, and one-click Restart to Update.
- **Native App Menu**: Added native menu bar with localized **Check for Updates…** entry and live version badge.
- **Fallback Release Discovery**: Development builds and package-manager installs (`.deb` / `.rpm`) automatically check GitHub Releases and link directly to the release page.

### Fixed
- **Result Table Click & Hover Interaction**: Fixed data cells intercepting single clicks from table rows so clicking any cell immediately selects the row and focuses the table for keyboard navigation (`↑`/`↓`/`Enter`); eliminated hover layout jitter on short cells, fixed selected-row text & magnifier contrast, kept scroll offset steady on column sort, and synced table selection with the Cell/Row Magnifier modal.

## 0.2.0

### Added
- **AI nGQL Assistant (`⌘J`)**: Read-only ReAct exploration agent supporting OpenAI-compatible endpoints (OpenAI, DeepSeek, Qwen, Ollama, OpenRouter) with one-click model fetching, connection testing, and verified nGQL generation.
- **Context-Aware nGQL Editor**: Schema- and variable-aware autocompletion (`.` / `:` triggers, 45+ built-in functions, canvas VIDs), bracket auto-closing, and rich hover documentation.
- **Table Cell & Row Magnifier**: Adaptive column widths and inspection modal with automatic Path & JSON formatting.

## 0.1.0

### Added
- Initial pure-Go, GPU-accelerated native desktop client for NebulaGraph v3 powered by MyGo (`CGO_ENABLED=0`).
- Interactive force-directed, circular, tree, and grid graph layouts with bounded directional node expansion, curved parallel edges, and SVG/JSON export.
- Multi-tab workspace, Schema explorer, Query History, Saved Snippets, and EN / 中文 bilingual interface.
