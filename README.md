# Hive Portal

A Windows app for Roblox development: one Queen and ten worker bees that run on your Claude account, plus a galaxy of Roblox knowledge.

## Start
1. Run `dist/HivePortal.exe`. Code: `1103`. The file is unsigned, so SmartScreen may ask: More info, then Run anyway.
2. If the right panel asks, press **Install Claude Code**, then **Sign in to Claude**, then **Check again**. This needs a Pro, Max or Team plan. It is separate from the Claude desktop app's own sign-in.
3. Press **Put icon on my desktop**.
4. Create a game, or add a folder you already have.

## Use
- **Build:** describe what you want. The Queen proposes a plan; untick any bee you don't want, then release the swarm.
- **Chat:** ask the Queen about your game or Roblox. She reads files and does not change them.
- **Click a bee:** choose its model, give it a task, see what it changed, undo it.
- **Lock:** a locked project cannot be written to.
- **Open in Studio:** builds a place file from the project's scripts and opens it. It adds a baseplate and spawn. It does not contain or change the models in a place you already built. To sync scripts into an existing place, use [Rojo](https://rojo.space).

## How bees are kept in their lane
Each bee is a separate headless Claude Code process with only Read, Write, Edit, Glob and Grep, run in `--restricted` mode (no shell, confined to the project folder). In projects created by the portal it may only write its own folders. In an imported folder it may write any file there, so bees run one at a time. Undo works per run.

## Usage
Each bee, plan, chat and review spends your Claude plan's usage. Six bees default to Haiku and four to Sonnet. Fewer bees at once, or turning off the Queen's review, spends less. API keys in your environment are ignored on purpose.

## Where things live
Projects: `Documents\HivePortal Projects`. App data: `%LOCALAPPDATA%\HivePortal`. The code is a screen lock, not protection of those files.

## Build and test
    npm run build:exe                               # Node 18+ and Go
    cd desktop && go test ./internal/...
    node tools/e2e.js <url> <dir>                   # with cmd/devserver running; needs Playwright
    npm install && npm run build:knowledge -- <Roblox/creator-docs>

`.github/workflows/windows.yml` runs the tests and drives the real `.exe` on Windows.

## Sources
Knowledge entries are adapted from [Roblox Creator Docs](https://github.com/Roblox/creator-docs), CC BY 4.0, split, shortened and stripped of markup. Research notes with their sources are in `knowledge/field-notes.md`.
