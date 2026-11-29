#!/usr/bin/env node
/**
 * Zero-dependency static i18n page generator for NebulaDesk website.
 * Reads website/locales/config.json + website/locales/<code>.json + website/template.html
 * and outputs localized static HTML pages, 404.html, sitemap.xml, and robots.txt.
 */
import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const siteDir = path.resolve(__dirname, '..');
const localesDir = path.join(siteDir, 'locales');

function fileHash(relPath) {
  const buf = fs.readFileSync(path.join(siteDir, relPath));
  return crypto.createHash('sha256').update(buf).digest('hex').slice(0, 8);
}

const cssHash = fileHash('style.css');
const jsHash = fileHash('script.js');

const config = JSON.parse(fs.readFileSync(path.join(localesDir, 'config.json'), 'utf8'));
const template = fs.readFileSync(path.join(siteDir, 'template.html'), 'utf8');

const WHY_ICONS = [
  {
    color: '',
    svg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M13 2 3 14h7l-1 8 10-12h-7l1-8z"/></svg>'
  },
  {
    color: 'emerald',
    svg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M8 12h8M12 8v8"/></svg>'
  },
  {
    color: 'sky',
    svg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="5" cy="6" r="2.5"/><circle cx="19" cy="6" r="2.5"/><circle cx="12" cy="18" r="2.5"/><path d="M7 7.5 10.5 16M17 7.5 13.5 16M7.5 6h9"/></svg>'
  },
  {
    color: 'pink',
    svg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M3 12h18M12 3c2.5 2.6 3.9 5.7 3.9 9S14.5 18.4 12 21c-2.5-2.6-3.9-5.7-3.9-9S9.5 5.6 12 3z"/></svg>'
  }
];

const FEATURE_ICONS = [
  {
    color: '',
    svg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="m8 6-6 6 6 6M16 6l6 6-6 6"/></svg>'
  },
  {
    color: 'sky',
    svg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><circle cx="5" cy="6" r="2.5"/><circle cx="19" cy="6" r="2.5"/><circle cx="12" cy="18" r="2.5"/><path d="M7 7.5 10.5 16M17 7.5 13.5 16M7.5 6h9"/></svg>'
  },
  {
    color: 'emerald',
    svg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M15 3h6v6M9 21H3v-6M21 3l-7 7M3 21l7-7"/></svg>'
  },
  {
    color: 'pink',
    svg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><rect x="3" y="3" width="18" height="18" rx="2"/><path d="M3 9h18M3 15h18M9 3v18"/></svg>'
  },
  {
    color: 'amber',
    svg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><ellipse cx="12" cy="5" rx="8" ry="3"/><path d="M4 5v7c0 1.7 3.6 3 8 3s8-1.3 8-3V5"/><path d="M4 12v7c0 1.7 3.6 3 8 3s8-1.3 8-3v-7"/></svg>'
  },
  {
    color: '',
    svg: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M9 2v6M15 2v6M7 8h10v4a5 5 0 0 1-10 0V8zM12 17v5"/></svg>'
  }
];

function getValue(obj, keyPath) {
  return keyPath.split('.').reduce((acc, k) => (acc && acc[k] !== undefined ? acc[k] : undefined), obj);
}

function getAssetPrefix(outputRel) {
  const dir = path.dirname(outputRel);
  if (dir === '.' || dir === '') return '';
  const depth = dir.split(/[\\/]/).length;
  return '../'.repeat(depth);
}

function buildHreflangLinks(siteUrl, locales, defaultLocale) {
  const base = siteUrl.replace(/\/$/, '');
  const lines = locales.map(
    (l) => `<link rel="alternate" hreflang="${l.hreflang}" href="${base}${l.path}">`
  );
  const def = locales.find((l) => l.code === defaultLocale) || locales[0];
  lines.push(`<link rel="alternate" hreflang="x-default" href="${base}${def.path}">`);
  return lines.join('\n');
}

function buildLangSwitchLinks(locales, activeCode) {
  return locales
    .map((l) => {
      const cls = l.code === activeCode ? 'lang-opt active' : 'lang-opt';
      const ariaCurrent = l.code === activeCode ? ' aria-current="page"' : '';
      return `<a class="${cls}" href="${l.path}" data-lang-switch="${l.code}" lang="${l.htmlLang}"${ariaCurrent}>${l.shortLabel}</a>`;
    })
    .join('\n        ');
}

function buildFooterLangLinks(locales, activeCode) {
  return locales
    .map((l) => {
      const style = l.code === activeCode ? ' style="color:var(--text);font-weight:600"' : '';
      return `<a href="${l.path}" data-lang-switch="${l.code}" lang="${l.htmlLang}"${style}>${l.nativeLabel}</a>`;
    })
    .join('\n      ');
}

function buildWhyCards(items) {
  return items
    .map((item, idx) => {
      const ic = WHY_ICONS[idx % WHY_ICONS.length];
      const icoClass = ic.color ? `card-ico ${ic.color}` : 'card-ico';
      return [
        '        <div class="card reveal">',
        `          <div class="card-top"><div class="${icoClass}">${ic.svg}</div></div>`,
        `          <h3>${item.title}</h3>`,
        `          <p>${item.desc}</p>`,
        '        </div>'
      ].join('\n');
    })
    .join('\n');
}

function buildFeatureCards(items) {
  return items
    .map((item, idx) => {
      const ic = FEATURE_ICONS[idx % FEATURE_ICONS.length];
      const icoClass = ic.color ? `card-ico ${ic.color}` : 'card-ico';
      return [
        '        <div class="card reveal">',
        '          <div class="card-top">',
        `            <div class="${icoClass}">${ic.svg}</div>`,
        `            <span class="card-tag">${item.tag}</span>`,
        '          </div>',
        `          <h3>${item.title}</h3>`,
        `          <p>${item.desc}</p>`,
        '        </div>'
      ].join('\n');
    })
    .join('\n');
}

function buildShortcutCards(items) {
  return items
    .map(
      (item) => [
        '        <div class="shortcut-card reveal">',
        `          <span class="shortcut-action">${item.action}</span>`,
        `          <kbd class="shortcut-keys">${item.keys}</kbd>`,
        '        </div>'
      ].join('\n')
    )
    .join('\n');
}

function buildHeroPlatformMenu(artifacts, platformLabels) {
  const order = [
    'macos-arm64',
    'macos-amd64',
    'windows-amd64',
    'linux-amd64-tar',
    'linux-amd64-deb',
    'linux-amd64-rpm',
    'linux-arm64-tar',
    'linux-arm64-deb',
    'linux-arm64-rpm'
  ];
  return order
    .filter((key) => artifacts[key])
    .map((key) => {
      const a = artifacts[key];
      const label = platformLabels[key] || a.file;
      return [
        `            <a class="dl-menu-item" role="menuitem" href="${a.url}" download data-artifact="${key}">`,
        `              <span class="dl-menu-name">${label}</span>`,
        `              <span class="dl-menu-size" data-artifact-size="${key}">${a.size}</span>`,
        '            </a>'
      ].join('\n');
    })
    .join('\n');
}

const baseUrl = config.siteUrl.replace(/\/$/, '');
const hreflangLinks = buildHreflangLinks(baseUrl, config.locales, config.defaultLocale);
const releases = config.releases;
const artifacts = releases.artifacts;

for (const locale of config.locales) {
  const dict = JSON.parse(fs.readFileSync(path.join(localesDir, `${locale.code}.json`), 'utf8'));
  const assetPrefix = getAssetPrefix(locale.output);
  const altLocale = config.locales.find((l) => l.code !== locale.code) || locale;

  const defaultArtifactKey = 'macos-arm64';
  const defaultArtifact = artifacts[defaultArtifactKey];

  const releasePayload = {
    repo: config.repo,
    tag: releases.tag,
    releaseUrl: releases.releaseUrl,
    allReleasesUrl: releases.allReleasesUrl,
    checksums: releases.checksums,
    artifacts,
    labels: {
      ctaDownloadFor: dict.hero.ctaDownloadFor,
      ctaDetectedMeta: dict.hero.ctaDetectedMeta,
      platforms: dict.download.platforms
    }
  };

  const artifactVars = {};
  for (const [key, item] of Object.entries(artifacts)) {
    const safeKey = key.replace(/-/g, '_');
    artifactVars[`art_${safeKey}_url`] = item.url;
    artifactVars[`art_${safeKey}_size`] = item.size;
    artifactVars[`art_${safeKey}_file`] = item.file;
  }

  const computed = {
    htmlLang: locale.htmlLang,
    localeCode: locale.code,
    assetPrefix,
    cssHash,
    jsHash,
    canonicalUrl: `${baseUrl}${locale.path}`,
    ogImage: `${baseUrl}/assets/preview.jpg`,
    hreflangLinks,
    langSwitchLinks: buildLangSwitchLinks(config.locales, locale.code),
    footerLangLinks: buildFooterLangLinks(config.locales, locale.code),
    altLocalePath: altLocale.path,
    altLocaleCode: altLocale.code,
    whyCards: buildWhyCards(dict.why.items),
    featureCards: buildFeatureCards(dict.features.items),
    shortcutCards: buildShortcutCards(dict.shortcuts.items),
    defaultArtifactKey,
    defaultArtifactUrl: defaultArtifact.url,
    releaseTag: releases.tag,
    checksumsUrl: releases.checksums.url,
    allReleasesUrl: releases.allReleasesUrl,
    heroPlatformMenu: buildHeroPlatformMenu(artifacts, dict.download.platforms),
    releasePayloadJson: JSON.stringify(releasePayload).replace(/</g, '\\u003c'),
    ...artifactVars
  };

  const html = template.replace(/\{\{([a-zA-Z0-9_.]+)\}\}/g, (match, key) => {
    if (computed[key] !== undefined) return computed[key];
    const val = getValue(dict, key);
    if (val === undefined) {
      throw new Error(`Missing i18n key "${key}" in locale "${locale.code}"`);
    }
    return String(val);
  });

  const outPath = path.join(siteDir, locale.output);
  fs.mkdirSync(path.dirname(outPath), { recursive: true });
  fs.writeFileSync(outPath, html, 'utf8');
  console.log(`Generated ${path.relative(siteDir, outPath)} (${locale.code})`);
}

// Generate 404.html (bilingual)
const enDict = JSON.parse(fs.readFileSync(path.join(localesDir, 'en.json'), 'utf8'));
const zhDict = JSON.parse(fs.readFileSync(path.join(localesDir, 'zh.json'), 'utf8'));
const notFoundHtml = `<!DOCTYPE html>
<html lang="en" data-theme="dark">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width, initial-scale=1.0">
<title>${enDict.notFound.title}</title>
<link rel="icon" type="image/svg+xml" href="/assets/icon.svg">
<script>
(function(){try{var t=localStorage.getItem("nebuladesk_theme");if(t==="light"||t==="dark")document.documentElement.setAttribute("data-theme",t);}catch(_){}})();
</script>
<link rel="stylesheet" href="/style.css?v=${cssHash}">
</head>
<body>
<div class="bg-grid" aria-hidden="true"></div>
<div class="bg-glow" aria-hidden="true"></div>
<main class="page-404">
  <div class="card-404">
    <div class="code-404 grad">404</div>
    <h1>${enDict.notFound.heading} / ${zhDict.notFound.heading}</h1>
    <p>${enDict.notFound.desc}<br>${zhDict.notFound.desc}</p>
    <div class="hero-cta" style="margin-top:0">
      <a class="btn btn-primary" href="/">${enDict.notFound.backEn}</a>
      <a class="btn btn-secondary" href="/zh/">${zhDict.notFound.backZh}</a>
    </div>
  </div>
</main>
</body>
</html>
`;
fs.writeFileSync(path.join(siteDir, '404.html'), notFoundHtml, 'utf8');
console.log('Generated 404.html');

// Generate sitemap.xml
const sitemapUrls = config.locales
  .map((l) => {
    const alternates = config.locales
      .map((alt) => `    <xhtml:link rel="alternate" hreflang="${alt.hreflang}" href="${baseUrl}${alt.path}"/>`)
      .join('\n');
    return `  <url>\n    <loc>${baseUrl}${l.path}</loc>\n${alternates}\n  </url>`;
  })
  .join('\n');

const sitemapXml = `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9" xmlns:xhtml="http://www.w3.org/1999/xhtml">
${sitemapUrls}
</urlset>
`;
fs.writeFileSync(path.join(siteDir, 'sitemap.xml'), sitemapXml, 'utf8');
console.log('Generated sitemap.xml');

// Generate robots.txt
const robotsTxt = `User-agent: *\nAllow: /\nSitemap: ${baseUrl}/sitemap.xml\n`;
fs.writeFileSync(path.join(siteDir, 'robots.txt'), robotsTxt, 'utf8');
console.log('Generated robots.txt');
