/* NebulaDesk website — theme sync, i18n switcher, desktop constellation, copy helpers */
(function () {
  'use strict';

  var root = document.documentElement;
  var currentLocale = root.getAttribute('data-locale') || 'en';
  var THEME_KEY = 'nebuladesk_theme';
  var LANG_KEY = 'nebuladesk_lang';
  var BANNER_DISMISSED_KEY = 'nebuladesk_lang_banner_dismissed';

  /* ---- 1. Theme toggle (exact Desktop Dark / Light parity) ---- */
  var themeBtn = document.getElementById('theme-toggle');
  var themeLabelEl = themeBtn ? themeBtn.querySelector('[data-theme-label]') : null;
  var sunIcon = themeBtn ? themeBtn.querySelector('[data-icon-sun]') : null;
  var moonIcon = themeBtn ? themeBtn.querySelector('[data-icon-moon]') : null;

  function getTheme() {
    return root.getAttribute('data-theme') === 'light' ? 'light' : 'dark';
  }

  function applyTheme(mode, persist) {
    root.setAttribute('data-theme', mode);
    if (persist) {
      try { localStorage.setItem(THEME_KEY, mode); } catch (_) {}
    }
    if (themeBtn) {
      var toLight = themeBtn.getAttribute('data-label-light') || 'Light';
      var toDark = themeBtn.getAttribute('data-label-dark') || 'Dark';
      if (themeLabelEl) themeLabelEl.textContent = mode === 'dark' ? toLight : toDark;
      if (sunIcon) sunIcon.style.display = mode === 'dark' ? 'block' : 'none';
      if (moonIcon) moonIcon.style.display = mode === 'light' ? 'block' : 'none';
    }
  }

  applyTheme(getTheme(), false);

  if (themeBtn) {
    themeBtn.addEventListener('click', function () {
      applyTheme(getTheme() === 'dark' ? 'light' : 'dark', true);
    });
  }

  /* ---- 2. Language switcher (preserves hash & stores preference) ---- */
  document.querySelectorAll('[data-lang-switch]').forEach(function (link) {
    link.addEventListener('click', function (e) {
      var targetLang = link.getAttribute('data-lang-switch');
      if (targetLang) {
        try { localStorage.setItem(LANG_KEY, targetLang); } catch (_) {}
      }
      if (window.location.hash) {
        var href = link.getAttribute('href');
        if (href && href.indexOf('#') === -1) {
          e.preventDefault();
          window.location.href = href + window.location.hash;
        }
      }
    });
  });

  /* ---- 3. Non-intrusive browser language hint ---- */
  var banner = document.getElementById('lang-banner');
  if (banner) {
    var savedLang = null;
    var dismissed = false;
    try {
      savedLang = localStorage.getItem(LANG_KEY);
      dismissed = sessionStorage.getItem(BANNER_DISMISSED_KEY) === '1';
    } catch (_) {}

    var browserLang = (navigator.language || navigator.userLanguage || '').toLowerCase();
    var wantsZh = browserLang.indexOf('zh') === 0;
    var shouldSuggest =
      !savedLang &&
      !dismissed &&
      ((currentLocale === 'en' && wantsZh) || (currentLocale === 'zh' && !wantsZh && browserLang.indexOf('en') === 0));

    if (shouldSuggest) {
      banner.classList.add('visible');
    }

    var dismissBtn = banner.querySelector('[data-banner-dismiss]');
    if (dismissBtn) {
      dismissBtn.addEventListener('click', function () {
        banner.classList.remove('visible');
        try {
          sessionStorage.setItem(BANNER_DISMISSED_KEY, '1');
          localStorage.setItem(LANG_KEY, currentLocale);
        } catch (_) {}
      });
    }
  }

  /* ---- 4. Copy command buttons ---- */
  document.querySelectorAll('[data-copy]').forEach(function (btn) {
    btn.addEventListener('click', function () {
      var text = btn.getAttribute('data-copy');
      var orig = btn.getAttribute('data-copy-label') || 'Copy';
      var done = btn.getAttribute('data-copied-label') || 'Copied';
      if (!text) return;

      function markCopied() {
        btn.textContent = done;
        btn.classList.add('copied');
        clearTimeout(btn._t);
        btn._t = setTimeout(function () {
          btn.textContent = orig;
          btn.classList.remove('copied');
        }, 1800);
      }

      if (navigator.clipboard && navigator.clipboard.writeText) {
        navigator.clipboard.writeText(text).then(markCopied).catch(function () {});
      } else {
        var ta = document.createElement('textarea');
        ta.value = text;
        ta.style.position = 'fixed';
        ta.style.opacity = '0';
        document.body.appendChild(ta);
        ta.select();
        try { document.execCommand('copy'); markCopied(); } catch (_) {}
        document.body.removeChild(ta);
      }
    });
  });

  /* ---- 5. Subtle desktop-palette graph constellation ---- */
  var canvas = document.getElementById('constellation');
  var reduced = window.matchMedia('(prefers-reduced-motion: reduce)').matches;

  if (canvas && !reduced) {
    var ctx = canvas.getContext('2d');
    var nodes = [];
    var N = 46;
    var LINK = 140;
    var w, h, dpr;
    /* Exact tag colors from internal/graphview/engine.go */
    var palette = ['99,102,241', '16,185,129', '56,189,248', '245,158,11', '236,72,153'];

    function resize() {
      dpr = Math.min(window.devicePixelRatio || 1, 2);
      w = canvas.width = Math.floor(innerWidth * dpr);
      h = canvas.height = Math.floor(innerHeight * dpr);
      canvas.style.width = innerWidth + 'px';
      canvas.style.height = innerHeight + 'px';
    }
    resize();
    window.addEventListener('resize', resize);

    for (var i = 0; i < N; i++) {
      nodes.push({
        x: Math.random(),
        y: Math.random(),
        vx: (Math.random() - 0.5) * 0.00024,
        vy: (Math.random() - 0.5) * 0.00024,
        r: 1.4 + Math.random() * 1.6,
        c: palette[i % palette.length]
      });
    }

    function tick() {
      ctx.clearRect(0, 0, w, h);
      var light = getTheme() === 'light';
      var edgeBase = light ? '99,102,241,' : '129,140,248,';
      var edgeAlpha = light ? 0.14 : 0.11;
      var nodeAlpha = light ? 0.55 : 0.48;

      var i, j, a, b, dx, dy, d;
      for (i = 0; i < N; i++) {
        a = nodes[i];
        a.x += a.vx;
        a.y += a.vy;
        if (a.x < 0 || a.x > 1) a.vx *= -1;
        if (a.y < 0 || a.y > 1) a.vy *= -1;
      }

      ctx.lineWidth = dpr * 0.7;
      for (i = 0; i < N; i++) {
        for (j = i + 1; j < N; j++) {
          a = nodes[i];
          b = nodes[j];
          dx = (a.x - b.x) * w;
          dy = (a.y - b.y) * h;
          d = Math.sqrt(dx * dx + dy * dy);
          if (d < LINK * dpr) {
            ctx.strokeStyle = 'rgba(' + edgeBase + (edgeAlpha * (1 - d / (LINK * dpr))).toFixed(3) + ')';
            ctx.beginPath();
            ctx.moveTo(a.x * w, a.y * h);
            ctx.lineTo(b.x * w, b.y * h);
            ctx.stroke();
          }
        }
      }

      for (i = 0; i < N; i++) {
        a = nodes[i];
        ctx.fillStyle = 'rgba(' + a.c + ',' + nodeAlpha + ')';
        ctx.beginPath();
        ctx.arc(a.x * w, a.y * h, a.r * dpr, 0, 6.2832);
        ctx.fill();
      }
      requestAnimationFrame(tick);
    }
    requestAnimationFrame(tick);
  }

  /* ---- 6. Scroll reveal ---- */
  var els = document.querySelectorAll('.reveal');
  var noanim = /[?&]noanim/.test(location.search);
  if (noanim) {
    root.classList.add('noanim');
    els.forEach(function (el) { el.classList.add('in'); });
  } else if ('IntersectionObserver' in window) {
    var io = new IntersectionObserver(function (entries) {
      entries.forEach(function (e) {
        if (e.isIntersecting) {
          e.target.classList.add('in');
          io.unobserve(e.target);
        }
      });
    }, { threshold: 0.08, rootMargin: '0px 0px -4% 0px' });
    els.forEach(function (el) { io.observe(el); });
  } else {
    els.forEach(function (el) { el.classList.add('in'); });
  }

  /* ---- 7. Nav scroll border elevation ---- */
  var nav = document.getElementById('nav');
  if (nav) {
    function onScroll() {
      if (window.scrollY > 10) nav.classList.add('scrolled');
      else nav.classList.remove('scrolled');
    }
    window.addEventListener('scroll', onScroll, { passive: true });
    onScroll();
  }

  /* ---- 8. OS / Arch auto-detection + direct download selector + live release sync ---- */
  var release = window.__NEBULADESK_RELEASE__;
  if (release && release.artifacts) {
    var splitWrap = document.getElementById('hero-dl-split');
    var heroBtn = document.getElementById('hero-dl-btn');
    var heroLabel = document.getElementById('hero-dl-label');
    var heroMeta = document.getElementById('hero-dl-meta');
    var toggleBtn = document.getElementById('hero-dl-toggle');
    var menuEl = document.getElementById('hero-dl-menu');

    function detectGpuArchHint() {
      try {
        var c = document.createElement('canvas');
        var gl = c.getContext('webgl') || c.getContext('experimental-webgl');
        if (!gl) return null;
        var dbg = gl.getExtension('WEBGL_debug_renderer_info');
        var renderer = dbg ? String(gl.getParameter(dbg.UNMASKED_RENDERER_WEBGL) || '') : '';
        if (/apple\s*(m\d|gpu)/i.test(renderer) || (/apple/i.test(renderer) && !/intel|amd|radeon|nvidia/i.test(renderer))) {
          return 'arm64';
        }
        if (/intel|amd|radeon|nvidia/i.test(renderer)) {
          return 'amd64';
        }
      } catch (_) {}
      return null;
    }

    function detectOSQuick() {
      var uaDataPlat = (navigator.userAgentData && navigator.userAgentData.platform) || '';
      var plat = (uaDataPlat || navigator.platform || '').toLowerCase();
      var ua = (navigator.userAgent || '').toLowerCase();

      if (/win/.test(plat) || /windows/.test(ua)) {
        return { os: 'windows', arch: 'amd64' };
      }
      if (/mac/.test(plat) || (/mac os x|macintosh/.test(ua) && !/iphone|ipad|ipod/.test(ua))) {
        var gpuArch = detectGpuArchHint();
        return { os: 'macos', arch: gpuArch || 'arm64' };
      }
      if ((/linux|x11/.test(plat) || /linux/.test(ua)) && !/android/.test(ua)) {
        var isArm = /aarch64|arm64/.test(plat + ' ' + ua);
        return { os: 'linux', arch: isArm ? 'arm64' : 'amd64' };
      }
      return null;
    }

    function pickArtifactKey(info) {
      if (!info) return null;
      if (info.os === 'macos') return info.arch === 'amd64' ? 'macos-amd64' : 'macos-arm64';
      if (info.os === 'windows') return 'windows-amd64';
      if (info.os === 'linux') return info.arch === 'arm64' ? 'linux-arm64-tar' : 'linux-amd64-tar';
      return null;
    }

    var activeArtifactKey = null;

    function formatTemplate(tpl, vars) {
      return String(tpl || '').replace(/\{(\w+)\}/g, function (_, k) {
        return vars[k] !== undefined ? vars[k] : '';
      });
    }

    function applyDetectedDownload(info) {
      var key = pickArtifactKey(info);
      if (!key || !release.artifacts[key]) return;
      activeArtifactKey = key;
      var art = release.artifacts[key];
      var platLabel = (release.labels && release.labels.platforms && release.labels.platforms[key]) || art.file;

      if (heroBtn) {
        heroBtn.setAttribute('href', art.url);
        heroBtn.setAttribute('download', art.file);
        heroBtn.setAttribute('data-artifact', key);
      }
      if (heroLabel && release.labels && release.labels.ctaDownloadFor) {
        heroLabel.textContent = formatTemplate(release.labels.ctaDownloadFor, { platform: platLabel });
      }
      if (heroMeta && release.labels && release.labels.ctaDetectedMeta) {
        heroMeta.textContent = formatTemplate(release.labels.ctaDetectedMeta, {
          file: art.file,
          size: art.size
        });
      }

      /* Highlight detected OS card and matching artifact button/menu item */
      document.querySelectorAll('[data-platform-card]').forEach(function (card) {
        var isMatch = card.getAttribute('data-platform-card') === info.os;
        card.classList.toggle('is-detected', isMatch);
        var badge = card.querySelector('.rec-badge');
        if (badge) badge.hidden = !isMatch;
      });

      document.querySelectorAll('.dl-menu-item[data-artifact], .dl-item-btn[data-artifact], .dl-pkg-pill[data-artifact]').forEach(function (el) {
        el.classList.toggle('is-detected', el.getAttribute('data-artifact') === key);
      });
    }

    function applyArtifactsToDOM() {
      document.querySelectorAll('[data-artifact]').forEach(function (el) {
        var key = el.getAttribute('data-artifact');
        var art = release.artifacts[key];
        if (!art) return;
        if (el.tagName === 'A') {
          el.setAttribute('href', art.url);
          el.setAttribute('download', art.file);
        }
      });
      document.querySelectorAll('[data-artifact-size]').forEach(function (el) {
        var key = el.getAttribute('data-artifact-size');
        var art = release.artifacts[key];
        if (art) el.textContent = art.size;
      });
      document.querySelectorAll('[data-checksums-link]').forEach(function (el) {
        if (release.checksums && release.checksums.url) {
          el.setAttribute('href', release.checksums.url);
        }
      });
      document.querySelectorAll('[data-release-tag]').forEach(function (el) {
        el.textContent = release.tag;
      });
    }

    var detected = detectOSQuick();
    if (detected) {
      applyDetectedDownload(detected);
    }

    /* Refine CPU architecture via Chromium User-Agent Client Hints when supported */
    if (navigator.userAgentData && navigator.userAgentData.getHighEntropyValues) {
      navigator.userAgentData.getHighEntropyValues(['architecture', 'platform']).then(function (hints) {
        var p = (hints.platform || '').toLowerCase();
        var arch = (hints.architecture || '').toLowerCase();
        var refined = null;
        if (p.indexOf('mac') !== -1) {
          refined = { os: 'macos', arch: arch === 'x86' ? 'amd64' : 'arm64' };
        } else if (p.indexOf('win') !== -1) {
          refined = { os: 'windows', arch: 'amd64' };
        } else if (p.indexOf('linux') !== -1) {
          refined = { os: 'linux', arch: arch === 'arm' ? 'arm64' : 'amd64' };
        }
        if (refined) {
          detected = refined;
          applyDetectedDownload(refined);
        }
      }).catch(function () {});
    }

    /* Split dropdown interactions */
    function setMenuOpen(open) {
      if (!splitWrap || !toggleBtn) return;
      splitWrap.classList.toggle('open', open);
      toggleBtn.setAttribute('aria-expanded', open ? 'true' : 'false');
    }

    if (toggleBtn && splitWrap && menuEl) {
      toggleBtn.addEventListener('click', function (e) {
        e.stopPropagation();
        setMenuOpen(!splitWrap.classList.contains('open'));
      });
      menuEl.addEventListener('click', function (e) {
        var link = e.target.closest('a');
        if (link) setMenuOpen(false);
      });
      document.addEventListener('click', function (e) {
        if (!splitWrap.contains(e.target)) setMenuOpen(false);
      });
      document.addEventListener('keydown', function (e) {
        if (e.key === 'Escape') setMenuOpen(false);
      });
    }

    /* Silent background sync with GitHub Latest Release (15-min sessionStorage cache) */
    var CACHE_KEY = 'nebuladesk_latest_release_v1';
    var ASSET_MATCHERS = [
      ['macos-arm64', /arm64.*\.dmg$/i],
      ['macos-amd64', /amd64.*\.dmg$/i],
      ['windows-amd64', /windows.*\.exe$/i],
      ['linux-amd64-tar', /linux-amd64\.tar\.gz$/i],
      ['linux-arm64-tar', /linux-arm64\.tar\.gz$/i],
      ['linux-amd64-deb', /amd64\.deb$/i],
      ['linux-arm64-deb', /arm64\.deb$/i],
      ['linux-amd64-rpm', /x86_64.*\.rpm$/i],
      ['linux-arm64-rpm', /(aarch64|arm64).*\.rpm$/i]
    ];

    function formatMB(bytes) {
      return (bytes / (1024 * 1024)).toFixed(1) + ' MB';
    }

    function mergeGitHubRelease(data) {
      if (!data || !data.tag_name || !Array.isArray(data.assets) || !data.assets.length) return;
      release.tag = data.tag_name;
      data.assets.forEach(function (a) {
        if (/SHA256SUMS\.txt$/i.test(a.name)) {
          release.checksums = { file: a.name, url: a.browser_download_url };
          return;
        }
        for (var i = 0; i < ASSET_MATCHERS.length; i++) {
          var key = ASSET_MATCHERS[i][0];
          var re = ASSET_MATCHERS[i][1];
          if (re.test(a.name) && release.artifacts[key]) {
            release.artifacts[key].file = a.name;
            release.artifacts[key].url = a.browser_download_url;
            release.artifacts[key].size = formatMB(a.size);
            break;
          }
        }
      });
      applyArtifactsToDOM();
      if (detected) applyDetectedDownload(detected);
    }

    if (release.repo && typeof fetch === 'function') {
      var cached = null;
      try {
        var raw = sessionStorage.getItem(CACHE_KEY);
        if (raw) {
          var parsed = JSON.parse(raw);
          if (parsed && Date.now() - parsed.ts < 15 * 60 * 1000) cached = parsed.data;
        }
      } catch (_) {}

      if (cached) {
        mergeGitHubRelease(cached);
      } else {
        fetch('https://api.github.com/repos/' + release.repo + '/releases/latest', {
          headers: { Accept: 'application/vnd.github+json' }
        })
          .then(function (r) { return r.ok ? r.json() : null; })
          .then(function (data) {
            if (!data || !data.tag_name) return;
            try { sessionStorage.setItem(CACHE_KEY, JSON.stringify({ ts: Date.now(), data: data })); } catch (_) {}
            mergeGitHubRelease(data);
          })
          .catch(function () {});
      }
    }
  }
})();
