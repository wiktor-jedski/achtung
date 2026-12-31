# Achtung, der Klon! — Architecture

A Go process owns all matches. Browsers send controls and render the arena.

The [requirements](requirements.md) define game rules and acceptance checks.

```mermaid
flowchart LR
    View[Keyboard or touch] <-->|WSS| Edge[Caddy]
    Edge <--> Socket[Device protocol]
    Socket --> Room[Room owner]
    Room <-->|Steps and events| Game[Game engine]
    Room --> Queue[Send queues]
    Queue --> Socket
```

## ARCH-001 — Browser and controls

| Attribute | Value |
| --- | --- |
| Type | Module |
| Status | Active |
| Requirements | REQ-001–REQ-006, REQ-010–REQ-012, REQ-014 |
| More | REQ-023–REQ-024, REQ-026–REQ-029, REQ-031 |
| Dependencies | ARCH-002, ARCH-003 |

**Responsibility:** Translate device actions into player commands.

**Contract:** Use Svelte 5, TypeScript and plain CSS for the lobby and controls.

- Bind input to local player slots, not to the device as a single player.
- Map physical keys and touch zones to the same pair of steering states.
- Send changes immediately. Clear holds on blur, cancellation and pause.
- Select keyboard or touch from browser metadata. Do not offer a role menu.
- Add a slot before key capture. Send edits only for the fields that change.

**Check:** two keyboard players and a phone steer independently in one room.

## ARCH-002 — Arena view

| Attribute | Value |
| --- | --- |
| Type | Module |
| Status | Active |
| Requirements | REQ-013, REQ-015, REQ-021, REQ-025, REQ-027–REQ-029 |
| More | REQ-031, REQ-037 |
| Dependencies | ARCH-006 |

**Responsibility:** Draw confirmed geometry and responsive motion.

**Contract:** Accept the confirmed arena, current poses and active timers.

- Use WebGL 2 with requestAnimationFrame outside Svelte's reactive updates.
- Fit the square without changing world coordinates. Retain confirmed trails.
- Rebuild trails on snapshot replacement. Draw heads and rings separately.
- Keep presentation out of hit tests. Use visual feedback only.

**Check:** resize during play and compare with a reconnected player.

## ARCH-003 — Device protocol

| Attribute | Value |
| --- | --- |
| Type | Interface |
| Status | Active |
| Requirements | REQ-001, REQ-007, REQ-032–REQ-034 |
| Dependencies | None |

**Responsibility:** Carry commands and state between peers.

**Contract:** Use binary WebSockets at `/ws` with shared Protobuf definitions.

- One device session can own several player slots. Its token is not a room code.
- Issue a secure random token. Keep it in sessionStorage and server memory.
- Send it on recovery, never in URLs. Revoke on exit, expiry or room closure.
- Requests cover join, recovery, player setup, steering and host commands.
- Replies carry acceptance or rejection, room state and ordered game updates.
- Validate size, rate, session and role before mutation. Reject invalid frames.
- Use the client IP from the trusted proxy. Allow environment limit overrides.

**Check:** one device cannot steer another slot or reuse an expired token.

## ARCH-004 — Room owner

| Attribute | Value |
| --- | --- |
| Type | Module |
| Status | Active |
| Requirements | REQ-001–REQ-009, REQ-012, REQ-022–REQ-024, REQ-030 |
| More | REQ-034, REQ-036 |
| Dependencies | ARCH-003, ARCH-005, ARCH-006 |

**Responsibility:** Serialize changes to a room and its match.

**Contract:** Accept commands, connection events and ticks in one Go goroutine.

- Allocate unique lowercase codes. Accept either case for entry and recovery.
- Limit admission and retire closed rooms.
- Only the room owner changes its roster, host, scores and game state.
- Check controls at match start. Admit late players only after setup.
- The room owns computer players. They need no device or connection.
- Publish rule limits from one server definition. Validate and freeze at start.
- Apply held input or the latest tap before each step. Never wait for a socket.
- Run at most four overdue steps. Report unused time, then drop it.
- Use real time for reconnection, expiry and the resume countdown.
- Settle each outcome once. Keep current-round eligibility after token expiry.

**Check:** a late death cannot revoke the point or duplicate the result.

## ARCH-005 — Deterministic engine

| Attribute | Value |
| --- | --- |
| Type | Module |
| Status | Active |
| Requirements | REQ-008, REQ-012–REQ-022, REQ-024, REQ-030, REQ-036 |
| Dependencies | None |

**Responsibility:** Resolve a round from rules, seed and input.

**Contract:** Start with entrants and a seed. One step advances 1/120 s of play.

- Return ordered events and confirmed geometry. Do not read clocks or sockets.
- Choose computer turns from the current arena. Use normal steering and hits.
- Index trails by spatial hash. Sweep head disks along paths for exact contact.
- Group contacts by time of impact. Apply pickups before tied eliminations.
- Keep segment widths, gap offsets and overlap exemptions in round state.
- Compact geometry only if hits stay identical. Release cleared geometry.

**Check:** replay a seeded tie with a pickup and compare events across runs.

## ARCH-006 — State delivery and prediction

| Attribute | Value |
| --- | --- |
| Type | Collaboration |
| Status | Active |
| Requirements | REQ-031–REQ-032 |
| Dependencies | ARCH-003 |

**Responsibility:** Keep views current without blocking play.

**Participants:** Room owner, per-device sender, browser predictor and renderer.

**Runtime:** Supply a snapshot on admission, then deltas every second tick.

- Identify the round, tick and last accepted input. Ignore stale deltas.
- Snapshot: phase, scores, poses, trails, effects, pickups and timers.
- Use bounded send queues. Replace stale deltas with a current snapshot.
- Send arena updates only to devices with a player in the current round.
- Disconnect if recovery fails.
- Reapply pending local input to confirmed poses. Limit remote projection.
- Never predict permanent changes.

**Check:** stall one player, recover and compare with the other players.

## ARCH-007 — Build and promotion

| Attribute | Value |
| --- | --- |
| Type | Collaboration |
| Status | Active |
| Requirements | REQ-028, REQ-034, REQ-038 |
| Dependencies | ARCH-003, GitHub Actions, GHCR |

**Responsibility:** Deliver a verified image for manual approval.

**Participants:** Game CI, private GHCR, the release bot, infra-vps and Argo CD.

**Runtime:** Generate Go and TypeScript bindings from the same `.proto` files.

- Vite builds local assets. Embed them in Go with the third-party notices.
- Test, build one multi-stage image and scan with Trivy. Stop on failure.
- Use `ghcr.io/wiktor-jedski/achtung` as the game image.
- Publish to private GHCR and verify a fresh pull by SHA-256 digest.
- Register achtung in infra-vps and use its image, pull and promote actions.
- The bot updates only `apps/achtung/images/kustomization.yaml` by PR.
- After validation and manual merge into master, Argo CD syncs Kustomize.

**Check:** the running digest matches the pin approved in the infrastructure PR.

## ARCH-008 — VPS and operations

| Attribute | Value |
| --- | --- |
| Type | Deployment |
| Status | Active |
| Requirements | REQ-033–REQ-036 |
| Dependencies | ARCH-004, ARCH-007, K3s, Caddy |

**Responsibility:** Run one in-memory game process on K3s.

**Placement:** One replica in namespace `achtung`. Use a ClusterIP Service.

- Caddy serves `https://achtung.jedski.pl`, redirects `www` and proxies `/ws`.

**Runtime constraints:** non-root, read-only root, no volumes for game state.

- Use a ConfigMap, CPU and memory requests, a memory limit and no CPU limit.
- Configure readiness and liveness probes. Keep probes and `/metrics` private.
- Recreate on deployment. Notify devices, close sockets and prompt reload.
- Use Go log/slog and the Go Prometheus client. Keep Grafana in infra-vps.
- Monitor rooms, players, rounds, RTT, traffic, errors and memory.
- Track CPU, GC, tick cost, missed deadlines and lost simulation time.

**Check:** a rollout removes old rooms without exposing internal endpoints.

## ARCH-009 — Verification

| Attribute | Value |
| --- | --- |
| Type | Mechanism |
| Status | Active |
| Requirements | REQ-027, REQ-029, REQ-031, REQ-036–REQ-038 |
| Dependencies | ARCH-003, ARCH-005, ARCH-008 |

**Responsibility:** Verify behavior at the production interfaces.

**Behavior:** Use Go integration tests with seeded games and controlled clocks.

- Run Playwright in separate Chromium desktop and mobile contexts only.
- Keep isolated unit tests out of the repository. Test the public interfaces.

**Quality:** use REQ-036 to REQ-038 for load, display and download benchmarks.

- Use real devices for rendering. Run the server benchmark separately from CI.
- Use Make for development. Vite proxies WebSockets to Go with live reload.
- Allow phone tests over LAN. No local Kubernetes or Compose is necessary.

| Target | Task |
| --- | --- |
| `make dev` | Run Go and Vite with live updates |
| `make run` | Run the production container locally |
| `make build` | Build the embedded executable |
| `make test` | Run integration tests |
| `make e2e` | Run Playwright |
| `make lint` | Run static checks |
| `make bench` | Run performance benchmarks |
| `make generate` | Generate Protobuf bindings |
| `make image` | Build the container image |

## Requirement coverage

| Requirement | Subject | Architecture |
| --- | --- | --- |
| REQ-001 | Room access | ARCH-001, ARCH-003, ARCH-004 |
| REQ-002 | Room capacity | ARCH-001, ARCH-004 |
| REQ-003 | Player identity | ARCH-001, ARCH-004 |
| REQ-004 | Host control | ARCH-001, ARCH-004 |
| REQ-005 | Match start | ARCH-001, ARCH-004 |
| REQ-006 | Next-round entry | ARCH-001, ARCH-004 |
| REQ-007 | Reconnection | ARCH-003, ARCH-004 |
| REQ-008 | Disconnected players | ARCH-004, ARCH-005 |
| REQ-009 | Room expiry | ARCH-004 |
| REQ-010 | Keyboard setup | ARCH-001 |
| REQ-011 | Touch controls | ARCH-001 |
| REQ-012 | Match settings | ARCH-001, ARCH-004, ARCH-005 |
| REQ-013 | Warm-up | ARCH-002, ARCH-005 |
| REQ-014 | Movement | ARCH-001, ARCH-005 |
| REQ-015 | Trail geometry | ARCH-002, ARCH-005 |
| REQ-016 | Lethal contact | ARCH-005 |
| REQ-017 | Impact order | ARCH-005 |
| REQ-018 | Pickup spawning | ARCH-005 |
| REQ-019 | Effect selection | ARCH-005 |
| REQ-020 | Collection | ARCH-005 |
| REQ-021 | Active effects | ARCH-002, ARCH-005 |
| REQ-022 | Round result | ARCH-004, ARCH-005 |
| REQ-023 | Match victory | ARCH-001, ARCH-004 |
| REQ-024 | Pause | ARCH-001, ARCH-004, ARCH-005 |
| REQ-025 | Arena display | ARCH-002 |
| REQ-026 | Scoreboard | ARCH-001 |
| REQ-027 | Accessible colors | ARCH-001, ARCH-002, ARCH-009 |
| REQ-028 | Presentation | ARCH-001, ARCH-002, ARCH-007 |
| REQ-029 | Browser support | ARCH-001, ARCH-002, ARCH-009 |
| REQ-030 | Game authority | ARCH-004, ARCH-005 |
| REQ-031 | Motion feedback | ARCH-001, ARCH-002, ARCH-006, ARCH-009 |
| REQ-032 | State delivery | ARCH-003, ARCH-006 |
| REQ-033 | Traffic controls | ARCH-003, ARCH-008 |
| REQ-034 | Deployment | ARCH-003, ARCH-004, ARCH-007, ARCH-008 |
| REQ-035 | Operations | ARCH-008 |
| REQ-036 | Server performance | ARCH-004, ARCH-005, ARCH-008, ARCH-009 |
| REQ-037 | Rendering performance | ARCH-002, ARCH-009 |
| REQ-038 | Frontend transfer | ARCH-007, ARCH-009 |
