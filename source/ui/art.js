// Cover art for each game, drawn as SVG so the launcher works offline.
(function () {
  function rng(seed) {
    let s = seed >>> 0;
    return () => ((s = (s * 1664525 + 1013904223) >>> 0) / 4294967296);
  }
  function hash(str) {
    let h = 2166136261;
    for (const c of str) h = Math.imul(h ^ c.charCodeAt(0), 16777619);
    return h >>> 0;
  }
  const W = 960, H = 540;
  const wrap = (body, defs = '') =>
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${W} ${H}" preserveAspectRatio="xMidYMid slice" aria-hidden="true"><defs>${defs}</defs>${body}</svg>`;

  function dig(accent, uid) {
    const r = rng(7);
    let stars = '';
    for (let i = 0; i < 26; i++) stars += `<circle cx="${(r() * W) | 0}" cy="${(r() * 170) | 0}" r="${(r() * 1.4 + .4).toFixed(1)}" fill="#ffe9c4" opacity="${(r() * .5 + .2).toFixed(2)}"/>`;
    const ex = (x, y, s) => `
      <g transform="translate(${x} ${y}) scale(${s})">
        <rect x="-70" y="-16" width="150" height="26" rx="13" fill="#1d1a17"/>
        ${[...Array(6)].map((_, i) => `<circle cx="${-55 + i * 24}" cy="-3" r="8" fill="#3a332c"/>`).join('')}
        <rect x="-58" y="-62" width="118" height="44" rx="4" fill="${accent}"/>
        <rect x="-34" y="-112" width="54" height="52" rx="4" fill="${accent}"/>
        <rect x="-28" y="-106" width="40" height="30" rx="2" fill="#2b3f5c" opacity=".85"/>
        <rect x="-70" y="-56" width="22" height="34" rx="3" fill="#c98510"/>
        <path d="M22 -72 L150 -190 L168 -176 L44 -54 Z" fill="${accent}"/>
        <path d="M150 -190 L232 -96 L214 -84 L140 -170 Z" fill="#c98510"/>
        <path d="M206 -100 q40 6 44 46 l-44 6 q-14 -26 -12 -48 Z" fill="#2a241e"/>
        <path d="M60 -96 L150 -182" stroke="#1d1a17" stroke-width="5"/>
      </g>`;
    return wrap(`
      <rect width="${W}" height="${H}" fill="url(#sky${uid})"/>
      ${stars}
      <circle cx="760" cy="130" r="54" fill="#ffd27a" opacity=".85"/>
      <path d="M0 300 L120 250 L240 286 L380 214 L520 268 L640 230 L800 280 L960 236 L960 540 L0 540Z" fill="#3b2c3a" opacity=".85"/>
      <path d="M0 360 L180 330 L300 352 L300 392 L420 392 L420 430 L560 430 L560 470 L960 470 L960 540 L0 540Z" fill="#6b4a2f"/>
      <path d="M300 352 L300 392 L420 392 L420 430 L560 430 L560 470" fill="none" stroke="#a7784a" stroke-width="5"/>
      <path d="M560 470 L960 470 L960 540 L560 540Z" fill="#4f3621"/>
      <path d="M560 474 L960 474" stroke="#000" stroke-opacity=".25" stroke-width="6"/>
      ${ex(600, 464, .95)}
      <path d="M0 540 L0 400 L150 380 L250 420 L250 540Z" fill="#7d5737"/>
    `, `<linearGradient id="sky${uid}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1c2a4c"/><stop offset=".55" stop-color="#7a3f4a"/><stop offset="1" stop-color="#e48a3c"/></linearGradient>`);
  }

  function swing(accent, uid) {
    const r = rng(11);
    let city = '', far = '';
    for (let x = -20; x < W; x += 34 + r() * 30) {
      const h = 120 + r() * 200, w = 40 + r() * 40;
      far += `<rect x="${x.toFixed(0)}" y="${(H - h - 60).toFixed(0)}" width="${w.toFixed(0)}" height="${h + 60}" fill="#1a2a52"/>`;
    }
    for (let x = -10; x < W; x += 70 + r() * 50) {
      const h = 160 + r() * 260, w = 60 + r() * 50, y = H - h;
      city += `<rect x="${x.toFixed(0)}" y="${y.toFixed(0)}" width="${w.toFixed(0)}" height="${h}" fill="#0b1430"/>`;
      for (let wy = y + 16; wy < H - 10; wy += 18) for (let wx = x + 8; wx < x + w - 10; wx += 14)
        if (r() < .32) city += `<rect x="${wx.toFixed(0)}" y="${wy.toFixed(0)}" width="6" height="8" fill="#ffd98a" opacity="${(.4 + r() * .6).toFixed(2)}"/>`;
    }
    return wrap(`
      <rect width="${W}" height="${H}" fill="url(#ns${uid})"/>
      <circle cx="180" cy="110" r="46" fill="#f4edd8" opacity=".9"/>
      ${far}${city}
      <path d="M760 0 Q 640 160 520 232" stroke="#e9eefc" stroke-width="2.4" fill="none"/>
      <g transform="translate(520 232) rotate(28)">
        <circle cx="0" cy="8" r="9" fill="${accent}"/>
        <path d="M-7 16 L7 16 L9 46 L-9 46Z" fill="${accent}"/>
        <path d="M-6 44 L-20 70 M6 44 L22 64" stroke="${accent}" stroke-width="7" stroke-linecap="round"/>
        <path d="M0 0 L0 -6" stroke="#e9eefc" stroke-width="3"/>
        <path d="M-8 20 L-30 34" stroke="${accent}" stroke-width="6" stroke-linecap="round"/>
        <path d="M8 22 Q 40 10 48 -10" stroke="#c43b3b" stroke-width="6" fill="none" stroke-linecap="round" opacity=".9"/>
      </g>
    `, `<linearGradient id="ns${uid}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#0a1230"/><stop offset=".7" stop-color="#27407e"/><stop offset="1" stop-color="#5c6fb0"/></linearGradient>`);
  }

  function dive(accent, uid) {
    const r = rng(23);
    let bubbles = '', rays = '';
    for (let i = 0; i < 30; i++) bubbles += `<circle cx="${(690 + r() * 80).toFixed(0)}" cy="${(170 + r() * 150).toFixed(0)}" r="${(r() * 5 + 1.5).toFixed(1)}" fill="none" stroke="#bff6ff" stroke-opacity=".55"/>`;
    for (let i = 0; i < 6; i++) rays += `<path d="M${180 + i * 120} 130 L${120 + i * 150} 540 L${170 + i * 150} 540Z" fill="#9ff3ff" opacity=".06"/>`;
    let fish = '';
    for (let i = 0; i < 9; i++) { const x = 80 + r() * 380, y = 200 + r() * 180, s = .6 + r() * .8;
      fish += `<path transform="translate(${x.toFixed(0)} ${y.toFixed(0)}) scale(${s.toFixed(2)})" d="M0 0 q14 -10 28 0 q-14 10 -28 0 M28 0 l10 -7 l0 14z" fill="#7fe0d4" opacity=".55"/>`; }
    return wrap(`
      <rect width="${W}" height="${H}" fill="url(#sea${uid})"/>
      <rect width="${W}" height="130" fill="#f0b27a"/>
      <rect y="92" width="${W}" height="38" fill="#e3876a" opacity=".6"/>
      <g fill="#3a2a22" transform="translate(40 40)">
        <rect x="120" y="20" width="150" height="46" rx="2"/><path d="M108 24 L195 -4 L282 24Z"/>
        <rect x="132" y="66" width="8" height="140"/><rect x="186" y="66" width="8" height="160"/><rect x="246" y="66" width="8" height="150"/>
      </g>
      <rect x="190" y="74" width="22" height="18" fill="#ffd98a"/>
      <path d="M0 130 Q 60 122 120 130 T 240 130 T 360 130 T 480 130 T 600 130 T 720 130 T 840 130 T 960 130" stroke="#d7fbff" stroke-width="3" fill="none" opacity=".8"/>
      ${rays}${fish}${bubbles}
      <g transform="translate(720 340) rotate(-18)">
        <ellipse cx="0" cy="0" rx="58" ry="14" fill="#0e2a36"/>
        <circle cx="62" cy="-2" r="14" fill="#0e2a36"/><circle cx="66" cy="-4" r="7" fill="${accent}" opacity=".9"/>
        <rect x="-36" y="-26" width="44" height="14" rx="6" fill="${accent}"/>
        <path d="M-56 0 l-34 -16 l4 14 l-4 14z" fill="#0e2a36"/>
      </g>
      <path d="M0 540 L0 480 Q 200 450 360 488 T 760 470 L960 492 L960 540Z" fill="#06141c"/>
      <g transform="translate(800 466)">
        <rect x="0" y="0" width="70" height="40" rx="4" fill="#6e4a22"/><path d="M0 4 Q35 -26 70 4Z" fill="#7d5528"/>
        <rect x="30" y="8" width="10" height="12" fill="${accent}"/>
        <circle cx="35" cy="-2" r="40" fill="${accent}" opacity=".12"/>
      </g>
    `, `<linearGradient id="sea${uid}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1aa3a8"/><stop offset=".45" stop-color="#0b5068"/><stop offset="1" stop-color="#041a26"/></linearGradient>`);
  }

  function generic(accent, uid, title) {
    const r = rng(hash(title || 'game'));
    let shapes = '';
    for (let i = 0; i < 14; i++) {
      const x = r() * W, y = r() * H, s = 40 + r() * 160;
      shapes += `<rect x="${x.toFixed(0)}" y="${y.toFixed(0)}" width="${s.toFixed(0)}" height="${s.toFixed(0)}" transform="rotate(${(r() * 90).toFixed(0)} ${x.toFixed(0)} ${y.toFixed(0)})" fill="${accent}" opacity="${(.06 + r() * .14).toFixed(2)}"/>`;
    }
    const initials = (title || '?').split(/\s+/).filter(Boolean).slice(0, 2).map(w => w[0].toUpperCase()).join('');
    return wrap(`
      <rect width="${W}" height="${H}" fill="#152846"/>
      ${shapes}
      <text x="${W / 2}" y="${H / 2 + 70}" text-anchor="middle" font-family="Bahnschrift, 'Roboto Condensed', 'Arial Narrow', sans-serif" font-weight="700" font-size="220" fill="${accent}" opacity=".9">${initials.replace(/[<&]/g, '')}</text>
    `);
  }

  let n = 0;
  window.gameArt = function (game) {
    const uid = 'a' + (n++);
    const accent = /^#[0-9a-f]{3,8}$/i.test(game.accent || '') ? game.accent : '#d4a63a';
    switch (game.art) {
      case 'dig': return dig(accent, uid);
      case 'swing': return swing(accent, uid);
      case 'dive': return dive(accent, uid);
      default: return generic(accent, uid, game.title);
    }
  };
})();
