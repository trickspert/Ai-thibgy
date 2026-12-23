# Hive Portal

A honeycomb command portal for Roblox development: one Queen, ten worker bees and a knowledge galaxy.

**Current stage: visual design preview.** No AI agents are connected. Bee activity and improvement history are sample data. The knowledge galaxy contains real entries.

## Run it
- Windows: `dist/HivePortal.exe` (needs the Microsoft Edge WebView2 Runtime; without it the page opens in the default browser). The file is unsigned, so SmartScreen may ask: More info, then Run anyway.
- macOS or Linux: open `dist/HivePortal.html` in a browser.

Code: `1103`. It is a screen lock only, not protection: anyone with the file can read it.

## Build
    npm run build:exe                       # needs Node 18+ and Go; rebuilds the page and the .exe
    npm install && npm run build:knowledge -- <path to Roblox/creator-docs>
    node tools/shot.js <output dir>         # browser UI check, needs Playwright

## Next stage
Connect each bee to its own Claude model with its own file lane, have the Queen plan and review work, and record real improvements.

## Sources and license
Knowledge entries are adapted from [Roblox Creator Docs](https://github.com/Roblox/creator-docs), licensed CC BY 4.0, split, shortened and stripped of markup. `knowledge/field-notes.md` holds additional research with a source on each note.
