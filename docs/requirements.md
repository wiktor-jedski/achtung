# Achtung, der Klon! — Requirements

Use the [glossary](../CONTEXT.md) for game terms and player roles.

| IDs | Subject |
| --- | --- |
| 001–009 | Rooms and membership |
| 010–012 | Controls and settings |
| 013–024 | Game rules |
| 025–029 | Display and access |
| 030–038 | Operation and performance |

## REQ-001 — Room access

**Statement:** The game shall let guests create and join rooms without accounts.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | E2E: code, link and QR admit guests to the same room. |

- Create a room in one step. Do not offer a choice of controls.
- No password or directory. Use a unique random code from `[a-hj-np-z2-9]{6}`.
- Accept either case. Show lowercase codes in the room, links and QR codes.
- The link and QR code use `https://achtung.jedski.pl/r/{code}`.

## REQ-002 — Room capacity

**Statement:** The room shall admit mixed devices within these limits.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Integration: reject the ninth device and ninth player. |

| Resource | Limit |
| --- | --- |
| Players | 8 per room, including up to 8 on one keyboard |
| Computer players | Up to 7 of the 8 players. No device required. |
| Touch players | 1 per phone or tablet |
| Devices | 8 per room |
| Rooms | 5 at once per server |

- Use keyboard controls on computers and touch controls on phones and tablets.
- Do not admit spectators.

## REQ-003 — Player identity

**Statement:** The room shall keep player identities distinct within the room.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | E2E: reject duplicate names and colors across devices. |

- Start with no players. Select **+** to add a player before assigning keys.
- Use 1–16 characters. Ignore case for uniqueness.
- Default to Player N or Computer N. Mark computers in the lobby and scores.
- Save the name on Enter or when the field loses focus.
- Assign a free color. Save a selection immediately. Keep it through play.
- Select **×** to remove a player.

## REQ-004 — Host control

**Statement:** The room shall restrict room management to its current host.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | E2E: only the new host can manage after a transfer. |

- The creator hosts. Any participant can leave.
- Host actions: configure, start, pause, restart, remove, transfer and close.
- Only the host can add or edit computer players in the lobby.
- Computer players stay in the room when the host changes.
- A round restart preserves scores. A match reset clears them.

## REQ-005 — Match start

**Statement:** The room shall enforce the start conditions for each match.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | E2E: block missing keys; no confirmation on rematch. |

- Only the host can start. Require two or more players ready to play.
- Count computer players, but require at least one connected human player.
- All keyboard players need both keys. Touch and computer players need no keys.
- No confirmation is needed, even after settings changes or for a rematch.

## REQ-006 — Next-round entry

**Statement:** WHEN a round starts, the room shall admit eligible players.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | E2E: late entry adds a player without resetting rival scores. |

| Condition | Result |
| --- | --- |
| Setup completed during play | Stay in setup. Enter the next round at zero. |
| Incomplete controls | Do not count the player or enter them in a round |
| Fewer than 2 ready players or no human ready | Finish and score, then wait |
| Enough players ready again | Resume automatically; keep scores |

## REQ-007 — Reconnection

**Statement:** WHEN a link drops, the room shall reserve its session for 30 s.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Clock test: recover at 29 s but reject the token at 30 s. |

- Restore all local slots, scores, live controls and retained host rights.
- No revival. Explicit exit or closure ends the session at once.
- At host expiry, transfer rights to the longest-connected device.
- Do not restore transferred rights.

## REQ-008 — Disconnected players

**Statement:** The room shall keep absent players eligible this round.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Replay: a timed-out survivor can still win the match. |

- On loss, continue straight under normal rules. Do not pause.
- Spawn during the reconnection window if the next round can start.
- After expiry, release the slot, score and color before the next round.

## REQ-009 — Room expiry

**Statement:** WHEN an idle deadline passes, the server shall close the room.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Clock test: each state expires only at its listed deadline. |

| State | Deadline |
| --- | --- |
| Empty | 5 minutes |
| Lobby, pause, waiting or standings | 15 minutes idle; warn 1 minute before |
| Active play | None |

- Only deliberate participant actions reset inactivity. Ignore heartbeats.

## REQ-010 — Keyboard setup

**Statement:** The lobby shall let each player bind two physical steering keys.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | E2E: rebind one pair without changing another player’s keys. |

- Start key capture on addition. Register left, then right.
- Select a key field to change it. Mark missing or conflicting keys.
- Reject reused keys on the same device. Escape cancels capture.
- Accept letters, numbers, arrows, modifiers and punctuation across layouts.

## REQ-011 — Touch controls

**Statement:** The app shall provide landscape steering on phones and tablets.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Touch: hold, slide, dual touch and release beside the arena. |

- Use the side areas beside the arena.
- Ring each pressed arrow in the player color. Keep the side areas unlit.
- Block scroll, zoom and selection.
- Prompt for rotation in portrait. Keep setup usable in either orientation.

## REQ-012 — Match settings

**Statement:** The server shall accept only legal pre-match settings.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Test: accept endpoints; reject off-step and infeasible rules. |

- Basic: target 1–100 (10), lead 1–10 (1), pickups and per-effect switches.
- Use whole points. Enable all effects by default. Allow reset to defaults.
- Use inclusive bounds. Steps start at Min. Settings stay fixed during play.

| Rule | Min | Default | Max | Step |
| --- | --- | --- | --- | --- |
| Crossing time (s) | 4 | 8 | 20 | 1 |
| Turn rate (degrees/s) | 90 | 180 | 360 | 15 |
| Diameter (% of width) | 0.5 | 1 | 2 | 0.25 |
| Gap width | 1 | 2 | 5 | 0.5 |
| Gap interval | 10 | 30 | 100 | 5 |
| Warm-up (s) | 1 | 3 | 10 | 1 |
| First spawn delay (s) | 0 | 3 | 15 | 1 |
| Spawn interval (s) | 1 | 3 | 15 | 1 |
| Pickup limit | 1 | 5 | 20 | 1 |
| Pickup lifetime (s) | 5 | 15 | 60 | 5 |
| Each timed effect (s) | 1 | REQ-019 | 30 | 1 |
| Larger or faster (factor) | 1.25 | 1.5 | 3 | 0.25 |
| Smaller or slower (factor) | 0.25 | 0.5 | 0.75 | 0.25 |
| More gaps (factor) | 1.5 | 2 | 5 | 0.5 |

- Each effect has its own setting. Gap units are normal head diameters.
- Require shortest gap interval > gap width + largest enabled trail width.

## REQ-013 — Warm-up

**Statement:** WHEN a round starts, the engine shall protect all snakes.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Replay: crossing heads and edges survive until separation. |

- Start at random positions and headings. Allow normal steering and motion.
- Wrap edges. Disable deaths, trails and pickups. Show a central countdown.
- Show the score below each white head in its player color.
- At activation, exempt only existing head pairs and edge overlaps until clear.

## REQ-014 — Movement

**Statement:** The engine shall move each live head continuously without a grid.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Replay: default crossing takes 8 s and a full turn takes 2 s. |

- Hold left to turn counterclockwise or right to turn clockwise without inertia.
- Both or neither means straight. Speed changes leave the turn rate fixed.
- Prefer held input. Otherwise keep only the latest short tap for one tick.
- Computer players steer to avoid hazards. Apply the same rules to all snakes.

## REQ-015 — Trail geometry

**Statement:** The engine shall space clear gaps by distance along each path.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Replay: speed and size preserve gap width and spacing. |

- Randomize the first offset per snake. Measure between successive gap starts.
- Exclude rounded caps from gaps. Each segment retains its width at creation.
- Use the current head diameter for new segments. Keep dead players’ trails.

## REQ-016 — Lethal contact

**Statement:** WHEN a hazard hits a vulnerable head, the snake shall die.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Replay: own and rival paths kill; gaps and necks do not. |

- Hazards: closed edges, solid trails and other vulnerable heads.
- Ignore the attached neck. Head collisions kill all unprotected participants.
- A head may pass through an invulnerable snake without harm.
- On growth or protection expiry, test existing overlaps immediately.

## REQ-017 — Impact order

**Statement:** The engine shall resolve contacts in time-of-impact order.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Replay: 0.1 ms ties; 0.11 ms separates two impacts. |

- Group hits within 0.1 ms of the earliest. Apply pickups before deaths.
- Recompute affected contacts. Resolve tied deaths together, not by player ID.

## REQ-018 — Pickup spawning

**Statement:** The engine shall place pickups on the configured schedule.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Seeded replay: skip full or blocked spawns; expire old items. |

- Start the delay after warm-up. Try up to 50 random positions per spawn.
- In normal diameters: clear edges by 5, trails by 2, heads and pickups by 10.
- Enclosed positions are valid. Pickup diameter is four normal diameters.
- Skip a spawn if all attempts fail or the board is full.

## REQ-019 — Effect selection

**Statement:** The engine shall draw enabled effects by the weights below.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Test: check weighted ranges and all 20 legal variants. |

- Draw by weight from enabled effects. Then select a target uniformly.
- P = personal, O = opponents, G = global. Duration is independent of target.

| Effect | Weight | Targets | Default duration |
| --- | --- | --- | --- |
| Larger | 12 | P, O, G | 8 s |
| Smaller | 12 | P, O, G | 8 s |
| Reversed controls | 8 | O, G | 5 s |
| Invulnerability | 8 | P | 5 s |
| Open borders | 10 | G | 10 s |
| Faster | 14 | P, O, G | 8 s |
| Slower | 14 | P, O, G | 8 s |
| More gaps | 14 | P, O, G | 8 s |
| Clear trails | 8 | G | Instant |

## REQ-020 — Collection

**Statement:** The engine shall share a pickup among tied first collectors.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Replay: tied heads share one item; trails collect nothing. |

- Use the visible circle. Apply P to collectors, O to all other living players.
- Apply G once to the whole arena. Remove the pickup once.

## REQ-021 — Active effects

**Statement:** The engine shall apply each effect by the rules below.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Replay: repeat, oppose and expire effects in both orders. |

| Effect | Result |
| --- | --- |
| Size or speed | Multiply the base value; opposites cancel while both run |
| Reverse | Swap left and right |
| Invulnerability | No trail; pass heads and trails safely; wrap; collect |
| Open borders | All heads wrap to the opposite edge |
| More gaps | Divide the gap interval by the strength |
| Clear trails | Erase all trails now; no revival; new trails continue |

- Repeat effects refresh one timer. Opposites retain independent timers.
- When one ends, the other applies again. All effects end with the round.

## REQ-022 — Round result

**Statement:** The room shall settle each round once without a time limit.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Replay: a later death keeps the point; draws score zero. |

- Award one point to the sole survivor. Simultaneous final deaths mean a draw.
- Show the result and countdown for 3 s. Keep collisions, pickups and play live.
- Then clear round state for the next warm-up unless waiting or finished.

## REQ-023 — Match victory

**Statement:** The room shall require both target score and lead for victory.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Replay: target 10, lead 2 allows 10–8 but not 10–9. |

- Compare with second place. Do not cap overtime scores.
- After result play, show final standings on every device. Do not restart.
- Keep the room and roster for a rematch or a host return to the lobby.

## REQ-024 — Pause

**Statement:** WHILE paused, the room shall stop all gameplay clocks.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Clock test: motion and timers stop through the 3 s countdown. |

- Allow pause during and between rounds. Show Paused on every device.
- Clear old input. Allow new holds during countdown. Session clocks continue.

## REQ-025 — Arena display

**Statement:** The app shall center the full square on each arena display.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Visual: resize without cropping or changing arena shape. |

- Use a black field, thin white closed edges and solid player-colored trails.
- Use the same geometry for all player counts. Keep gaps and open edges clear.
- Render white disk heads without outlines or symbols. No glow or shake.
- Use circular pickups with white outlines and symbols.
- Use teal for personal, vermilion for opponents and blue for global.
- Show time as shrinking rings in target colors. Add new rings outside old ones.
- Keep both rings during cancellation. Rings have no hit area or effect labels.

## REQ-026 — Scoreboard

**Statement:** The app shall show standings according to the device and play.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | E2E: desktop stays centered; only eligible taps toggle. |

- Desktop: place scores on the right. Show name, color, points and win rules.
- Show the round number. Dim eliminated players. Sort only between rounds.
- Mobile: hide scores in play. Eliminated players can tap the arena for scores.
- Replace the arena with scores until the next tap or warm-up.

## REQ-027 — Accessible colors

**Statement:** The palette shall meet the contrast and recognition checks below.

| Attribute | Value |
| --- | --- |
| Type | Quality (Accessibility) |
| Status | Active |
| Verification | Visual and ratio tests: all rows pass without a special mode. |

| Check | Pass condition |
| --- | --- |
| Player colors | Distinguish all eight in each view |
| Pickup targets | Distinguish all three in each view |
| Trails on black and symbols on fills | At least 3:1 |
| Text against its background | At least 4.5:1 |

- Inspect normal vision and simulated protanopia and deuteranopia.
- Use sky blue, orange, teal, yellow, blue, vermilion, pink and lavender.

## REQ-028 — Presentation

**Statement:** The app shall deliver a silent, self-hosted English interface.

| Attribute | Value |
| --- | --- |
| Type | Constraint |
| Status | Active |
| Verification | Browser: local assets and notices only; no audio. |

- Use the title **Achtung, der Klon!** Create original art and symbols.
- Show a local demo on the home screen. Snakes turn, leave gaps and collide.
- Show a still frame if the browser requests reduced motion.
- Offer **How to play** on the home screen and in the lobby.
- Show the Self, Others and All colors and a short label for each pickup icon.
- Use an eraser for Clear all trails in the arena and the guide.
- Only Lucide UI icons and unmodified Inter fonts are third-party artwork.
- Serve their notices, including Feather, at `/licenses`. Generate QR locally.

## REQ-029 — Browser support

**Statement:** The app shall support Chromium desktop and mobile browsers.

| Attribute | Value |
| --- | --- |
| Type | Quality (Compatibility) |
| Status | Active |
| Verification | E2E: both finish a match. Report missing WebGL 2 at entry. |

- Use feature detection, not browser names. Other engines are best effort.
- Require modules, binary WebSockets, Pointer Events and sessionStorage.
- Require WebGL 2 on every device and touch input on phones and tablets.
- Name any missing required capability.

## REQ-030 — Game authority

**Statement:** The server shall decide outcomes on fixed 120 Hz steps.

| Attribute | Value |
| --- | --- |
| Type | Constraint |
| Status | Active |
| Verification | Replay: same rules, seed and tick inputs give equal events. |

- Process input before movement. Run up to four overdue steps per pass.
- Discard and report excess time. Advance timers only on executed ticks.
- Clients cannot assign positions, scores, pickups or eliminations.

## REQ-031 — Motion feedback

**Statement:** The app shall predict movement without predicting outcomes.

| Attribute | Value |
| --- | --- |
| Type | Behavior |
| Status | Active |
| Verification | Trace: steer before reply; remote motion stops at 50 ms. |

- Send steering changes immediately. Extrapolate remote heads for at most 50 ms.
- Ease small corrections and snap large ones. Confirm trails and deaths first.
- Target p95 below 25 ms locally and below 75 ms on another device.
- The latter assumes stable VPS round trips below 30 ms on both devices.

## REQ-032 — State delivery

**Statement:** The server shall update arena views at 60 Hz during play.

| Attribute | Value |
| --- | --- |
| Type | Quality (Reliability) |
| Status | Active |
| Verification | Load: one player recovers without stalling other devices. |

- Send arena updates only to devices with a player in the current round.
- Include eliminated players. Exclude devices that wait for their first round.
- Send a snapshot at entry or recovery. Then send only new trail segments.
- Replace stale queued updates with a snapshot. Disconnect if recovery fails.

## REQ-033 — Traffic controls

**Statement:** The server shall enforce the following default traffic limits.

| Attribute | Value |
| --- | --- |
| Type | Quality (Security) |
| Status | Active |
| Verification | Load: accept limits; reject excess and malformed traffic. |

| Operation | Scope | Limit |
| --- | --- | --- |
| Room creation | IP | 5 per 10 minutes |
| Failed joins | IP | 20 per minute |
| Open WebSockets | IP | 32 at once |
| Steering changes | Device | 120 per second |
| Lobby actions | Device | 10 per second |
| Inbound message | Message | 4 KiB |

- Allow environment overrides. Disconnect repeated offenders.

## REQ-034 — Deployment

**Statement:** The game shall run on the VPS as one disposable instance.

| Attribute | Value |
| --- | --- |
| Type | Constraint |
| Status | Active |
| Verification | Rollout: verified image serves HTTPS; old sessions fail. |

- Only development and tests support local hosting. Keep state in memory.
- No database or persistent volumes. Require approval before each deployment.
- Notify clients on shutdown, end matches and offer reload after recovery.

## REQ-035 — Operations

**Statement:** The game shall expose operational data only to operators.

| Attribute | Value |
| --- | --- |
| Type | Quality (Security) |
| Status | Active |
| Verification | Probe: internal scrapes work; public metrics and health fail. |

- Supply a Grafana dashboard and structured JSON logs.
- Never log session tokens, player names or full room codes.

## REQ-036 — Server performance

**Statement:** The VPS shall meet the simulation and memory targets below.

| Attribute | Value |
| --- | --- |
| Type | Quality (Performance) |
| Status | Active |
| Verification | Load: per-room p99 tick <2 ms; container peak <256 MiB. |

| Condition | Value |
| --- | --- |
| Environment | Production image on the VPS under K3s |
| Participants | 5 rooms with 8 players each |
| Connections | 40, one per player |
| Simulation and broadcast | 120 Hz and 60 Hz |
| Inputs | 4 changes per player per second |
| Rules | Defaults, pickups enabled, automatic rematches |
| Repeatability | Fixed seeds and deterministic input scripts |
| Timing | 30 s pre-run, then 10 minutes of measurement |
| Record | CPU model, memory, resource limits and usage |
| Observe | Tick costs, missed deadlines and traffic rates |

- Use a separate load generator during maintenance, outside regular CI.
- Never force draws or remove live trails to meet the memory target.

## REQ-037 — Rendering performance

**Statement:** The game shall meet these physical device frame rates.

| Attribute | Value |
| --- | --- |
| Type | Quality (Performance) |
| Status | Active |
| Verification | Replay: count frames over 60 s on each reference device. |

| Device | Reference setup | Minimum |
| --- | --- | --- |
| Desktop | Chromium, 1920 × 1080, ≥120 Hz | 120 FPS |
| Phone | Android Chrome, landscape, native, ≥60 Hz | 60 FPS |

- Replay eight snakes, accumulated trails and concurrent effects.
- Record hardware and software versions. Do not certify emulators.

## REQ-038 — Frontend transfer

**Statement:** The compressed initial frontend shall be smaller than 500 KiB.

| Attribute | Value |
| --- | --- |
| Type | Quality (Performance) |
| Status | Active |
| Verification | Browser: cold-load asset transfer totals less than 500 KiB. |
