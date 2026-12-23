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

  function sail(accent, uid) {
    const r = rng(31);
    let waves = '', stars = '';
    for (let i = 0; i < 30; i++) stars += `<circle cx="${(r() * W) | 0}" cy="${(r() * 150) | 0}" r="${(r() * 1.3 + .3).toFixed(1)}" fill="#fff4dc" opacity="${(r() * .5 + .2).toFixed(2)}"/>`;
    for (let y = 330; y < H; y += 18) {
      let d = `M0 ${y}`;
      for (let x = 0; x <= W; x += 60) d += ` Q ${x + 30} ${y - 6 - r() * 6} ${x + 60} ${y}`;
      waves += `<path d="${d}" stroke="#ffd9a0" stroke-opacity="${(0.05 + (y - 330) / 2200).toFixed(3)}" stroke-width="2" fill="none"/>`;
    }
    return wrap(`
      <rect width="${W}" height="${H}" fill="url(#ss${uid})"/>
      ${stars}
      <circle cx="700" cy="300" r="70" fill="#ffcf6e" opacity=".9"/>
      <rect x="0" y="300" width="${W}" height="${H - 300}" fill="url(#sea2${uid})"/>
      <path d="M560 300 L840 300 L760 540 L640 540 Z" fill="#ffcf6e" opacity=".12"/>
      ${waves}
      <path d="M60 318 q60 -50 150 -12 q50 -20 90 12 Z" fill="#1b2a36"/>
      <path d="M150 300 q-4 -60 8 -96" stroke="#1b2a36" stroke-width="7" fill="none"/>
      <path d="M158 206 q-40 -2 -62 22 M158 206 q30 -18 66 -4 M158 206 q-6 -30 -34 -44 M158 206 q24 -28 52 -30" stroke="#1b2a36" stroke-width="8" fill="none" stroke-linecap="round"/>
      <g transform="translate(400 404)">
        <path d="M-120 0 L130 0 L100 38 L-96 38 Z" fill="#2a1d16"/>
        <path d="M-130 -6 L140 -6 L130 2 L-120 2 Z" fill="#4a3324"/>
        <rect x="-6" y="-250" width="7" height="246" fill="#2a1d16"/>
        <rect x="-90" y="-180" width="5" height="176" fill="#2a1d16"/>
        <path d="M2 -240 Q 80 -180 2 -110 Z M2 -100 Q 96 -50 2 -14 Z" fill="#f3e6c8"/>
        <path d="M-86 -170 Q -24 -120 -86 -64 Z M-86 -56 Q -16 -30 -86 -10 Z" fill="#e9d8b4"/>
        <path d="M-3 -250 l40 8 l-40 8 Z" fill="${accent}"/>
        <path d="M-130 -6 L-190 -40" stroke="#2a1d16" stroke-width="5"/>
      </g>
      <path d="M260 446 q140 10 300 0" stroke="#ffe9c4" stroke-opacity=".35" stroke-width="3" fill="none"/>
    `, `<linearGradient id="ss${uid}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#1a2246"/><stop offset=".6" stop-color="#8c4a5a"/><stop offset="1" stop-color="#f08a4b"/></linearGradient>
        <linearGradient id="sea2${uid}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#3b3f63"/><stop offset="1" stop-color="#0b1426"/></linearGradient>`);
  }

  function collapse(accent, uid) {
    const r = rng(47);
    const cols = ['#d9b47a', '#c99a5e', '#e3c38f', '#8f9aa6', '#b98a52'];
    let blocks = '';
    // a leaning tower of blocks, the top rows sliding off
    for (let row = 0; row < 9; row++) {
      const y = 470 - row * 38, lean = row * row * 0.9, n = row < 6 ? 4 : 3;
      for (let c = 0; c < n; c++) {
        const x = 560 + c * 52 - n * 26 + lean + (row > 5 ? (r() - .3) * 30 : 0);
        const rot = row > 5 ? (r() * 40 - 10).toFixed(0) : (lean * 0.15).toFixed(1);
        blocks += `<rect x="${x.toFixed(0)}" y="${y}" width="50" height="36" rx="2" fill="${cols[(row * 3 + c) % cols.length]}" stroke="#00000033" transform="rotate(${rot} ${(x + 25).toFixed(0)} ${y + 18})"/>`;
      }
    }
    let falling = '';
    for (let i = 0; i < 7; i++) {
      const x = 640 + r() * 220, y = 60 + r() * 160, s = 22 + r() * 22;
      falling += `<rect x="${x.toFixed(0)}" y="${y.toFixed(0)}" width="${s.toFixed(0)}" height="${(s * .72).toFixed(0)}" fill="${cols[i % cols.length]}" transform="rotate(${(r() * 90).toFixed(0)} ${x.toFixed(0)} ${y.toFixed(0)})" stroke="#00000033"/>`;
    }
    let dust = '';
    for (let i = 0; i < 16; i++) dust += `<circle cx="${(420 + r() * 380).toFixed(0)}" cy="${(470 + r() * 50).toFixed(0)}" r="${(20 + r() * 40).toFixed(0)}" fill="#e8d6b8" opacity="${(.15 + r() * .2).toFixed(2)}"/>`;
    return wrap(`
      <rect width="${W}" height="${H}" fill="url(#cs${uid})"/>
      <path d="M0 300 L160 300 L330 420 L330 440 L0 440 Z" fill="#5a3b2a"/>
      <path d="M0 300 L160 300 L330 420" stroke="${accent}" stroke-width="6" fill="none"/>
      <circle cx="420" cy="300" r="34" fill="#6d6a66"/><circle cx="410" cy="290" r="10" fill="#8a8681"/>
      <path d="M330 400 Q 370 330 400 310" stroke="#fff" stroke-opacity=".35" stroke-width="4" stroke-dasharray="8 10" fill="none"/>
      <rect x="0" y="500" width="${W}" height="40" fill="#3d2a20"/>
      ${blocks}${falling}${dust}
      <g transform="translate(700 70)"><circle r="7" fill="#20232b"/><path d="M-6 8 h12 l2 22 h-16z" fill="${accent}"/><path d="M-5 28 l-10 18 M5 28 l12 14 M-7 12 l-16 -10 M7 12 l18 -12" stroke="#20232b" stroke-width="5" stroke-linecap="round"/></g>
    `, `<linearGradient id="cs${uid}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#3a6ea5"/><stop offset=".7" stop-color="#9cc3e0"/><stop offset="1" stop-color="#f3d9b0"/></linearGradient>`);
  }

  function blueprint(accent, uid) {
    let grid = '';
    for (let x = 0; x <= W; x += 24) grid += `<path d="M${x} 0V${H}" stroke="#ffffff" stroke-opacity="${x % 120 ? .05 : .11}"/>`;
    for (let y = 0; y <= H; y += 24) grid += `<path d="M0 ${y}H${W}" stroke="#ffffff" stroke-opacity="${y % 120 ? .05 : .11}"/>`;
    const L = 'stroke="#e9f3ff" stroke-width="5" fill="none" stroke-linejoin="miter"';
    const l = 'stroke="#e9f3ff" stroke-width="2" fill="none"';
    return wrap(`
      <rect width="${W}" height="${H}" fill="#14467a"/>
      ${grid}
      <g transform="translate(90 70)">
        <path d="M0 0H360V250H0Z M200 0V140 M0 140H120 M200 140H360 M120 140V250" ${L}/>
        <path d="M150 140 a50 50 0 0 1 50 -50" ${l}/><path d="M150 140V90" ${l}/>
        <path d="M60 250 a40 40 0 0 1 40 -40" ${l}/>
        <path d="M250 0h60 M250 -6v12 M310 -6v12" stroke="${accent}" stroke-width="4"/>
        <path d="M0 290H360 M0 282v16 M360 282v16" ${l}/>
        <text x="180" y="318" text-anchor="middle" font-family="Bahnschrift, 'Roboto Condensed', sans-serif" font-size="22" fill="#e9f3ff" opacity=".8">36' 0"</text>
        <path d="M30 30h60v40h-60z M260 170h70v50h-70z" stroke="#e9f3ff" stroke-opacity=".5" stroke-width="2" fill="none"/>
      </g>
      <g transform="translate(560 120)">
        <path d="M0 160L160 30L320 160" stroke="${accent}" stroke-width="6" fill="none"/>
        <path d="M30 160V330H290V160" ${L}/>
        <path d="M130 330V250H190V330 M60 200h50v40h-50z M210 200h50v40h-50z" ${l}/>
        <text x="60" y="140" font-family="Bahnschrift, 'Roboto Condensed', sans-serif" font-size="18" fill="#e9f3ff" opacity=".7">8/12</text>
      </g>
    `);
  }

  function vidup(accent, uid) {
    const r = rng(53);
    let px = '';
    for (let y = 0; y < 6; y++) for (let x = 0; x < 8; x++)
      px += `<rect x="${120 + x * 26}" y="${150 + y * 26}" width="26" height="26" fill="hsl(${230 + r() * 40} 60% ${30 + r() * 30}%)"/>`;
    return wrap(`
      <rect width="${W}" height="${H}" fill="url(#vu${uid})"/>
      <g opacity=".9">${px}</g>
      <rect x="120" y="150" width="208" height="156" fill="none" stroke="#fff" stroke-opacity=".6" stroke-width="4"/>
      <path d="M360 300 L470 220 M470 220 h-46 M470 220 v46" stroke="#fff" stroke-width="12" stroke-linecap="round" fill="none"/>
      <rect x="500" y="90" width="360" height="270" rx="10" fill="url(#vs${uid})" stroke="#fff" stroke-width="6"/>
      <path d="M500 300 Q 600 230 690 270 T 860 220 V 350 H 500 Z" fill="#1d1b4f" opacity=".55"/>
      <circle cx="790" cy="150" r="26" fill="#ffd98a"/>
      <path d="M655 190 l60 35 -60 35z" fill="#fff"/>
      <g fill="#ffffff" opacity=".25">${[...Array(9)].map((_, i) => `<rect x="${500 + i * 40 + 8}" y="372" width="24" height="16" rx="3"/>`).join('')}</g>
      <text x="680" y="440" text-anchor="middle" font-family="Bahnschrift, 'Roboto Condensed', sans-serif" font-weight="700" font-size="40" fill="#fff" opacity=".85">4K</text>
    `, `<linearGradient id="vu${uid}" x1="0" y1="0" x2="1" y2="1"><stop offset="0" stop-color="#2b3f9e"/><stop offset="1" stop-color="#5b2fb8"/></linearGradient>
        <linearGradient id="vs${uid}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#5aa7ff"/><stop offset="1" stop-color="#9a7bff"/></linearGradient>`);
  }

  function lanshare(accent, uid) {
    const laptop = (x, y) => `<g transform="translate(${x} ${y})">
      <rect x="0" y="0" width="200" height="130" rx="8" fill="#0e2350" stroke="#cfe0ff" stroke-width="5"/>
      <rect x="14" y="14" width="172" height="102" rx="3" fill="#1b4fb0"/>
      <path d="M-24 138 H224 L208 154 H-8 Z" fill="#cfe0ff"/></g>`;
    let dots = '';
    for (let i = 0; i < 9; i++) dots += `<circle cx="${330 + i * 37}" cy="270" r="5" fill="#fff" opacity="${(.25 + (i % 3) * .25).toFixed(2)}"/>`;
    return wrap(`
      <rect width="${W}" height="${H}" fill="url(#ls${uid})"/>
      ${[...Array(5)].map((_, i) => `<circle cx="480" cy="270" r="${120 + i * 70}" fill="none" stroke="#fff" stroke-opacity="${(.12 - i * .02).toFixed(2)}" stroke-width="2"/>`).join('')}
      ${laptop(90, 200)}${laptop(670, 200)}
      ${dots}
      <g fill="none" stroke="#fff" stroke-width="12" stroke-linecap="round" stroke-linejoin="round">
        <path d="M400 210 H560 M530 182 L560 210 L530 238"/>
        <path d="M560 330 H400 M430 302 L400 330 L430 358"/>
      </g>
      <g transform="translate(170 236)"><path d="M0 0h30l10 10h30v40h-70z" fill="#ffd98a"/></g>
      <g transform="translate(752 236)"><path d="M0 0h30l10 10h30v40h-70z" fill="#ffd98a" opacity=".85"/></g>
    `, `<linearGradient id="ls${uid}" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#4f8fff"/><stop offset="1" stop-color="#1f45a8"/></linearGradient>`);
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
      case 'sail': return sail(accent, uid);
      case 'collapse': return collapse(accent, uid);
      case 'blueprint': return blueprint(accent, uid);
      case 'vidup': return vidup(accent, uid);
      case 'lanshare': return lanshare(accent, uid);
      default: return generic(accent, uid, game.title);
    }
  };
})();
