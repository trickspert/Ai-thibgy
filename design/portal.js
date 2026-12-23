'use strict';
const $ = s => document.querySelector(s);
const $$ = s => [...document.querySelectorAll(s)];
const esc = s => String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const icon = id => `<svg viewBox="0 0 100 100"><use href="#i-${id}"/></svg>`;
const CODE = '1103';
const DATA = window.KNOWLEDGE || { c: [], e: [] };

/* ---------- sound (synthesised, no audio files) ---------- */
const Sound = (() => {
  let ctx, muted = false;
  function tone(freq, dur, type = 'sine', vol = 0.12, delay = 0, slide = 0) {
    if (muted) return;
    ctx = ctx || new (window.AudioContext || window.webkitAudioContext)();
    if (ctx.state === 'suspended') ctx.resume();
    const t = ctx.currentTime + delay, o = ctx.createOscillator(), g = ctx.createGain();
    o.type = type;
    o.frequency.setValueAtTime(freq, t);
    if (slide) o.frequency.exponentialRampToValueAtTime(slide, t + dur);
    g.gain.setValueAtTime(vol, t);
    g.gain.exponentialRampToValueAtTime(0.001, t + dur);
    o.connect(g).connect(ctx.destination);
    o.start(t);
    o.stop(t + dur);
  }
  return {
    click: () => { tone(1500, 0.045, 'square', 0.05); tone(520, 0.07, 'triangle', 0.12); },
    hover: () => tone(2300, 0.025, 'sine', 0.025),
    key: n => tone(440 + n * 55, 0.14, 'triangle', 0.16),
    bad: () => { tone(150, 0.22, 'sawtooth', 0.14); tone(110, 0.3, 'sawtooth', 0.14, 0.1); },
    unlock: () => { [262, 392, 523, 659, 784, 1047].forEach((f, i) => tone(f, 0.7, 'triangle', 0.1, i * 0.07)); tone(80, 1.1, 'sawtooth', 0.08, 0, 640); },
    launch: () => { tone(120, 0.6, 'sawtooth', 0.1, 0, 900); tone(178, 0.6, 'square', 0.04, 0, 660); },
    done: () => { tone(880, 0.15, 'sine', 0.1); tone(1320, 0.3, 'sine', 0.1, 0.09); },
    toggle: () => (muted = !muted),
  };
})();
document.addEventListener('click', e => { if (e.target.closest('button') && !e.target.closest('#pad')) Sound.click(); });
let lastHover;
document.addEventListener('mouseover', e => {
  const el = e.target.closest('button,.hex');
  if (el && el !== lastHover) Sound.hover();
  lastHover = el;
});

function toast(text) {
  const t = $('#toast');
  t.textContent = text;
  t.classList.add('on');
  clearTimeout(toast.timer);
  toast.timer = setTimeout(() => t.classList.remove('on'), 2600);
}

/* ---------- animated background ---------- */
(() => {
  const cv = $('#bg'), g = cv.getContext('2d');
  let w, h, mx = -999, my = -999;
  const bees = Array.from({ length: 34 }, () => ({ x: Math.random(), y: Math.random(), a: Math.random() * 6.3, s: 0.4 + Math.random(), trail: [] }));
  const size = () => { w = cv.width = innerWidth; h = cv.height = innerHeight; };
  addEventListener('resize', size);
  addEventListener('pointermove', e => { mx = e.clientX; my = e.clientY; });
  size();
  function frame(t) {
    requestAnimationFrame(frame);
    if (!$('#v-galaxy').hidden && !$('#app').hidden) return;
    g.clearRect(0, 0, w, h);
    const glow = g.createRadialGradient(w / 2, h / 2, 0, w / 2, h / 2, Math.max(w, h) * 0.65);
    glow.addColorStop(0, '#24170a');
    glow.addColorStop(0.55, '#0d0916');
    glow.addColorStop(1, '#050409');
    g.fillStyle = glow;
    g.fillRect(0, 0, w, h);
    const r = 34, dx = r * Math.sqrt(3), dy = r * 1.5;
    for (let row = 0; row * dy < h + r; row++) {
      for (let col = 0; col * dx < w + dx; col++) {
        const x = col * dx + (row % 2) * dx / 2, y = row * dy;
        const near = Math.max(0, 1 - Math.hypot(x - mx, y - my) / 190);
        const wave = Math.pow(Math.max(0, Math.sin(Math.hypot(x - w / 2, y - h / 2) / 90 - t / 700)), 8);
        g.strokeStyle = `rgba(255,190,50,${0.035 + near * 0.4 + wave * 0.11})`;
        g.beginPath();
        for (let i = 0; i < 6; i++) {
          const a = Math.PI / 3 * i + Math.PI / 6;
          g.lineTo(x + Math.cos(a) * (r - 2), y + Math.sin(a) * (r - 2));
        }
        g.closePath();
        g.stroke();
      }
    }
    g.globalCompositeOperation = 'lighter';
    for (const b of bees) {
      b.a += (Math.random() - 0.5) * 0.35;
      b.x = (b.x + Math.cos(b.a) * b.s * 1.4 / w + 1) % 1;
      b.y = (b.y + Math.sin(b.a) * b.s * 1.4 / h + 1) % 1;
      b.trail.push([b.x * w, b.y * h]);
      if (b.trail.length > 12) b.trail.shift();
      b.trail.forEach(([x, y], i) => {
        g.fillStyle = `rgba(255,201,60,${i / 26})`;
        g.beginPath();
        g.arc(x, y, i / 6, 0, 7);
        g.fill();
      });
    }
    g.globalCompositeOperation = 'source-over';
  }
  requestAnimationFrame(frame);
})();

/* ---------- lock screen ---------- */
let entry = '';
function press(k) {
  if ($('#lock').classList.contains('open')) return;
  if (k === '⌫') entry = entry.slice(0, -1);
  else if (k === 'C') entry = '';
  else if (entry.length < 4) entry += k;
  Sound.key(+k || 0);
  $$('#pins i').forEach((el, i) => el.classList.toggle('on', i < entry.length));
  if (entry.length < 4) return;
  if (entry === CODE) {
    Sound.unlock();
    $('#lockmsg').textContent = 'Welcome back. Waking the hive…';
    setTimeout(() => {
      $('#lock').classList.add('open');
      $('#app').hidden = false;
      buildComb();
    }, 450);
  } else {
    Sound.bad();
    $('#pins').classList.add('bad');
    $('#lockmsg').textContent = 'Wrong code';
    setTimeout(() => {
      entry = '';
      $('#pins').classList.remove('bad');
      $$('#pins i').forEach(el => el.classList.remove('on'));
      $('#lockmsg').textContent = 'Enter the hive code';
    }, 600);
  }
}
for (const k of ['1', '2', '3', '4', '5', '6', '7', '8', '9', 'C', '0', '⌫']) {
  const b = document.createElement('button');
  b.textContent = k;
  b.onclick = () => press(k);
  $('#pad').append(b);
}
addEventListener('keydown', e => {
  if (!$('#lock').classList.contains('open')) {
    if (/^\d$/.test(e.key)) press(e.key);
    if (e.key === 'Backspace') press('⌫');
  } else if (e.key === 'Escape') {
    closeDrawer();
    $('#modal').hidden = true;
    $('#reader').hidden = true;
  }
});
$('#lockbtn').onclick = () => {
  entry = '';
  $$('#pins i').forEach(el => el.classList.remove('on'));
  $('#lockmsg').textContent = 'Enter the hive code';
  $('#modal').hidden = true;
  $('#lock').classList.remove('open');
  $('#app').hidden = true;
};
$('#mute').onclick = e => { e.currentTarget.textContent = Sound.toggle() ? '🔇' : '🔊'; };

/* ---------- swarm (sample data until agents are wired up) ---------- */
const BEES = [
  ['Atlas', 'Architect', 'Sonnet', 'Plans the game structure and shared contracts.', 'Split the project into server, client and shared modules', 'Wrote the round-loop state chart'],
  ['Nova', 'Gameplay', 'Sonnet', 'Core mechanics and game loop in Luau.', 'Added a double jump with server-side checks', 'Tuned sprint acceleration'],
  ['Vault', 'Data & Saves', 'Sonnet', 'DataStores, session locks, player profiles.', 'Added save retry with backoff', 'Versioned the player data schema'],
  ['Pixel', 'UI / UX', 'Haiku', 'Menus, HUD and mobile layout.', 'Rebuilt the shop grid for phones', 'Added button press animations'],
  ['Terra', 'World Builder', 'Haiku', 'Maps, islands, spawning and streaming.', 'Placed 3 island spawn zones', 'Enabled streaming-friendly grouping'],
  ['Motion', 'Animation & VFX', 'Haiku', 'Tweens, particles, camera feel.', 'Added a coin pickup burst', 'Smoothed the door tween'],
  ['Echo', 'Sound', 'Haiku', 'Music, effects and audio mixing.', 'Set up SoundGroups for mixing', 'Added footstep variation'],
  ['Coin', 'Monetization', 'Haiku', 'Passes, products and receipts.', 'Drafted an idempotent ProcessReceipt', 'Listed 3 game pass ideas'],
  ['Pulse', 'Retention & Analytics', 'Haiku', 'Daily rewards, events, funnels.', 'Added a 7-day reward streak', 'Logged the onboarding funnel'],
  ['Aegis', 'Security & QA', 'Sonnet', 'Anti-exploit checks and bug hunting.', 'Rate-limited 4 RemoteEvents', 'Flagged a client-trusted price'],
].map(([name, role, model, about, ...done], i) => ({
  name, role, model, about, status: 'idle',
  log: done.map((text, j) => ({ text, when: `sample · ${(j + 1) * 2 + i % 3}h ago` })),
}));
const PROJECTS = [
  { name: 'Skybound Isles' }, { name: 'Emberfall' }, { name: 'Neon District' },
  { name: 'Lunar Outpost' }, { name: 'Deep Dive for Treasure', locked: true },
];
let project = 0, selected = null, timers = [];

/* Layout: rows of 4-3-4 so the Queen sits dead centre with ten bees around. */
const SLOTS = [[-1.5, -1], [-0.5, -1], [0.5, -1], [1.5, -1], [-1, 0], [1, 0], [-1.5, 1], [-0.5, 1], [0.5, 1], [1.5, 1]];
function buildComb() {
  // Layout size, not getBoundingClientRect: the intro zoom would shrink it.
  const wrap = $('#combwrap'), comb = $('#comb'), box = { width: wrap.clientWidth, height: wrap.clientHeight };
  if (!box.width) return;
  const H = Math.min((box.width - 30) / 4.3 * 1.1547, (box.height - 20) / 2.65, 215);
  const W = H * 0.866, cx = box.width / 2, cy = box.height / 2;
  const first = !comb.children.length;
  comb.innerHTML = '';
  let lines = '';
  const cell = (slot, html, cls, i) => {
    const d = document.createElement('div');
    d.className = `hex ${cls}`;
    d.tabIndex = 0;
    d.setAttribute('role', 'button');
    const x = cx + slot[0] * (W + 7), y = cy + slot[1] * (H * 0.75 + 7);
    d.style.cssText = `--w:${W}px;width:${W}px;height:${H}px;left:${x - W / 2}px;top:${y - H / 2}px`;
    if (first) d.style.animationDelay = `${i * 60}ms`;
    else if (!/queen|working/.test(cls)) d.style.animation = 'none';
    d.innerHTML = `<div class="in">${html}</div>`;
    d.onclick = () => { Sound.click(); openDrawer(i - 1); };
    d.onkeydown = e => { if (e.key === 'Enter') d.click(); };
    comb.append(d);
    return [x, y];
  };
  cell([0, 0], `${icon('queen')}<b>QUEEN</b><small>Master overseer</small><em>watching ${BEES.length}</em>`, `queen${selected === -1 ? ' sel' : ''}`, 0);
  BEES.forEach((b, i) => {
    const [x, y] = cell(SLOTS[i], `<div class="fill" style="height:${b.progress || 0}%"></div>${icon('bee')}<b>${b.name}</b><small>${b.role}</small><em>${b.status}</em>`,
      `${b.status}${selected === i ? ' sel' : ''}`, i + 1);
    lines += `<line x1="${cx}" y1="${cy}" x2="${x}" y2="${y}" class="${b.status === 'working' ? 'live' : ''}"/>`;
  });
  $('#beams').innerHTML = lines;
  paintStats();
}
new ResizeObserver(() => buildComb()).observe($('#combwrap'));

function paintStats() {
  $('#s-work').textContent = BEES.filter(b => b.status === 'working').length;
  $('#s-done').textContent = BEES.reduce((n, b) => n + b.log.length, 0);
  $('#s-know').textContent = DATA.e.length.toLocaleString('en-US');
  const haiku = BEES.filter(b => b.model === 'Haiku').length;
  $('#plan').innerHTML = [['Haiku (cheap)', haiku], ['Sonnet (heavy work)', BEES.length - haiku]]
    .map(([n, v]) => `<div class="meter">${n} · ${v} bees<div><i style="width:${v * 10}%"></i></div></div>`).join('');
}
function paintProjects() {
  $('#projects').innerHTML = PROJECTS.map((p, i) =>
    `<button class="proj ${i === project ? 'on' : ''} ${p.locked ? 'locked' : ''}" data-p="${i}"><span>${esc(p.name)}</span><span>${p.locked ? '🔒' : ''}</span></button>`).join('');
  $$('.proj').forEach(el => el.onclick = () => {
    const i = +el.dataset.p;
    if (PROJECTS[i].locked) return toast(`${PROJECTS[i].name} is locked. The bees will not touch it.`);
    project = i;
    paintProjects();
  });
}
paintProjects();

function openDrawer(i) {
  selected = i;
  const queen = i < 0, b = BEES[i];
  const log = queen
    ? BEES.flatMap(x => x.log.slice(0, 1).map(l => ({ text: `${x.name}: ${l.text}`, when: l.when })))
    : b.log;
  $('#drawer').innerHTML = `
    <div class="dhead">${icon(queen ? 'queen' : 'bee')}<div><h2>${queen ? 'Queen Bee' : b.name}</h2><div style="color:var(--dim)">${queen ? 'Master overseer' : b.role}</div></div><button class="x" aria-label="Close">✕</button></div>
    <p style="margin-top:10px">${queen ? 'Breaks your request into tasks, hands them to the right bees, and checks each one stays on its own job.' : b.about}</p>
    <div class="chips">${queen ? '<span class="chip">10 bees</span><span class="chip">reviews all work</span>' : `<span class="chip">own lane</span><span class="chip">${b.status}</span>`}</div>
    <h3>Model</h3><div class="seg">${['Haiku', 'Sonnet', 'Opus'].map(m => `<button data-m="${m}" class="${m === (queen ? queenModel : b.model) ? 'on' : ''}">${m}</button>`).join('')}</div>
    <h3>${queen ? 'Latest from the swarm' : 'Latest improvements'}</h3>
    ${log.map(l => `<div class="item">${esc(l.text)}<small>${esc(l.when)}</small></div>`).join('')}
    ${queen ? '' : '<button class="gold wide" id="send">Send this bee to work</button>'}`;
  $('#drawer .x').onclick = closeDrawer;
  $$('.seg button').forEach(el => el.onclick = () => {
    if (queen) queenModel = el.dataset.m; else b.model = el.dataset.m;
    openDrawer(i);
  });
  if (!queen) $('#send').onclick = () => run([i], `Quick pass on ${PROJECTS[project].name}`);
  $('#v-hive').classList.add('open');
  requestAnimationFrame(buildComb);
}
let queenModel = 'Sonnet';
function closeDrawer() {
  selected = null;
  $('#v-hive').classList.remove('open');
  requestAnimationFrame(buildComb);
}

function run(ids, brief) {
  const free = ids.filter(i => BEES[i].status !== 'working');
  if (!free.length) return toast('Those bees are already working.');
  Sound.launch();
  toast(`Simulation: ${free.length} bee${free.length > 1 ? 's' : ''} flying out`);
  for (const i of free) {
    const b = BEES[i], step = 3 + Math.random() * 5;
    b.status = 'working';
    b.progress = 0;
    const timer = setInterval(() => {
      b.progress += step;
      const fill = $$('.hex')[i + 1]?.querySelector('.fill');
      if (b.progress < 100) { if (fill) fill.style.height = `${b.progress}%`; return; }
      clearInterval(timer);
      b.status = 'done';
      b.progress = 0;
      b.log.unshift({ text: `Simulated run: ${brief}`, when: `simulation · ${new Date().toLocaleTimeString()}` });
      Sound.done();
      buildComb();
      paintLog();
      if (selected === i) openDrawer(i);
    }, 250);
    timers.push(timer);
  }
  buildComb();
}

function paintLog() {
  $('#loglist').innerHTML = BEES.flatMap(b => b.log.map(l => ({ b, l })))
    .sort((x, y) => y.l.when.startsWith('simulation') - x.l.when.startsWith('simulation'))
    .map(({ b, l }) => `<div class="item"><b>${b.name}</b> · ${esc(l.text)}<small>${esc(l.when)}</small></div>`).join('');
}
paintLog();

$('#brief').onsubmit = e => {
  e.preventDefault();
  const text = $('#briefText').value.trim();
  if (!text) return toast('Tell the Queen what you want first.');
  const words = [[1, /game|mechanic|system|pet|fight|jump|quest/i], [2, /save|data|inventory|pet/i], [3, /ui|menu|shop|hud|button/i], [4, /map|island|world|level/i], [5, /anim|effect|vfx|camera/i], [6, /sound|music|audio/i], [7, /shop|pass|robux|monet|money/i], [8, /daily|reward|event|retention/i]];
  let ids = [0, ...words.filter(([, re]) => re.test(text)).map(([i]) => i), 9];
  if (ids.length < 4) ids = [0, 1, 3, 9];
  $('#modal').innerHTML = `<div class="card"><h3>Queen's plan · ${esc(PROJECTS[project].name)}</h3><p>“${esc(text)}”</p>
    <p style="color:var(--dim);font-size:12px">Preview: bees are picked by keyword. The real Queen will write each task.</p>
    ${ids.map(i => `<label class="task">${icon('bee')}<span><b>${BEES[i].name}</b><small>${BEES[i].about}</small></span><input type="checkbox" checked value="${i}"></label>`).join('')}
    <div class="row"><button id="cancel">Cancel</button><button class="gold" id="go">Release the swarm 🐝</button></div></div>`;
  $('#modal').hidden = false;
  $('#cancel').onclick = () => { $('#modal').hidden = true; };
  $('#go').onclick = () => {
    const chosen = $$('#modal input:checked').map(el => +el.value);
    $('#modal').hidden = true;
    $('#briefText').value = '';
    if (chosen.length) run(chosen, text);
  };
};

$$('nav button').forEach(el => el.onclick = () => {
  $$('nav button').forEach(x => x.classList.toggle('on', x === el));
  for (const v of ['hive', 'galaxy', 'log']) $(`#v-${v}`).hidden = v !== el.dataset.view;
  if (el.dataset.view === 'galaxy') Galaxy.start();
  if (el.dataset.view === 'hive') buildComb();
});

/* ---------- knowledge galaxy ---------- */
const Galaxy = (() => {
  const cv = $('#galaxy'), g = cv.getContext('2d');
  const COLORS = ['#ffc93c', '#7ff6ff', '#ff7ac6', '#8dff8a', '#b99bff', '#ff9d5c', '#5cb8ff', '#fff3a8', '#ff6b7f', '#5cffd0', '#d6a2ff', '#a8d0ff', '#ffd0a8', '#c8ff5c', '#ffffff'];
  let seed = 7;
  const rnd = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  const gauss = () => (rnd() + rnd() + rnd() - 1.5) / 1.5;
  const stars = DATA.e.map(([c, t, s, u]) => {
    const r = 40 + Math.pow(rnd(), 0.75) * 560;
    const a = (c / DATA.c.length) * Math.PI * 2 + r / 150 + gauss() * 0.34;
    return { c, t, s, u, x: Math.cos(a) * r + gauss() * 22, z: Math.sin(a) * r + gauss() * 22, y: gauss() * 55 * (1 - r / 900), size: rnd() < 0.03 ? 4.4 : 1.6 + rnd() * 1.6, sx: 0, sy: 0, on: true, k: (t + ' ' + s).toLowerCase() };
  });
  const byCat = DATA.c.map((_, i) => stars.filter(s => s.c === i));
  const off = new Set();
  let yaw = 0, tilt = 0.95, zoom = 1, drag = null, hits = null, active = null, running = false, w = 0, h = 0;

  function frame(t) {
    if ($('#v-galaxy').hidden || $('#app').hidden) { running = false; return; }
    requestAnimationFrame(frame);
    const box = cv.getBoundingClientRect(), dpr = Math.min(devicePixelRatio || 1, 2);
    if (w !== box.width || h !== box.height) {
      w = box.width; h = box.height;
      cv.width = w * dpr; cv.height = h * dpr;
    }
    g.setTransform(dpr, 0, 0, dpr, 0, 0);
    g.globalCompositeOperation = 'source-over';
    g.fillStyle = '#04030a';
    g.fillRect(0, 0, w, h);
    const core = g.createRadialGradient(w / 2, h / 2, 0, w / 2, h / 2, 260 * zoom);
    core.addColorStop(0, 'rgba(255,190,80,.5)');
    core.addColorStop(0.3, 'rgba(120,60,160,.16)');
    core.addColorStop(1, 'rgba(0,0,0,0)');
    g.fillStyle = core;
    g.fillRect(0, 0, w, h);
    g.globalCompositeOperation = 'lighter';
    if (!drag && !active) yaw += 0.0007;
    const cos = Math.cos(yaw), sin = Math.sin(yaw), ct = Math.cos(tilt), st = Math.sin(tilt);
    const scale = Math.min(w, h * 1.5) / 1550 * zoom;
    byCat.forEach((list, c) => {
      if (off.has(c)) return;
      g.fillStyle = COLORS[c % COLORS.length];
      for (let i = 0; i < list.length; i++) {
        const s = list[i];
        const x = s.x * cos - s.z * sin, z = s.x * sin + s.z * cos;
        const y = s.y * ct - z * st, depth = s.y * st + z * ct;
        const p = 900 / (900 + depth);
        s.sx = w / 2 + x * p * scale * 1.35;
        s.sy = h / 2 + y * p * scale * 1.35;
        const d = s.size * p * Math.sqrt(zoom);
        const lit = !hits || hits.has(s);
        g.globalAlpha = lit ? Math.min(1, 0.65 + p * 0.45) * (s.size > 3 ? 0.75 + Math.sin(t / 300 + i) * 0.25 : 1) : 0.07;
        g.fillRect(s.sx - d / 2, s.sy - d / 2, d, d);
        if (lit && (hits || s.size > 3)) {
          g.globalAlpha = 0.18;
          g.beginPath();
          g.arc(s.sx, s.sy, d * 1.8, 0, 7);
          g.fill();
        }
      }
    });
    g.globalAlpha = 1;
    if (active) {
      g.strokeStyle = '#fff';
      g.lineWidth = 1.5;
      g.beginPath();
      g.arc(active.sx, active.sy, 9 + Math.sin(t / 200) * 3, 0, 7);
      g.stroke();
    }
  }

  function nearest(e) {
    const box = cv.getBoundingClientRect(), x = e.clientX - box.left, y = e.clientY - box.top;
    let best = null, dist = 81;
    for (const s of stars) {
      if (off.has(s.c) || (hits && !hits.has(s))) continue;
      const d = (s.sx - x) ** 2 + (s.sy - y) ** 2;
      if (d < dist) { dist = d; best = s; }
    }
    return { best, x, y };
  }
  function read(s) {
    active = s;
    Sound.done();
    const r = $('#reader');
    r.hidden = false;
    r.innerHTML = `<button class="x" style="float:right" aria-label="Close">✕</button><span class="chip" style="color:${COLORS[s.c % COLORS.length]}">${esc(DATA.c[s.c])}</span><h2>${esc(s.t)}</h2><p>${esc(s.s)}</p>${/^https:\/\//.test(s.u) ? `<a href="${esc(s.u)}" target="_blank" rel="noopener">Read the full page ↗<br><small>${esc(s.u)}</small></a>` : ''}`;
    r.querySelector('.x').onclick = () => { r.hidden = true; active = null; };
  }

  cv.addEventListener('pointerdown', e => { drag = { x: e.clientX, y: e.clientY, moved: 0 }; cv.setPointerCapture(e.pointerId); });
  cv.addEventListener('pointermove', e => {
    const tip = $('#tip');
    if (drag) {
      const dx = e.clientX - drag.x, dy = e.clientY - drag.y;
      yaw += dx * 0.005;
      tilt = Math.max(0.15, Math.min(1.5, tilt + dy * 0.004));
      drag.moved += Math.abs(dx) + Math.abs(dy);
      drag.x = e.clientX; drag.y = e.clientY;
      tip.hidden = true;
      return;
    }
    const { best, x, y } = nearest(e);
    tip.hidden = !best;
    if (best) {
      tip.textContent = best.t;
      tip.style.left = `${Math.min(x + 14, w - 270)}px`;
      tip.style.top = `${y + 14}px`;
    }
  });
  cv.addEventListener('pointerup', e => {
    if (drag && drag.moved < 6) {
      const { best } = nearest(e);
      if (best) read(best);
    }
    drag = null;
  });
  cv.addEventListener('pointerleave', () => { $('#tip').hidden = true; });
  cv.addEventListener('wheel', e => { e.preventDefault(); zoom = Math.max(0.5, Math.min(5, zoom * Math.exp(-e.deltaY * 0.001))); }, { passive: false });

  $('#q').oninput = e => {
    const terms = e.target.value.toLowerCase().split(/\s+/).filter(t => t.length > 1);
    const out = $('#results');
    if (!terms.length) { hits = null; out.innerHTML = ''; return; }
    const found = stars.filter(s => !off.has(s.c) && terms.every(t => s.k.includes(t)));
    hits = new Set(found);
    const score = s => terms.reduce((n, t) => n + (s.t.toLowerCase().includes(t) ? 2 : 0) + (s.t.toLowerCase() === t ? 5 : 0), 0) - s.t.length / 500;
    const top = found.map(s => [score(s), s]).sort((a, b) => b[0] - a[0]).slice(0, 25);
    out.innerHTML = `<p>${found.length} stars lit</p>` + top.map(([, s], i) => `<button data-i="${i}">${esc(s.t)}<br><small>${esc(DATA.c[s.c])}</small></button>`).join('');
    out.querySelectorAll('button').forEach(b => b.onclick = () => read(top[+b.dataset.i][1]));
  };
  DATA.c.forEach((name, c) => {
    const b = document.createElement('button');
    b.innerHTML = `<i style="background:${COLORS[c % COLORS.length]}"></i>${esc(name)} ${byCat[c].length}`;
    b.onclick = () => {
      off.has(c) ? off.delete(c) : off.add(c);
      b.classList.toggle('off', off.has(c));
      $('#q').oninput({ target: $('#q') });
    };
    $('#legend').append(b);
  });

  return { start() { if (!running) { running = true; requestAnimationFrame(frame); } } };
})();
