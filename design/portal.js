'use strict';
const $ = s => document.querySelector(s);
const $$ = s => [...document.querySelectorAll(s)];
const esc = s => String(s).replace(/[&<>"]/g, c => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));
const icon = id => `<svg viewBox="0 0 100 100"><use href="#i-${id}"/></svg>`;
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

/* ---------- engine bridge ---------- */
const api = (method, args = {}) => window.hive(window.HIVE_TOKEN, method, JSON.stringify(args));
const act = async (method, args) => {
  try { return await api(method, args); }
  catch (e) { Sound.bad(); toast(String(e.message || e)); return null; }
};
let S = null, unlocked = false, rev = 0, mode = 'build', selected = null, lastNotice = null;
let picked = new Set(), pickedFor = null;
const opened = new Set(), statuses = new Map();
const active = r => r.status === 'working' || r.status === 'queued';
const bee = id => S.bees.find(b => b.id === id);
const project = () => S && (S.projects || []).find(p => p.id === S.current);
const runs = () => (S && S.runs) || [];
const num = n => n >= 1000 ? `${(n / 1000).toFixed(1)}k` : String(n);
const clock = t => new Date(t).toLocaleString([], { month: 'short', day: 'numeric', hour: '2-digit', minute: '2-digit' });

// Minimal formatting for model text. Everything is escaped first.
function md(text) {
  return String(text).split(/```[\w-]*\n?/).map((part, i) => i % 2
    ? `<pre>${esc(part)}</pre>`
    : esc(part).replace(/`([^`\n]+)`/g, '<code>$1</code>').replace(/\*\*([^*\n]+)\*\*/g, '<b>$1</b>').replace(/\n/g, '<br>')).join('');
}

async function poll() {
  if (!unlocked) return;
  try {
    const next = await api('state', { rev });
    if (unlocked && next.rev !== rev) {
      rev = next.rev;
      if (next.bees) apply(next);
    }
  } catch (e) { console.warn(e); }
  setTimeout(poll, 350);
}

function apply(next) {
  S = next;
  for (const r of runs()) {
    const before = statuses.get(r.id);
    if (before && before !== r.status) {
      if (r.status === 'done') Sound.done();
      if (r.status === 'failed') Sound.bad();
    }
    statuses.set(r.id, r.status);
  }
  if (S.notice.n !== lastNotice) {
    if (lastNotice !== null && S.notice.text) toast(S.notice.text);
    lastNotice = S.notice.n;
  }
  if (S.plan && S.plan.id !== pickedFor) {
    pickedFor = S.plan.id;
    picked = new Set(S.plan.tasks.map(t => t.bee));
    Sound.done();
  }
  paintAll();
}
function paintAll() {
  if (!S) return;
  paintStatus();
  paintSide();
  paintComb();
  paintFeed();
  paintDrawer();
  paintLog();
}

/* ---------- lock screen ---------- */
let entry = '', checking = false;
const dots = () => $$('#pins i').forEach((el, i) => el.classList.toggle('on', i < entry.length));
async function press(k) {
  if (unlocked || checking) return;
  if (k === '⌫') entry = entry.slice(0, -1);
  else if (k === 'C') entry = '';
  else if (entry.length < 4) entry += k;
  Sound.key(+k || 0);
  dots();
  if (entry.length < 4) return;
  checking = true;
  let answer;
  try { answer = await api('unlock', { code: entry }); }
  catch (e) { answer = { ok: false, message: String(e.message || e) }; }
  if (answer.ok) {
    Sound.unlock();
    $('#lockmsg').textContent = 'Welcome back. Waking the hive…';
    unlocked = true;
    rev = 0;
    lastNotice = null;
    setTimeout(() => {
      checking = false;
      $('#lock').classList.add('open');
      $('#app').hidden = false;
      paintAll();
    }, 450);
    poll();
  } else {
    Sound.bad();
    $('#pins').classList.add('bad');
    $('#lockmsg').textContent = answer.message;
    setTimeout(() => {
      entry = '';
      checking = false;
      $('#pins').classList.remove('bad');
      dots();
      $('#lockmsg').textContent = 'Enter the hive code';
    }, 1100);
  }
}
for (const k of ['1', '2', '3', '4', '5', '6', '7', '8', '9', 'C', '0', '⌫']) {
  const b = document.createElement('button');
  b.textContent = k;
  b.onclick = () => press(k);
  $('#pad').append(b);
}
addEventListener('keydown', e => {
  if (!unlocked) {
    if (/^\d$/.test(e.key)) press(e.key);
    if (e.key === 'Backspace') press('⌫');
  } else if (e.key === 'Escape') {
    closeDrawer();
    $('#reader').hidden = true;
  }
});
$('#lockbtn').onclick = () => {
  act('lock');
  unlocked = false;
  S = null;
  entry = '';
  dots();
  closeDrawer();
  $('#feed').innerHTML = '';
  $('#loglist').innerHTML = '';
  $('#lockmsg').textContent = 'Enter the hive code';
  $('#lock').classList.remove('open');
  $('#app').hidden = true;
};
$('#mute').onclick = e => { e.currentTarget.textContent = Sound.toggle() ? '🔇' : '🔊'; };
// The window must never leave the portal page.
for (const type of ['dragover', 'drop']) addEventListener(type, e => e.preventDefault());
document.addEventListener('click', e => {
  const a = e.target.closest('a[href]');
  if (!a) return;
  e.preventDefault();
  act('openURL', { url: a.getAttribute('href') });
});

/* ---------- status, projects, settings ---------- */
const STATE_TEXT = { checking: 'Checking Claude…', missing: 'Claude not installed', outdated: 'Claude needs update', signedout: 'Sign in to Claude', ready: 'Claude connected' };
function paintStatus() {
  const s = $('#status'), c = S.claude;
  s.textContent = c.state === 'ready' ? `● ${c.detail}` : STATE_TEXT[c.state];
  s.className = `badge ${c.state === 'ready' ? 'ready' : 'bad'}`;
  s.title = `${c.detail} ${c.version || ''}`;
}
$('#status').onclick = () => act('checkClaude');

let sideKey = '';
function paintSide() {
  const work = runs().filter(r => r.status === 'working').length;
  $('#s-work').textContent = work;
  $('#s-done').textContent = runs().filter(r => r.status === 'done' && !r.undone && (r.files || []).length).length;
  $('#s-know').textContent = DATA.e.length.toLocaleString('en-US');
  const today = new Date().toDateString();
  const used = { haiku: 0, sonnet: 0, opus: 0 };
  for (const r of runs()) if (new Date(r.started).toDateString() === today) used[r.model] += r.usage.input + r.usage.output;
  const top = Math.max(1, ...Object.values(used));
  const lim = S.limit && S.limit.resetsAt ? `<div class="meter">Usage window resets ${esc(clock(S.limit.resetsAt * 1000))}${typeof S.limit.utilization === 'number' ? ` · ${Math.round(S.limit.utilization * 100)}% used` : ''}</div>` : '';
  $('#plan').innerHTML = Object.entries(used).map(([m, v]) => `<div class="meter">${m[0].toUpperCase() + m.slice(1)} · ${num(v)}<div><i style="width:${v / top * 100}%"></i></div></div>`).join('') + lim;
  $('#parallel').value = S.settings.parallel;
  $('#review').checked = S.settings.review;

  const key = JSON.stringify([S.projects, S.current]);
  if (key === sideKey) return;
  sideKey = key;
  const list = S.projects || [], p = project();
  $('#projects').innerHTML = list.map(x => `<button class="proj ${x.id === S.current ? 'on' : ''} ${x.locked ? 'locked' : ''}" data-p="${esc(x.id)}" title="${esc(x.path)}"><span>${esc(x.name)}</span><span>${x.locked ? '🔒' : ''}</span></button>`).join('')
    || '<p style="color:var(--dim);font-size:12px">No projects yet.</p>';
  $$('.proj').forEach(el => el.onclick = () => act('selectProject', { id: el.dataset.p }));
  $('#projtools').innerHTML = p ? '<button class="mini" id="p-open">Open folder</button><button class="mini" id="p-studio">Open in Studio</button>'
    + `<button class="mini" id="p-lock">${p.locked ? 'Unlock' : 'Lock'}</button><button class="mini" id="p-remove">Remove</button>` : '';
  if (!p) return;
  $('#p-open').onclick = () => act('openProject', { id: p.id });
  $('#p-studio').onclick = () => act('exportStudio', { id: p.id });
  $('#p-lock').onclick = () => act('lockProject', { id: p.id, locked: !p.locked });
  $('#p-remove').onclick = () => { if (confirm(`Remove ${p.name} from the portal? The files stay on your PC.`)) act('removeProject', { id: p.id }); };
}
$('#newproject').onsubmit = async e => {
  e.preventDefault();
  if (await act('createProject', { name: $('#newname').value })) $('#newname').value = '';
};
$('#addfolder').onclick = () => act('addFolder');
$('#parallel').onchange = e => act('setParallel', { number: +e.target.value });
$('#review').onchange = e => act('setReview', { enabled: e.target.checked });
$('#shortcut').onclick = async () => { if (await act('shortcut')) toast('Hive Portal is on your desktop'); };

/* ---------- honeycomb ---------- */
/* Rows of 4-3-4 so the Queen sits dead centre with ten bees around. */
const SLOTS = [[-1.5, -1], [-0.5, -1], [0.5, -1], [1.5, -1], [-1, 0], [1, 0], [-1.5, 1], [-0.5, 1], [0.5, 1], [1.5, 1]];
let combKey = '';
function buildComb() {
  if (!S) return;
  // Layout size, not getBoundingClientRect: the intro zoom would shrink it.
  const wrap = $('#combwrap'), comb = $('#comb'), w = wrap.clientWidth, h = wrap.clientHeight;
  if (!w) return;
  const key = `${w}x${h}`;
  if (key === combKey && comb.children.length) return;
  const first = !comb.children.length;
  combKey = key;
  const H = Math.min((w - 30) / 4.3 * 1.1547, (h - 20) / 2.65, 215), W = H * 0.866, cx = w / 2, cy = h / 2;
  comb.innerHTML = '';
  let lines = '';
  [[0, 0], ...SLOTS].forEach((slot, i) => {
    const d = document.createElement('div'), b = S.bees[i - 1];
    d.className = 'hex';
    d.tabIndex = 0;
    d.setAttribute('role', 'button');
    d.dataset.bee = b ? b.id : 'queen';
    const x = cx + slot[0] * (W + 7), y = cy + slot[1] * (H * 0.75 + 7);
    d.style.cssText = `--w:${W}px;width:${W}px;height:${H}px;left:${x - W / 2}px;top:${y - H / 2}px;animation-delay:${first ? i * 60 : 0}ms`;
    d.innerHTML = `<div class="in">${icon(b ? 'bee' : 'queen')}<b>${b ? esc(b.name) : 'QUEEN'}</b><small>${b ? esc(b.role) : 'Master overseer'}</small><em></em></div>`;
    d.onclick = () => { Sound.click(); openDrawer(b ? b.id : 'queen'); };
    d.onkeydown = e => { if (e.key === 'Enter') d.click(); };
    comb.append(d);
    if (b) lines += `<line x1="${cx}" y1="${cy}" x2="${x}" y2="${y}" data-bee="${b.id}"/>`;
  });
  $('#beams').innerHTML = lines;
}
function beeStatus(id) {
  const mine = runs().filter(r => r.bee === id);
  const now = mine.find(r => r.status === 'working') || mine.find(r => r.status === 'queued');
  if (now) return now.status === 'working' ? ['working', now.activity] : ['', 'waiting'];
  const last = mine[mine.length - 1];
  if (last && Date.now() - new Date(last.ended) < 600000) {
    if (last.status === 'done') return ['done', 'done'];
    if (last.status === 'failed') return ['failed', 'failed'];
  }
  return ['', 'idle'];
}
function paintComb() {
  buildComb();
  for (const el of $$('.hex')) {
    const id = el.dataset.bee;
    let cls, text;
    if (id === 'queen') {
      cls = `queen ${S.queen.state !== 'idle' ? 'thinking' : ''}`;
      text = S.queen.state === 'idle' ? `watching ${S.bees.length}` : S.queen.state;
    } else {
      [cls, text] = beeStatus(id);
    }
    const name = `hex ${cls}${selected === id ? ' sel' : ''}`;
    if (el.className !== name) el.className = name;
    el.querySelector('em').textContent = text;
    el.title = text;
    $(`#beams line[data-bee="${id}"]`)?.classList.toggle('live', cls === 'working');
  }
}
new ResizeObserver(() => { if (S) { paintComb(); } }).observe($('#combwrap'));

/* ---------- bee drawer ---------- */
function openDrawer(id) {
  if (!S) return;
  selected = id;
  const queen = id === 'queen', b = queen ? null : bee(id), d = $('#drawer');
  d.innerHTML = `
    <div class="dhead">${icon(queen ? 'queen' : 'bee')}<div><h2>${queen ? 'Queen Bee' : esc(b.name)}</h2><div style="color:var(--dim)">${queen ? 'Master overseer' : esc(b.role)}</div></div><button class="x" aria-label="Close">✕</button></div>
    <p style="margin-top:10px">${queen ? 'Plans each mission, hands tasks to the right bees, then checks that each one did its own job.' : esc(b.about)}</p>
    <div class="chips">${queen ? '<span class="chip">plans</span><span class="chip">reviews</span><span class="chip">answers chat</span>' : b.lanes.map(l => `<span class="chip" title="This bee's folder">${esc(l.replace('/**', ''))}</span>`).join('')}</div>
    <h3>Model</h3><div class="seg" id="dmodel">${['haiku', 'sonnet', 'opus'].map(m => `<button data-m="${m}">${m[0].toUpperCase() + m.slice(1)}</button>`).join('')}</div>
    ${queen ? '' : `<h3>Give ${esc(b.name)} a task</h3><textarea id="dtask" rows="3" maxlength="4000" placeholder="What should ${esc(b.name)} do?"></textarea><button class="gold wide" id="dsend">Send ${esc(b.name)} to work</button>`}
    <h3 style="margin-top:14px">${queen ? 'Latest mission reports' : 'Latest improvements'}</h3><div id="dlog"></div>`;
  d.hidden = false;
  d.querySelector('.x').onclick = closeDrawer;
  $$('#dmodel button').forEach(el => el.onclick = () => act('setModel', { bee: id, model: el.dataset.m }));
  if (!queen) {
    $('#dsend').onclick = async () => {
      const text = $('#dtask').value.trim();
      if (!text) return toast(`Tell ${b.name} what to do first.`);
      if (await act('runBee', { bee: id, text })) { Sound.launch(); $('#dtask').value = ''; }
    };
  }
  paintComb();
  paintDrawer(true);
}
function closeDrawer() {
  selected = null;
  $('#drawer').hidden = true;
  if (S) paintComb();
}
function filesHtml(files) {
  return (files || []).map(f => `${esc(f.path)} ${f.new ? '<b>new</b> ' : ''}<b>+${f.added}</b> <s>−${f.removed}</s>`).join('<br>');
}
let drawerKey = '';
function paintDrawer(force) {
  if (!selected || $('#drawer').hidden) return;
  const queen = selected === 'queen';
  const model = queen ? S.queen.model : bee(selected).model;
  $$('#dmodel button').forEach(el => el.classList.toggle('on', el.dataset.m === model));
  const list = queen
    ? (S.missions || []).filter(m => m.report).slice(-8).reverse()
    : runs().filter(r => r.bee === selected && !active(r)).slice(-15).reverse();
  const now = queen ? null : runs().find(r => r.bee === selected && active(r));
  const key = JSON.stringify([selected, list, now && [now.status, now.activity]]);
  if (!force && key === drawerKey) return;
  drawerKey = key;
  const name = id => (S.projects || []).find(p => p.id === id)?.name || 'removed project';
  const items = queen
    ? list.map(m => `<div class="item">${md(m.report)}<small>${esc(name(m.project))} · ${esc(clock(m.started))}</small></div>`)
    : list.map(r => `<div class="item">${md(r.summary || r.activity)}<div class="files">${filesHtml(r.files)}</div>
        <small>${esc(name(r.project))} · ${esc(clock(r.started))} · ${r.status} · ${num(r.usage.input + r.usage.output)} tokens${r.undone ? ' · undone' : ''}</small>
        ${(r.files || []).length && !r.undone ? `<button class="mini" data-undo="${esc(r.id)}">Undo</button>` : ''}</div>`);
  $('#dlog').innerHTML = (now ? `<div class="item">${esc(now.task)}<small>${esc(now.activity)}…</small></div>` : '')
    + (items.join('') || (now ? '' : '<p style="color:var(--dim)">Nothing yet. Results appear here after a real run.</p>'));
  $$('[data-undo]').forEach(el => el.onclick = async () => { if (await act('undo', { id: el.dataset.undo })) toast('Changes undone'); });
}

/* ---------- console: chat and build ---------- */
function agentRow(r) {
  const b = bee(r.bee), open = opened.has(r.id);
  const label = r.status === 'working' ? r.activity : r.status === 'queued' ? 'Waiting' : r.undone ? 'Undone' : { done: 'Done', failed: 'Failed', stopped: 'Stopped' }[r.status];
  return `<div class="agent ${r.status}"><button data-row="${esc(r.id)}" aria-expanded="${open}"><i></i><b>${esc(b.name)}</b><small>${esc(r.model)}</small><span>${esc(label)} ▾</span></button>${open ? `<div class="more"><small style="color:var(--dim)">Task</small><p>${esc(r.task)}</p>${r.summary ? `<small style="color:var(--dim)">Report</small><p>${esc(r.summary)}</p>` : ''}<div class="files">${filesHtml(r.files)}</div>${(r.denied || []).length ? `<p style="color:#ffb08a">Refused outside its lane: ${esc(r.denied.join(', '))}</p>` : ''}</div>` : ''}</div>`;
}
const SETUP = {
  checking: ['Looking for Claude…', ''],
  missing: ['The bees run on Claude Code, which signs in with your Claude account (Pro, Max or Team).', '<button class="gold" data-setup="install">Install Claude Code</button>'],
  outdated: ['Your Claude Code is out of date.', '<button class="gold" data-setup="update">Update Claude Code</button>'],
  signedout: ['Claude Code is installed. Sign in once with your Claude account.', '<button class="gold" data-setup="signIn">Sign in to Claude</button>'],
};
function feedHtml() {
  if (S.claude.state !== 'ready') {
    const [text, button] = SETUP[S.claude.state];
    return `<div class="empty">${icon('queen')}<p>${esc(S.claude.state === 'checking' ? text : S.claude.detail)}</p><p>${esc(text)}</p>${button}${S.claude.state === 'checking' ? '' : '<br><button class="mini" data-setup="checkClaude" style="margin-top:10px">Check again</button>'}</div>`;
  }
  if (!project()) return `<div class="empty">${icon('queen')}<p>Create a game project on the left, or add a folder you already have.</p></div>`;
  if (mode === 'chat') {
    const chat = (S.chat || []).map(m => `<div class="msg ${m.role === 'you' ? 'you' : m.role === 'queen' ? 'queen' : 'error'}">${md(m.text)}</div>`).join('');
    return (chat || `<div class="empty">${icon('queen')}<p>Ask the Queen anything about ${esc(project().name)} or Roblox. She reads your files but does not change them here.</p></div>`)
      + (chat ? '<button class="mini" data-clear="1" style="align-self:center">Clear chat</button>' : '');
  }
  const missions = (S.missions || []).filter(m => m.project === S.current).slice(-8);
  const solo = runs().filter(r => r.project === S.current && !r.mission).slice(-8);
  const blocks = [
    ...missions.map(m => ({ at: m.started, html: `<div class="msg you">${md(m.brief)}</div><div class="msg queen"><h4>Queen's plan</h4>${md(m.plan)}</div>${runs().filter(r => r.mission === m.id).map(agentRow).join('')}${m.status === 'reviewing' ? '<div class="msg queen">Checking the bees’ work…</div>' : ''}${m.report ? `<div class="msg queen"><h4>Queen's report</h4>${md(m.report)}</div>` : ''}` })),
    ...solo.map(r => ({ at: r.started, html: agentRow(r) })),
  ].sort((a, b) => new Date(a.at) - new Date(b.at)).map(x => x.html);
  if (S.plan && S.plan.project === S.current) {
    blocks.push(`<div class="msg you">${md(S.plan.brief)}</div><div class="msg queen" id="plancard"><h4>Queen's plan</h4>${md(S.plan.summary)}
      ${S.plan.tasks.map(t => `<label class="task"><span><b>${esc(bee(t.bee).name)}</b> <small>wave ${t.wave} · ${esc(bee(t.bee).model)}</small><small>${esc(t.task)}</small></span><input type="checkbox" value="${esc(t.bee)}" ${picked.has(t.bee) ? 'checked' : ''}></label>`).join('')}
      <div class="row"><button class="mini" data-discard="1">Discard</button><button class="gold" data-launch="1">Release the swarm 🐝</button></div></div>`);
  }
  return blocks.join('') || `<div class="empty">${icon('queen')}<p>Describe what to build in ${esc(project().name)}. The Queen shows you the plan before any bee starts.</p></div>`;
}
let feedKey = '';
function paintFeed() {
  const feed = $('#feed'), html = feedHtml();
  if (html !== feedKey) {
    const atEnd = feed.scrollHeight - feed.scrollTop - feed.clientHeight < 60;
    const newPlan = S.plan && !feed.querySelector('#plancard');
    feedKey = html;
    feed.innerHTML = html;
    if (atEnd || newPlan) feed.scrollTop = feed.scrollHeight;
  }
  const busy = S.queen.state !== 'idle' || runs().some(active);
  $('#stop').hidden = !busy;
  $('#queenline').textContent = S.queen.state === 'idle' ? '' : `Queen: ${S.queen.activity}…`;
  $('#sendbtn').disabled = S.claude.state !== 'ready' || !project() || S.queen.state !== 'idle';
}
$('#feed').addEventListener('click', async e => {
  const t = e.target.closest('button');
  if (!t) return;
  if (t.dataset.row) {
    opened.has(t.dataset.row) ? opened.delete(t.dataset.row) : opened.add(t.dataset.row);
    paintFeed();
  } else if (t.dataset.setup) {
    if (await act(t.dataset.setup) && t.dataset.setup !== 'checkClaude') toast('Finish in the PowerShell window, then press Check again.');
  } else if (t.dataset.clear) {
    if (confirm('Clear this chat?')) act('clearChat');
  } else if (t.dataset.discard) {
    act('discardPlan');
  } else if (t.dataset.launch) {
    if (await act('launch', { id: S.plan.id, bees: [...picked] })) Sound.launch();
  }
});
$('#feed').addEventListener('change', e => {
  if (e.target.type === 'checkbox') e.target.checked ? picked.add(e.target.value) : picked.delete(e.target.value);
});
function setMode(next) {
  mode = next;
  $$('#mode button').forEach(el => el.classList.toggle('on', el.dataset.mode === mode));
  $('#text').placeholder = mode === 'chat' ? 'Ask the Queen…' : 'Describe what you want to build…';
  $('#sendbtn').textContent = mode === 'chat' ? 'Send ➜' : 'Plan swarm ➜';
  closeDrawer();
  if (S) paintFeed();
}
$$('#mode button').forEach(el => el.onclick = () => setMode(el.dataset.mode));
setMode('build');
$('#composer').onsubmit = async e => {
  e.preventDefault();
  const text = $('#text').value.trim();
  if (!text || $('#sendbtn').disabled) return;
  if (await act(mode === 'chat' ? 'chat' : 'plan', { text })) {
    $('#text').value = '';
    $('#feed').scrollTop = $('#feed').scrollHeight;
  }
};
$('#text').onkeydown = e => {
  if (e.key === 'Enter' && !e.shiftKey) { e.preventDefault(); $('#composer').requestSubmit(); }
};
$('#stop').onclick = () => act('stop');

/* ---------- flight log and navigation ---------- */
let logKey = '';
function paintLog() {
  const names = new Map((S.projects || []).map(p => [p.id, p.name]));
  const html = runs().slice().reverse().map(r => `<div class="item"><b>${esc(bee(r.bee).name)}</b> · ${esc(r.summary || r.activity)}<div class="files">${filesHtml(r.files)}</div><small>${esc(names.get(r.project) || 'removed project')} · ${esc(clock(r.started))} · ${r.status}${r.undone ? ' · undone' : ''}</small></div>`).join('')
    || '<p style="color:var(--dim)">No flights yet.</p>';
  if (html !== logKey) { logKey = html; $('#loglist').innerHTML = html; }
}
$$('nav button').forEach(el => el.onclick = () => {
  $$('nav button').forEach(x => x.classList.toggle('on', x === el));
  for (const v of ['hive', 'galaxy', 'log']) $(`#v-${v}`).hidden = v !== el.dataset.view;
  if (el.dataset.view === 'galaxy') Galaxy.start();
  if (el.dataset.view === 'hive' && S) paintComb();
});

/* ---------- knowledge galaxy ---------- */
const Galaxy = (() => {
  const cv = $('#galaxy'), g = cv.getContext('2d');
  const COLORS = ['#ffc93c', '#7ff6ff', '#ff7ac6', '#8dff8a', '#b99bff', '#ff9d5c', '#5cb8ff', '#fff3a8', '#ff6b7f', '#5cffd0', '#d6a2ff', '#a8d0ff', '#ffd0a8', '#c8ff5c', '#ffffff'];
  let seed = 7;
  const rnd = () => (seed = (seed * 16807) % 2147483647) / 2147483647;
  const gauss = () => (rnd() + rnd() + rnd() - 1.5) / 1.5;
  const stars = DATA.e.map(([c, t, s, u], i) => {
    const r = 40 + Math.pow(rnd(), 0.75) * 560;
    const a = (c / DATA.c.length) * Math.PI * 2 + r / 150 + gauss() * 0.34;
    return { i, c, t, s, u, x: Math.cos(a) * r + gauss() * 22, z: Math.sin(a) * r + gauss() * 22, y: gauss() * 55 * (1 - r / 900), size: rnd() < 0.03 ? 4.4 : 1.6 + rnd() * 1.6, sx: 0, sy: 0, on: true, k: (t + ' ' + s).toLowerCase() };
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
  async function read(s) {
    active = s;
    Sound.done();
    const r = $('#reader');
    r.hidden = false;
    const draw = text => {
      r.innerHTML = `<button class="x" style="float:right" aria-label="Close">✕</button><span class="chip" style="color:${COLORS[s.c % COLORS.length]}">${esc(DATA.c[s.c])}</span><h2>${esc(s.t)}</h2><p>${esc(text)}</p>${/^https:\/\//.test(s.u) ? `<a href="${esc(s.u)}">Open the source page ↗<br><small>${esc(s.u)}</small></a>` : ''}`;
      r.querySelector('.x').onclick = () => { r.hidden = true; active = null; };
    };
    draw(s.s);
    try {
      const full = await api('entry', { number: s.i });
      if (active === s && full.b) draw(full.b);
    } catch (e) { /* the summary stays */ }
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
