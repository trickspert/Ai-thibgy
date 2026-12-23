<!-- Researched 2026-12-23. Each "## " section becomes one star. -->

## DevEx: what a Robux is worth
Official Creator Docs: standard rate $0.0038 per Earned Robux (30,000 minimum = $114). Balances earned before 2025-09-05 10:00 PT cash out at $0.0035. A higher $0.0054 rate applies to eligible developer product, pass, subscription and private server purchases by U.S. players verified 18+. Purchased Robux and stipends are not Earned Robux.
Source: https://create.roblox.com/docs/production/monetization/developer-exchange

## Discovery: what Recommended For You measures
Most important: play-through rate, first play bounce rate (negative), play days per user, playtime per user (capped at 60 minutes a day). Important: intentional co-play days, qualified play sessions, spend days, Robux spent. Ranking only counts users who came organically from Recommended For You, so ads help retrieval but do not buy ranking.
Source: https://create.roblox.com/docs/discovery

## Discovery: the 2026 long-retention shift
Roblox's June 2026 update widened the view from 7 days to 28 days. Build reasons to return on days 8-28 (collections, mastery, seasons, social ties), not only a strong first session. Third-party write-ups disagree about signal weights, so trust the official Discovery page.
Source: https://about.roblox.com/newsroom/2026/06/optimizing-discovery-great-games-reach-millions-players-roblox

## The first 60 seconds
Bounce is measured at under 60 seconds and at 61-180 seconds. Put the player in the core action within 10 seconds, give a first reward before 30 seconds, show the next goal before 60 seconds, and keep loading light. No forced walls of text.
Source: https://create.roblox.com/docs/discovery (bounce windows). The timing targets are Hive Portal design guidance, not Roblox rules.

## Core loop checklist
Act, earn, upgrade, unlock, show off. Each loop should take under 2 minutes early and grow longer later. Every screen should answer: what do I do now, what do I get, what is next.
Source: Hive Portal design guidance.

## Lessons from the 2025-2026 mega hits
Third-party analyses of Grow a Garden and Steal a Brainrot point to simple cheap systems, offline progress timers, other players as content, short sessions and daily return hooks. A meme-driven spike faded much faster than a replayable loop. Figures from fan trackers are estimates.
Sources: https://rolearn.dev/insights/grow-a-garden-ccu-record-analysis/ and https://rolearn.dev/case-studies/brainrot-game-meme-culture-25m-ccu/

## Chart snapshot, late December 2026
Trackers placed Anime Pixel Legends, Steal An Egg, Blox Fruits, Brookhaven RP, RIVALS, Adopt Me! and Murder Mystery 2 near the top. Rankings move daily; check Roblox Charts before making a decision.
Sources: https://bloxism.com/charts and https://geeiq.com/top-roblox-games

## Publishing to younger audiences
2026 age-based accounts: Roblox Kids (5-8) sees Minimal or Mild games, Roblox Select (9-15) up to Moderate. Reaching them adds creator requirements such as ID verification, two-step verification and a subscription or publishing fee. Details changed during 2026; verify on the Developer Forum before launch.
Sources: https://about.roblox.com/newsroom/2026/06/age-based-roblox-kids-and-select-accounts-now-globally-available and https://devforum.roblox.com/t/alternate-publishing-requirements-for-roblox-kids-and-select/4630944

## Paid random items
Anything bought with Robux (or currency bought with Robux) that gives a random result must show every outcome and its odds before purchase, including paid shop refreshes. Some regions restrict them entirely; check PolicyService per player.
Source: https://create.roblox.com/docs/production/monetization/paid-random-items

## Monetization mix
Passes for permanent perks, developer products for repeatable purchases, subscriptions for recurring value, private servers for groups. Sell speed, cosmetics and convenience before power. Grant developer products only inside ProcessReceipt, idempotently, and save the receipt before returning PurchaseGranted.
Source: https://create.roblox.com/docs/production/monetization

## Server authority rules
The client is untrusted. Validate type, range, rate, ownership and distance for every RemoteEvent argument on the server. Never let the client state prices, damage, rewards or inventory.
Source: https://create.roblox.com/docs/scripting/security

## Player data safety
Use UpdateAsync, retry with backoff, keep a session lock, save on PlayerRemoving and BindToClose, version the schema, and never overwrite data that failed to load.
Source: https://create.roblox.com/docs/cloud-services/data-stores
