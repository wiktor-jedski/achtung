# Achtung, der Klon implementation plan

Done means a push can deliver a playable match at `achtung.jedski.pl`.

A push starts a release. The owner approves deployment in `infra-vps`.

[Requirements](../requirements.md) · [Architecture](../architecture.md)

## Work in parallel

```mermaid
flowchart LR
    P1[P1 Contracts] --> P2[P2 Parallel builds]
    P2 --> P3[P3 Playable match]
    P1 --> P4[P4 Release path]
    P3 --> P6[P6 Live acceptance]
    P4 --> P6
    P5[P5 Owner only] -->|Access and approvals| P4
    P5 -->|Release approval| P6
```

Start P5 setup immediately. Phase numbers do not impose a serial schedule.

Give each agent one write area. Share interfaces, not mutable workspaces.

Run independent tasks together as soon as their dependencies pass.

Keep tests with each change. Isolate clocks, data, ports and browser sessions.

## P1 — Contracts and development loop

Sources: ARCH-001, ARCH-003 to ARCH-005, ARCH-007 and ARCH-009.

Agree on the smallest interface needed to join a room and steer one snake.

- Define units, ticks, input order, snapshots, deltas and rejection events.
- Give one owner the shared schema, generation rules and contract fixtures.
- In parallel, prepare the Go and browser builds and isolated test runners.

Exit criteria:

- Go and TypeScript decode each other's messages from the same schema.
- A clean checkout generates bindings and starts the browser and server.
- Two independent test runs can share a machine without shared state.

## P2 — Parallel builds

Sources: REQ-001 to REQ-033 and ARCH-001 to ARCH-006.

Each row is an independent work area, not a task or sequence number.

| Area | Owns | Exit evidence |
| --- | --- | --- |
| Movement | Steering, gaps, paths | Seeded travel and gap checks pass |
| Contact | Swept geometry, hit order | Tied hits and fast crossings pass |
| Effects | Placement, targets, timers | Replay covers all 20 variants |
| Rooms | Roster, host, phases | Timed recovery and scoring pass |
| Transport | Sessions, sockets, limits | Invalid commands cannot change play |
| State delivery | Queues, snapshots, deltas | A stalled viewer recovers |
| Lobby | Join, QR, roles, settings | Two devices join the same room |
| Controls | Key binding, touch zones | Independent inputs reach the server |
| Arena | WebGL, palette, scores | Replay meets display and color checks |
| Prediction | Local and remote poses | Delayed updates reconcile correctly |

Start each area against its P1 interface. Use real peers as they become ready.

Exit criteria: every row passes its checks through its production interface.

## P3 — Playable match

Sources: REQ-001 to REQ-033, REQ-037 to REQ-038 and ARCH-009.

Integrate a two-player round as soon as its inputs and state path work.

Do not wait for unrelated P2 areas to start integration.

Exit criteria:

- Two Chromium sessions join, steer, score, finish and start a rematch.
- A keyboard, phone controller, remote player and viewer share a match.
- A reconnect, host loss, late join and pause preserve the agreed game state.
- Integration tests cover match rules, settings and all P2 exit evidence.
- The production image serves the embedded client and WebSocket endpoint.
- The frontend passes the cold-load limit. Save a repeatable device replay.

## P4 — Release path

Sources: REQ-034 to REQ-036, ARCH-007 to ARCH-009 and the `infra-vps` runbook.

Run app CI, infrastructure and monitoring work alongside gameplay development.

Keep deployment definitions in `infra-vps`. Do not deploy from game CI.

First release order:

1. Register the repository and image in the shared release tooling first.
2. Pin the updated image, pull and promote actions in this repository.
3. Test, build and scan the game image. Publish only trusted master builds.
4. Verify a private pull by digest. Let the bot propose the first image pin.
5. After pin approval, merge the workload and routing changes separately.

The bot must create `apps/achtung/images/kustomization.yaml` first.

An app directory without its approved image component fails validation.

Prepare these changes in parallel before activating the workload:

- App CI: build one image, scan with Trivy and fail closed on errors.
- Platform: Kustomize, sealed pull access, K3s workload and Argo CD app.
- Edge: Caddy, public route checks and private health and metrics paths.
- Operations: Prometheus, Grafana, release checks and recovery instructions.

Exit criteria:

- A failed build cannot publish. A pull request cannot use release secrets.
- A master push produces a verified digest and a digest-only bot PR.
- Infrastructure checks pass. Argo CD runs the approved image on K3s.
- Public HTTPS and WSS work. Metrics and probes stay private.

## P5 — Owner only

Only the project owner performs these actions. Agents prepare changes only.

Start setup in parallel with P1. Return for approvals as P4 and P6 progress.

### Before the first release

- Point `achtung.jedski.pl` at the VPS. Route `www.achtung.jedski.pl` too.
- Verify public DNS and Caddy access on ports 80 and 443 for both names.
- Bootstrap `ghcr.io/wiktor-jedski/achtung` privately before CI publishes.
- Confirm anonymous pulls fail. Never deploy the bootstrap image.
- Grant trusted master builds package write access and separate read access.
- Supply the release App client ID and private key to protected CI only.
- Limit the App to `infra-vps` contents and pull requests. No bypass rights.
- Approve the release tooling change before the first bot proposal.

### After the first digest PR

- Check the source run, digest and validation results. Merge the bot PR.
- Seal the read-only GHCR pull credential for the `achtung` namespace.
- Approve the workload, Caddy and monitoring changes after validation.
- Reserve a maintenance window, an external load generator and test devices.

### For each subsequent deployment

- Check that the release is current and the digest matches its source run.
- Confirm no match needs to continue. Deployment terminates active rooms.
- Merge the checked digest PR. Do not edit image pins or run a manual sync.

Exit criteria: DNS resolves, private pulls work and the owner approves rollout.

## P6 — Live acceptance

Sources: REQ-001 to REQ-038 and ARCH-001 to ARCH-009.

Prove the normal release path with a fresh game change after first setup.

1. Push to `master` in this repository. Follow the run to its digest PR.
2. After P5 approval, verify Argo CD sync and the running image digest.
3. Open `https://achtung.jedski.pl` in independent Chromium browsers.
4. Create a room. Join from another network by link and by phone QR code.
5. Use a phone to steer on a shared display. Include a remote player.
6. Play to a winner, check matching scores on all devices and start a rematch.
7. In the reserved window, run the VPS load and physical device checks.

Exit criteria:

- A push and one approval deploy the new digest without manual server work.
- Multiple people finish a live match with consistent results over HTTPS/WSS.
- Private monitoring reports the match. The reference checks pass.
- Record the source commit, CI run, digest, PR and test results for review.

If rollout fails, stop promotion. Use a reviewed release of known-good code.
