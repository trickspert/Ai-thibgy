'use strict';
// Builds what the app embeds: desktop/portal.html (CSS, JS and the star list inlined)
// and a copy of the full knowledge archive.
const fs = require('fs');
const path = require('path');
const zlib = require('zlib');
const root = path.join(__dirname, '..');
const read = f => fs.readFileSync(path.join(root, f), 'utf8');

const know = JSON.parse(zlib.gunzipSync(fs.readFileSync(path.join(root, 'knowledge/roblox-knowledge.json.gz'))));
const cats = [...new Set(know.entries.map(e => e.c))];
const data = { c: cats, e: know.entries.map(e => [cats.indexOf(e.c), e.t, e.s, e.u]) };
// "<" is escaped so no entry can close the script tag.
const inline = `window.KNOWLEDGE=${JSON.stringify(data).replace(/</g, '\\u003c')};`;

const html = read('design/portal.html')
  .replace('/*CSS*/', () => read('design/portal.css'))
  .replace('/*DATA*/', () => inline)
  .replace('/*JS*/', () => read('design/portal.js'));
fs.mkdirSync(path.join(root, 'desktop'), { recursive: true });
fs.writeFileSync(path.join(root, 'desktop/portal.html'), html);
fs.copyFileSync(path.join(root, 'knowledge/roblox-knowledge.json.gz'), path.join(root, 'desktop/knowledge.json.gz'));
console.log('stars', data.e.length, 'size', (html.length / 1e6).toFixed(2), 'MB');
