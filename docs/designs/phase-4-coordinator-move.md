# Design: phase 4 - moving the coordinator to an always-on host

Status: proposal, 2026-12-08. Not implemented. Covers the open backlog item
"Phase 4: move coordinator to an always-on host after a stability gate;
Tailscale binding with LocalAPI WhoIs, more nodes, HID idle test before guest
nodes". The item stays blocked until a candidate host passes the stability
gate defined here; this document makes the gate, the binding and the cutover
concrete so that the work can start the day the gate passes.

Spec references: section 4 decision 4, section 11, section 12, section 16,
the amendment "2026-09-30 - phase 1a backlog fixes" item 1 (loopback only) and
the amendment "2026-10-01 - a headless Linux server as a node".

## 1. What exists today

- `internal/config/load.go:114` (`listen`) refuses any bind address that is
  not `localhost` or a loopback IP. The comment states the reason: tokens
  travel in plaintext.
- `internal/auth/authenticate.go` resolves a bearer token to a principal
  (`producer`, `node` or `admin`) by SHA-256 digest from `principals.json`.
  There is no second factor and no notion of the caller's network identity.
- `internal/coordinator/server.go` serves plain HTTP on one listener.
- A node may set `coordinator_url` (`internal/config/node_policy.go`), which
  the Linux server node uses through an SSH reverse forward to a privileged
  loopback port.
- The store is two SQLite files in one state directory (`internal/store`),
  one connection string, WAL, `synchronous=FULL`. `worker backup` copies the
  metadata file only.
- The launchd templates are user LaunchAgents; there is no systemd unit in
  the repository.

## 2. Goals and non-goals

Goals:

1. The coordinator runs on a host that does not sleep, log out or reboot with
   the owner's workstation, without weakening any boundary in AGENTS.md.
2. Nodes and producers on other machines reach it over an authenticated,
   encrypted network path, with the caller's machine identity checked in
   addition to its token.
3. The move loses no queued or leased job (spec section 12 recovery
   objective) and can be rolled back in minutes.

Non-goals: high availability, a second coordinator, a different database,
public internet exposure, changes to the job contract.

## 3. The stability gate

The spec says "after it has run without a memory panic for an agreed period"
and the 2026-10-11 decision asks for "recorded uptime, load and recovery
evidence". Proposed concrete gate, to be confirmed by the owner (decision D1):

| Evidence | Threshold | How it is recorded |
| --- | --- | --- |
| Continuous uptime | 30 days without an unplanned reboot or kernel panic | boot time sampled daily into the instance log |
| Memory | no OOM kill of any service; available memory never below 15% | the node's existing `min_free_pct` sampler, reported through `worker nodes` |
| Load | one-minute load below the node's `max_load` at least 95% of samples | the Linux sampler already measures this |
| Disk | state volume below 80%, fsync latency p99 under 50 ms | one probe script in the instance, not the engine |
| Recovery | one planned reboot: every service returns without manual steps within 5 minutes | a dated entry in the instance log |
| Restore drill | `worker backup` output restored on the candidate, `worker status` reads it, `payload_lost` reconciliation runs | dated entry |

The evidence lives in the private instance, never in this repository. The
engine change the gate needs is none: the Linux node already reports load and
memory. If the candidate host is the one that already runs a node, its node
history is the evidence for rows 2 and 3.

## 4. Network binding

### 4.1 Options

| Option | Encryption | Machine identity | New code | Verdict |
| --- | --- | --- | --- | --- |
| A. Keep loopback, SSH forwards per node (today's server node) | SSH | SSH key of the tunnel | none | Works for 1-2 nodes; each guest needs an account and a forward; rejected as the long-term shape, kept as fallback |
| B. Bind the Tailscale address, check LocalAPI WhoIs | WireGuard | tailnet node identity | listener check, WhoIs client, config | The spec's choice (section 11) |
| C. `tsnet` embedded server | WireGuard | same | large dependency in the binary | Rejected: a second network stack inside the coordinator, harder to reason about |
| D. TLS with client certificates | TLS | certificate | CA handling, rotation | Rejected: more key material to store and rotate than B |

Recommendation: B, with A kept for the existing server node until it is
re-enrolled.

### 4.2 Configuration

```json
{
  "listen": "127.0.0.1:8765",
  "tailnet": {
    "listen": "100.64.0.10:8765",
    "local_api_socket": "/var/run/tailscale/tailscaled.sock",
    "nodes": {"<worker node or producer name>": "<tailnet node stable id>"}
  }
}
```

- `listen` keeps its loopback rule unchanged, and stays the address local
  callers and the CLI use.
- `tailnet.listen` is optional. Load refuses it unless the address is inside
  `100.64.0.0/10` or the tailnet IPv6 ULA range, so a typo cannot open a LAN
  or public bind. Wildcards stay refused.
- `tailnet.nodes` maps a principal name to the stable node id it must call
  from. The address in the example is a documentation placeholder.

### 4.3 Request check

For a request that arrived on the tailnet listener, before `auth.Authenticate`
result is accepted:

1. Call LocalAPI `whois?addr=<remote ip:port>` over the Unix socket, with a
   2 s timeout. Cache a positive answer per remote address for 60 s.
2. Refuse with `403 unknown_peer` when WhoIs fails, times out or returns a
   node id not listed. Fail closed: an unreachable `tailscaled` means no
   remote caller is served. Loopback callers are unaffected.
3. Refuse with `403 peer_mismatch` when the token's principal name is not the
   one mapped to that node id. A stolen token is then useless from any other
   machine of the tailnet.
4. Tagged or shared-in nodes are refused unless listed by stable id.

The check is one new package (`internal/tailnet`: a WhoIs client and a peer
check) and one wrapper in `internal/api/handler.go`. It adds no field to an
error beyond the fixed codes above.

### 4.4 What it does not solve

- WhoIs identifies a machine, not a user on it. On a guest laptop any local
  account can reach the tailnet address; the node token on that laptop must
  stay in a file only the enrolling account can read.
- Tokens still travel inside WireGuard in clear HTTP. That is acceptable
  because the tailnet listener only accepts tailnet source addresses, and it
  is why binding anything else stays refused.

## 5. Process supervision on the new host

- macOS always-on host: a LaunchDaemon under a dedicated user (spec section
  12), with `UserName`, the same `KeepAlive` and `ThrottleInterval`, and an
  explicit `ExitTimeOut` longer than the coordinator's 5 s shutdown grace.
- Linux host: a systemd unit template `worker-serve.service` beside the
  launchd templates: `Restart=always`, `RestartSec=60`, `TimeoutStopSec=20`,
  `User=`, `StateDirectory=` with mode 0700, `After=tailscaled.service`,
  `ProtectSystem=strict`, `NoNewPrivileges=yes`.
- The serve process must start after `tailscaled`; when `tailnet.listen`
  cannot bind at start, serve binds loopback only, logs the fixed code
  `tailnet_unavailable` and retries the tailnet bind every 30 s, so a late
  tailnet does not put the service into a restart loop.

## 6. Cutover

The store is a pair of SQLite files, so the move is a file copy while the
coordinator is stopped. Steps, all instance operations:

1. Freeze: stop producers' submit loops or let them retry (they treat a down
   coordinator as "not yet", spec section 10).
2. Drain: stop the node, task and remote loops with SIGTERM. Each hands its
   running attempt back as `node_shutdown`, uncharged.
3. Stop the coordinator. Confirm with `worker status` failing to connect.
4. Checkpoint and copy the whole state directory (metadata, payloads,
   `principals.json`, both WAL sidecars if any remain) over SSH, preserving
   0600/0700 modes. Verify with `PRAGMA integrity_check` on both files and a
   row count of `jobs` on each side.
5. Start the coordinator on the new host, loopback only. Run `worker status`.
6. Enable `tailnet.listen`, enroll one node, watch one job lease and complete.
7. Point the remaining nodes and producers at the new URL.
8. Keep the old state directory untouched for 7 days, then delete it.

Rollback at any step up to 7: stop the new coordinator, start the old one on
the untouched old state. Jobs submitted to the new host in between are lost
to the old one; producers resubmit by idempotency key, so the window should
be kept short and step 7 is the point of no easy return.

The payload file leaves the owner's workstation in step 4. That is a privacy
decision, not an engineering one (decision D2): the alternative is to drain
sensitive queues to empty before the move so that only metadata and
non-sensitive payloads travel.

## 7. More nodes and the guest gate

- A `server` node on the coordinator host is already supported by the Linux
  sampler; it only needs an enforced `memory_budget_gb`.
- A `guest` node needs, before enrollment (spec section 16): the host-level
  test for HID idle under fast user switching and screen lock. Test matrix:
  console user active; second user active through fast user switching while
  the enrolling user is in the background; screen locked; display asleep;
  remote session only. Pass criterion: `idle_s` reported by the node never
  exceeds the true idle time of whichever user is at the console. The test is
  a marked manual test with a recorded result, not CI.
- Guests receive `public` jobs only by default (spec section 8); no engine
  change.

## 8. Risks

| Risk | Mitigation |
| --- | --- |
| `tailscaled` down makes every remote node idle | Fail closed is intended; `status` on loopback still works and reports `tailnet_unavailable` |
| Clock skew between hosts | Leases and expiry use the coordinator's clock only; nodes send no timestamps that gate state. Verify before cutover (see the review of 2026-12-08) |
| SQLite on a network or copy-on-write volume | State directory must be a local filesystem; check `fsync` latency in the gate |
| The always-on host is shared with other services | The dedicated user and 0700 state directory; payload content of sensitive classes at rest on that host is decision D2 |
| Longer network path makes the 30 s socket timeout and the lease TTL tighter | Measure heartbeat round trip over the tailnet during step 6 |

## 9. Tests

- Unit: `listen` accepts tailnet ranges only for `tailnet.listen`; WhoIs
  client against a fake Unix socket (unknown peer, mismatch, timeout, cache
  expiry); handler refuses before reading a body.
- Scenario: a token presented from a peer mapped to another principal is
  refused and nothing is written.
- Manual: the cutover rehearsal on a copy of the state directory.

## 10. Decisions the owner must make

- D1. The stability gate thresholds in section 3, and which host is the
  candidate.
- D2. Whether sensitive payloads may rest on the always-on host, or whether
  sensitive queues are drained before the move and their class restricted to
  nodes that never store on that host.
- D3. LaunchDaemon with a dedicated user, or keep the logged-in-session
  dependency (spec section 12 allows both).
- D4. Whether the existing SSH-forward node is re-enrolled over the tailnet
  or keeps its forward.

## 11. Work breakdown once unblocked

1. Spec amendment: tailnet listener, peer check, fixed error codes.
2. `internal/config`: `tailnet` block and its validation.
3. `internal/tailnet`: WhoIs client, peer check.
4. `internal/api` and `internal/coordinator`: second listener, wrapper, late
   bind retry.
5. Supervision templates (LaunchDaemon, systemd).
6. Cutover rehearsal, then cutover.
7. Guest idle test, then the first guest enrollment.
