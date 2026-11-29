# NebulaDesk Official Website

Static, zero-dependency, multi-language landing page for NebulaDesk, styled with the exact Dark & Light color tokens from the native desktop client (`internal/app/view.go` and `internal/graphview/canvas.go`).

## Routes & Languages

- `/` — English (`index.html`)
- `/zh/` — 简体中文 (`zh/index.html`)
- `/404.html` — Bilingual 404 page

### Adding a New Language

1. Copy `locales/en.json` to `locales/<code >.json` (e.g. `locales/ja.json`) and translate the strings.
2. Register the new locale in `locales/config.json`.
3. Rebuild the static HTML pages:

```bash
node website/scripts/build.mjs
```

## Local Preview

```bash
# Rebuild localized HTML pages
node website/scripts/build.mjs

# Serve locally (no install required)
python3 -m http.server 8787 --directory website
# Open http://localhost:8787/ (EN) and http://localhost:8787/zh/ (中文)
```

## Deploy to Cloudflare

### Option 1: Cloudflare Pages (Git Integration — Recommended)

1. Open the Cloudflare Dashboard → **Workers & Pages** → **Create** → **Pages** → **Connect to Git**.
2. Select `jeanlyn/NebulaDesk`.
3. Configure build settings:
   - **Build command**: `node website/scripts/build.mjs`
   - **Build output directory**: `website`
4. Deploy! `_headers`, `_redirects`, and `.assetsignore` are applied automatically.

### Option 2: Cloudflare Workers Static Assets (CLI)

```bash
cd website
npx wrangler login
npm run deploy
```

### Option 3: Cloudflare Pages (CLI)

```bash
cd website
npx wrangler login
npm run deploy:pages
```

### Option 4: GitHub Actions Auto-Deploy

Add repository secrets `CLOUDFLARE_API_TOKEN` and `CLOUDFLARE_ACCOUNT_ID` in GitHub Settings → Secrets and variables → Actions. Pushes touching `website/**` on `main` will automatically build and deploy to Cloudflare Pages.
