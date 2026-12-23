package hive

// Bee is one worker: its job, default model and the only paths it may write.
type Bee struct {
	ID    string   `json:"id"`
	Name  string   `json:"name"`
	Role  string   `json:"role"`
	About string   `json:"about"`
	Model string   `json:"model"`
	Lanes []string `json:"lanes"`
}

// Bees lists the ten workers in honeycomb order. Lanes never overlap, which is
// what lets several of them work on one project at the same time.
var Bees = []Bee{
	{"atlas", "Atlas", "Architect", "Plans the game structure and the shared modules the other bees build on.", "sonnet", []string{"src/shared/**", "docs/design/**"}},
	{"nova", "Nova", "Gameplay", "Core mechanics and the game loop in Luau.", "sonnet", []string{"src/server/gameplay/**", "src/client/gameplay/**"}},
	{"vault", "Vault", "Data & Saves", "DataStores, session locks and player profiles.", "sonnet", []string{"src/server/data/**"}},
	{"pixel", "Pixel", "UI / UX", "Menus, HUD and mobile layout.", "haiku", []string{"src/client/ui/**"}},
	{"terra", "Terra", "World Builder", "Maps, islands, spawning and streaming.", "haiku", []string{"src/server/world/**"}},
	{"motion", "Motion", "Animation & VFX", "Tweens, particles and camera feel.", "haiku", []string{"src/client/fx/**"}},
	{"echo", "Echo", "Sound", "Music, sound effects and audio mixing.", "haiku", []string{"src/client/audio/**"}},
	{"coin", "Coin", "Monetization", "Passes, developer products and receipts.", "haiku", []string{"src/server/monetization/**"}},
	{"pulse", "Pulse", "Retention & Analytics", "Daily rewards, events and funnels.", "haiku", []string{"src/server/liveops/**"}},
	{"aegis", "Aegis", "Security & QA", "Anti-exploit checks and code review reports.", "sonnet", []string{"src/server/security/**", "docs/qa/**"}},
}

func beeByID(id string) (Bee, bool) {
	for _, b := range Bees {
		if b.ID == id {
			return b, true
		}
	}
	return Bee{}, false
}

var models = map[string]bool{"haiku": true, "sonnet": true, "opus": true}
