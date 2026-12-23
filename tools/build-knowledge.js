'use strict';
// Usage: node tools/build-knowledge.js <path-to-Roblox/creator-docs>
const fs = require('fs');
const path = require('path');
const zlib = require('zlib');
const { execFileSync } = require('child_process');
const yaml = require('js-yaml');

const docsRoot = process.argv[2];
if (!docsRoot) { console.error('usage: node tools/build-knowledge.js <creator-docs dir>'); process.exit(1); }
const base = path.join(docsRoot, 'content/en-us');
const SITE = 'https://create.roblox.com/docs/';
const MAX_BODY = 2600;

function walk(dir, out = []) {
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, e.name);
    if (e.isDirectory()) walk(p, out);
    else out.push(p);
  }
  return out;
}

// Removes markup outside code fences only, so Luau samples stay intact.
function clean(text) {
  return String(text || '').split(/(```[\s\S]*?```)/).map((part, i) => i % 2 ? part : part
    .replace(/<img[^>]*>|<video[\s\S]*?<\/video>|<figure[\s\S]*?<\/figure>/g, '')
    .replace(/!\[[^\]]*\]\([^)]*\)/g, '')
    .replace(/<\/?[A-Za-z][^>]*>/g, ' ')
    .replace(/\{\/\*[\s\S]*?\*\/\}/g, '')
    .replace(/`(?:Class|Datatype|Enum|Library|Global)\.([^`|]+)(?:\|([^`]+))?`/g, (_, a, b) => '`' + (b || a) + '`')
    .replace(/\[([^\]]+)\]\((?!https?:)[^)]*\)/g, '$1')
    .replace(/[ \t]+/g, ' ')
  ).join('').replace(/\n\s*\n\s*\n+/g, '\n\n').trim();
}
const clip = (s, n) => s.length > n ? s.slice(0, n).replace(/\s+\S*$/, '') + ' …' : s;
const firstPara = s => clip((s.split(/\n\s*\n/).find(p => p.trim() && !/^[#`|>\-*]/.test(p.trim())) || s).replace(/\s+/g, ' ').trim(), 420);

const GUIDE_CATEGORY = [
  [/^production\/monetization|^marketplace|^creator-rewards|^affiliates|^creator-programs/, 'Monetization'],
  [/^production\/(analytics|promotion|ad-placements|experiments)|^discovery|^production\/recommendation|^production\/roblox-user/, 'Discovery & Analytics'],
  [/^production\/(game-design|localization)|^tutorials|^get-started|^onboarding|^education/, 'Design & Tutorials'],
  [/^production|^safety|^ip-licensing|^chat|^projects|^matchmaking/, 'Publishing & Safety'],
  [/^scripting|^luau|^players|^input/, 'Scripting'],
  [/^cloud/, 'Cloud & Data'],
  [/^(art|environment|parts|workspace|avatar|characters|effects|assets)/, 'Art & Worlds'],
  [/^(ui)/, 'UI'],
  [/^(animation|audio|sound|videos)/, 'Animation & Audio'],
  [/^(performance|physics)/, 'Performance & Physics'],
];
const categoryFor = rel => (GUIDE_CATEGORY.find(([re]) => re.test(rel)) || [null, 'Studio & Tools'])[1];

const entries = [];
function add(category, title, body, url) {
  body = clean(body);
  if (body.length < 60) return;
  entries.push({ c: category, t: clip(title.trim(), 110), s: firstPara(body), b: clip(body, MAX_BODY), u: url });
}

// Guides: one star per "##" / "###" section.
for (const file of walk(base)) {
  if (!file.endsWith('.md')) continue;
  const rel = path.relative(base, file).replace(/\\/g, '/');
  if (rel.startsWith('reference/') || rel.startsWith('includes/')) continue;
  let text = fs.readFileSync(file, 'utf8');
  let title = path.basename(rel, '.md').replace(/-/g, ' ');
  const front = text.match(/^---\n([\s\S]*?)\n---\n/);
  if (front) {
    title = (yaml.load(front[1]) || {}).title || title;
    text = text.slice(front[0].length);
  }
  const url = SITE + rel.replace(/(\/index)?\.md$/, '');
  const sections = [{ head: '', lines: [] }];
  let fenced = false;
  for (const line of text.split('\n')) {
    if (/^\s*```/.test(line)) fenced = !fenced;
    const h = !fenced && line.match(/^#{2,3}\s+(.*)/);
    if (h) sections.push({ head: h[1], lines: [] });
    else sections[sections.length - 1].lines.push(line);
  }
  for (const s of sections) {
    add(categoryFor(rel), s.head ? `${title}: ${clean(s.head)}` : title, s.lines.join('\n'), url);
  }
}

// API reference: one star per type, plus one per documented method, event and callback.
const KIND = { classes: 'Engine API', datatypes: 'Data Types & Libraries', libraries: 'Data Types & Libraries', globals: 'Data Types & Libraries', enums: 'Enums' };
for (const [folder, category] of Object.entries(KIND)) {
  const dir = path.join(base, 'reference/engine', folder);
  for (const file of walk(dir)) {
    if (!file.endsWith('.yaml')) continue;
    const doc = yaml.load(fs.readFileSync(file, 'utf8'));
    if (!doc || !doc.name) continue;
    const url = `${SITE}reference/engine/${folder}/${doc.name}`;
    const members = [];
    for (const key of ['properties', 'methods', 'events', 'callbacks', 'functions', 'items', 'constructors']) {
      for (const m of doc[key] || []) {
        const summary = clean(m.summary || m.description || '');
        members.push(`- ${m.name}: ${clip(summary.split('\n')[0] || '(no summary)', 110)}`);
        const full = clean([m.summary, m.description].filter(Boolean).join('\n\n'));
        if (folder === 'classes' && key !== 'properties' && full.length > 120) {
          const params = (m.parameters || []).map(p => `${p.name}: ${p.type}`).join(', ');
          const returns = (m.returns || []).map(r => r.type).join(', ');
          add(category, m.name, `${key.slice(0, -1)} ${m.name}(${params})${returns ? ` -> ${returns}` : ''}\n\n${full}`, `${url}#${String(m.name).split(/[.:]/).pop()}`);
        }
      }
    }
    add(category, doc.name, [doc.summary, doc.description, members.length ? `Members:\n${members.join('\n')}` : ''].filter(Boolean).join('\n\n'), url);
  }
}

// Field notes researched for Hive Portal.
const notes = fs.readFileSync(path.join(__dirname, '../knowledge/field-notes.md'), 'utf8');
for (const block of notes.split(/^## /m).slice(1)) {
  const [head, ...rest] = block.split('\n');
  const body = rest.join('\n').trim();
  const url = (body.match(/https?:\/\/[^\s)]+/) || [''])[0];
  entries.push({ c: 'Field Notes', t: head.trim(), s: firstPara(body), b: body, u: url });
}

const commit = execFileSync('git', ['-C', docsRoot, 'log', '-1', '--format=%H %cs']).toString().trim().split(' ');
const out = {
  meta: {
    source: 'https://github.com/Roblox/creator-docs', commit: commit[0], commitDate: commit[1],
    license: 'Roblox Creator Docs content is licensed CC BY 4.0. Entries are split, shortened and stripped of markup.',
  },
  entries,
};
const target = path.join(__dirname, '../knowledge/roblox-knowledge.json.gz');
fs.writeFileSync(target, zlib.gzipSync(JSON.stringify(out), { level: 9 }));
const counts = {};
for (const e of entries) counts[e.c] = (counts[e.c] || 0) + 1;
console.log(entries.length, 'stars', counts, (fs.statSync(target).size / 1e6).toFixed(2), 'MB');
