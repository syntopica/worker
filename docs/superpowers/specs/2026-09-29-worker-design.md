# worker - design

Status: approved design, revised after an adversarial review. Date: 2026-09-29.

## 1. Purpose

`worker` is a background processor for heavy AI work. It runs that work on the
owner's own machines while they are idle, and only then on free or
quota-limited providers, under per-job privacy rules. Producers submit jobs
through one stable contract and collect results without knowing where a job
ran.

It replaces the uncoordinated pattern where every project runs its own loop
against the same GPU and the same model: idle checks copied between projects,
drip loops, codex and agy batch passes, and direct Ollama callers that force
model reloads on each other. It is a job processor, not an assistant, and it is
meant to be reusable by any project, not only the ones that motivated it.

This repository is public and holds the engine only. Everything
instance-specific lives in the private data instance, located the same way as
the other Syntopica engines (`SYNTOPICA_DATA`, or the enclosing
`syntopica.config.json` with `syntopica.local.json` taking precedence). That
covers machines, addresses, tokens, provider allowlists, privacy policy, queue
definitions, the database and the logs.

## 2. Workloads that motivated it

These are the reference producers. The engine must not hard-code any of them.

| Producer | Work | Today |
| --- | --- | --- |
| Vexa enrichment | Mail classification, JSON output, one message per call | Ollama `qwen3.6:35b` with `num_ctx` 40960. Runs whenever mail arrives. Serialized inside Vexa by resource `ai:hosted`. |
| Vexa translation | A large backlog of already-extracted texts, sent in batches of 40, with a check that digit sequences match the source | Same model. Tens of seconds per warm batch. Runs only after 5 min idle, on AC power. |
| Atrium synthesis drip | A large episode backlog | Lanes are cursor, agy and local Ollama, the local lane idle-only. Quotas are read through CodexBar. Has a wall cooldown and a stall guard. |
| Atrium refresh | ONNX embeddings | CPU, in-process, hourly. |
| brain and clips | Bulk reading, screening and classification | `codex exec`, and agy/Gemini with schema output. Sensitive pages must never reach cloud runners. |
| Others | Periodic classification loops, transcription, scrapers with LLM triage | Various CLIs, cron or launchd. |

Measured constraint: Ollama reloads a loaded model whenever the normalized
runner options of a request differ from the loaded runner, and also when
adapters, projectors, the context-shift setting or runner health change. With
a 22 GB model a reload costs tens of seconds and kills in-flight requests.

## 3. Reference hardware

The engine reads machines from instance configuration; the actual fleet is
documented in the private instance. The design has to cover:

- a large-memory workstation that is the only machine able to fit the large
  model, and that sleeps, moves and runs on battery;
- small-memory always-on machines that already host other services;
- machines used by other people, which can only offer spare time as guests.

## 4. Decisions

1. **One engine owns all AI job execution.** Assistant and session control stay
   in other projects.
2. **Two job kinds.**
   - `inference` is a portable model call: messages, an optional JSON schema,
     and model requirements. Any compatible executor can run it.
   - `task` runs an authorized runner (codex, agy, cursor-agent) over an
     authorized input set, on a machine that holds that runner's credentials.
3. **A custom coordinator.**
   - It is Python with uv, over SQLite in WAL mode, and exposes an HTTP API.
   - There is one pull-based node per machine.
   - Rejected alternatives:
     - Postgres with a queue library. Idle gating, model affinity, cost routing
       and quotas are custom anyway.
     - Temporal or Hatchet. Heavy, and a foreign programming model.
4. **The coordinator's home follows the fleet.**
   - In phase 1, coordinator and node both run on the workstation, bound to
     loopback. That is where the only capable node and the producers are, so a
     remote control plane would add failure modes without adding capacity.
   - It moves to the always-on server once more nodes join and that host has
     shown it is stable (section 12). The contract does not change.
5. **Idle-only by default.**
   - A queue may declare `run_when: active_ok`, with a concurrency of 1, for
     low-volume, latency-sensitive work such as new-mail enrichment.
6. **At-least-once execution and delivery, made safe by fencing and by
   producer-side deduplication.** Exactly-once delivery is not claimed.

## 5. Components

```
producers -- HTTP/JSON (loopback in phase 1, Tailscale later), per-producer token
    |
    v
coordinator -- SQLite WAL (in the private instance)
    - API: submit / get / list / wait / cancel / ack
    - scheduler: grants a lease with an attempt id and a fencing generation
    - policy: authorization, privacy, budgets (read from instance config)
    - ledger: measured usage per attempt
    ^
    | pull lease / heartbeat / complete (fenced)
node (one per machine, user LaunchAgent)
    - host state: HID idle, power source, memory pressure
    - executors: ollama | openrouter | runner (task) | local-cpu
    - sole Ollama client on its machine for the managed models
CLI: status | nodes | queue | jobs | job | cancel | retry | submit | costs
```

- The coordinator executes nothing. It stores, authorizes, schedules and
  accounts.
- The node is the only managed caller of Ollama on its machine.
  - Reload-sensitive runner options are pinned per model in instance
    configuration: `num_ctx`, `num_batch`, `OLLAMA_NUM_PARALLEL`,
    `OLLAMA_MAX_LOADED_MODELS` and the keep-alive.
  - Per-request sampling options (temperature, format) pass through.
  - Exclusivity is a cooperative convention between enrolled applications, not
    OS-level isolation. Local Ollama has no authentication. The node reports
    any unexpected loaded runner it sees in `/api/ps` and any reload it
    observes, so a violation is visible rather than silent.
- Ollama's cloud forwarding is disabled on every node that runs local-only
  classes.
- Documented exception: Vexa's interactive ask path stays a direct caller. It
  uses the same pinned options, and its volume is negligible. It is listed in
  instance configuration so the node knows the exception exists.

## 6. Job contract v1

`POST /v1/jobs`

```json
{
  "contract": 1,
  "kind": "inference",
  "queue": "vexa.translate",
  "idempotency_key": "tr:<batch-id>",
  "priority": 50,
  "privacy": "mail",
  "deadline": null,
  "max_attempts": 3,
  "requirements": {
    "capability": "chat.json",
    "models": ["qwen3.6:35b"],
    "min_context": 32000
  },
  "input": {"messages": [], "schema": {}, "options": {"temperature": 0}}
}
```

A `task` input carries:

```json
{
  "runner": "codex",
  "profile": "<authorized profile>",
  "inputs": ["<manifest entries>"],
  "prompt": "...",
  "output_schema": {},
  "sandbox": "read-only"
}
```

The coordinator resolves `profile` against instance policy (section 8). A
producer never names a repository path or a credential directly.

**Identity.** The producer is derived from the token, never from the body. A
token is scoped to its queues.

**Idempotency.**
- `idempotency_key` is unique per producer and queue for the retention window.
- A resubmission with the same key and the same payload hash returns the
  existing job. The same key with a different payload is rejected with `409`.

**Lifecycle.**

```
queued -> leased -> running -> succeeded | failed | expired | cancelled
running -> draining -> queued              (preempted; see section 7)
queued  -> split_requested -> superseded   (producer replaced it with children)
running -> needs_reconciliation -> reconciled | failed   (task outcome unknown)
succeeded -> unacked_expired               (sensitive payload deleted, section 9)
```

- `parked` is not a state. It is a scheduling flag on a `queued` job
  (section 7), so a parked job still counts toward its producer's outstanding
  limit.
- Terminal states: `succeeded` (once acknowledged), `failed`, `expired`,
  `cancelled`, `superseded`, `reconciled` and `unacked_expired`. Everything
  else counts toward the outstanding limit.
- `split_requested`, `needs_reconciliation` and `unacked_expired` are
  delivered through the same results feed as outputs, as **control results**:
  `{"result_id", "job_id", "control": "<state>", "detail": {...}}`. They are
  acknowledged like any other result.
- **Splitting.**
  1. The producer receives `split_requested` and submits the child jobs.
  2. Each child carries `parent_id` and the deterministic key
     `<parent key>/<index>/<count>`, so a producer that crashes mid-split
     resubmits the same children idempotently.
  3. The coordinator moves the parent to `superseded` once the first child
     arrives, and rejects further children whose `count` differs from the
     first.
  4. Children of a `split_requested` or `superseded` parent are admitted
     outside the producer's outstanding limit, up to `count`, which is capped
     at `max_split` (default 8). Splitting at capacity therefore never gets a
     `429`, and the bound becomes the limit times `max_split` in the worst
     case.
  5. A producer that does not support splitting acknowledges the control
     result with `"decline"`. The job stays `queued` and parked (section 7).
- **Reconciliation.** `needs_reconciliation` is resolved by the operator or by
  the producer through `POST /v1/jobs/{id}/reconcile` with `reconciled` or
  `failed`. It is never retried automatically.

- Each lease mints an `attempt_id` and increments the job's fencing
  `generation`.
- Heartbeat, completion and cancellation acknowledgements must carry both. The
  coordinator rejects any that carry a stale generation, so an attempt whose
  lease expired during a partition cannot overwrite a later attempt's result.
- Attempts that fail count against `max_attempts`. Preemptions are counted
  separately and bounded (section 7).

**Results.**
- `GET /v1/jobs/{id}` returns one job.
- `GET /v1/results?queue=&after=<cursor>&limit=` lists results ordered by
  completion sequence, not submission order, with long-poll `wait<=30`.
- A result carries:
  - `result_id`;
  - `output`, validated against `schema` when one was given;
  - `executor`: node, provider and model;
  - `usage`: tokens, wall seconds, and cost in $.
- The producer records `result_id` in the same local transaction as its domain
  writes, and only then calls `POST /v1/jobs/{id}/ack`. A duplicate delivery is
  recognised by `result_id` and dropped.
- Domain validation stays in the producer. Vexa's digit check is an example: a
  rejected answer is the producer's decision, and it resubmits under a new key
  if it wants a retry.

**Bounds.**
- Maximum request and result size, configurable, with a default of 1 MiB. A
  larger request is rejected with `413`.
- Maximum outstanding jobs per producer. When it is reached, submit returns
  `429` with `Retry-After`.
- Listings are paginated.

**Versioning.** `contract` changes only on a breaking change. New optional
fields do not bump it. The repository ships a Python client and a minimal
Rust client crate, and both are tested against shared JSON fixtures.

## 7. Scheduling

**Host state.**
- The node samples:
  - every 2 s while executing;
  - every 30 s at rest.
- Signals:
  - HID idle time from `IOHIDSystem`;
  - power source from `pmset -g ps`;
  - memory pressure from the documented pressure notification.
- A failed read counts as busy.
- The node takes work when all of these hold:
  - idle time is at least the node's threshold (default 5 min);
  - the machine is on AC power;
  - memory pressure is normal and has stayed normal for the recovery window;
  - the job's incremental memory fits the node's budget.
- Idle is measured for the whole machine, whichever user is at the console.
  Guest nodes rely on this.

**Incremental memory.**
- A job for a model that is already resident needs only its KV and execution
  headroom.
- A cold load needs:
  - the weights;
  - KV cache for `num_ctx` times `OLLAMA_NUM_PARALLEL`;
  - buffers;
  - a safety margin.
- A node budget is an enforced admission limit, not a label.

**Release and preemption.**
- These triggers release **idle-only** attempts and stop idle-only admission:
  - user input (idle below 10 s).
- These triggers release **every** attempt, `active_ok` included, and stop all
  admission:
  - switching to battery;
  - pressure at warning or above.
- On release the node:
  1. stops the affected admission;
  2. closes the in-flight request;
  3. marks the attempt `draining`;
  4. waits until the backend is quiet: no active request in the runner;
  5. returns the job to the queue as preempted.
- Closing the HTTP request is only a hint. Ollama cancels cooperatively and
  can defer cancellation during decode, so capacity is released only once the
  backend is quiet.
- **A drain timeout is a drain failure, not a finished drain.**
  - The node stays unavailable.
  - It recovers by unloading the model (`keep_alive: 0`) and, if the runner
    is still busy, by restarting the model server.
  - It confirms the backend is quiet before readmitting anything, and it
    reports the failure in `nodes`.
  - A restart also interrupts the documented direct interactive caller. That
    is accepted and logged.
  - Any late output from the drained attempt is fenced out by its stale
    generation.
- On memory pressure the node also unloads the model before it readmits work.
- Cancel-to-quiet latency is measured on the pinned Ollama build, during both
  prefill and generation, before phase 1 is accepted.

**No starvation by preemption.**
- A job carries a `preemptions` counter.
- After N preemptions (default 3), the job moves to `split_requested`
  (section 6), and a producer that supports splitting resubmits smaller
  batches.
- If the producer declines, or the job cannot be split, the job is **parked**.
  A parked job is eligible again only when the node's *current* idle period
  has already lasted at least 1.5 times the job's measured p90 runtime, or the
  queue's `parked_min_idle`, whichever is larger. The scheduler hands parked
  work to the idle period in progress, not to history.
- Each interruption of a parked job doubles the current idle it needs next
  time. After `max_parked_runs` interrupted parked runs (default 3), the job
  becomes `failed` with `preemption_exhausted`, and the producer decides
  whether to resubmit it.
- Wasted work is therefore bounded at N + `max_parked_runs` interrupted runs
  per job. Latency is not bounded. A parked job on a machine that never stays
  idle long enough waits until then, and the admin job view shows it as
  parked.
- Wasted runtime is recorded per attempt; `status` shows it per queue for the
  last hour.

**Model residency.**
- Each node keeps one managed model loaded at a time.
- The scheduler prefers jobs for the resident model. It switches only when that
  model's eligible jobs run out, or when another model's oldest job passes its
  queue's maximum age.
- Within a model, jobs are ordered by priority, then by weighted fair share
  across queues, then by age.

**`active_ok` queues.** They are exempt from the idle requirement, and from
release on user input, while the user is active. They still obey the power,
pressure and memory checks, and they run with a concurrency of 1. They do not
preempt an idle-only job that is in flight; they run next.

## 8. Routing, privacy, authorization, quotas

**Executor compatibility comes first.**
- An `inference` job can only go to inference executors that satisfy its
  capability and model requirements, including listed alternatives.
- A `task` can only go to runners its profile authorizes.
- The cost ladder orders compatible executors. It never converts one kind into
  the other.
- `requirements.exclude_providers` (amendment 2026-11-24) removes the listed
  providers from an inference job's ladder. If that leaves the job no executor
  its queue could have used, it fails `no_eligible_executor`; it never falls
  back to another provider.

**Cost ladder, per queue.**
1. A local node where the model is already resident.
2. A local node that can load the model.
3. OpenRouter `:free` endpoints. The limits are 20 requests per minute, and
   either 50 per day or 1000 per day once $10 of credit has been bought. They
   are read from `GET /api/v1/key` (`free_model_daily_requests`).
4. Subscription runners with measured headroom.
5. Paid endpoints, only within the queue's budget. The default budget is $0.

- Each queue sets `max_local_wait` before a job escalates a rung, and can cut
  the ladder short. Translation, for example, is local-only with an infinite
  wait.
- A queue's established lane preferences are expressed in its policy. They are
  not replaced by a global order.

**Privacy.**
- The classes are `public`, `internal`, `personal`, `mail` and `secret`.
- Instance policy maps each class to the executors it may use, and also to the
  node trust classes it may run on: `owner`, `server` or `guest`.
- The coordinator filters candidates by that policy, and the node re-checks it
  before executing.
- Defaults:
  - `public` may go anywhere.
  - `internal` may run on local nodes and subscription runners.
  - `personal`, `mail` and `secret` may use **local executors only**
    (`ollama`, `local-cpu`), and only on `owner` nodes. Both conditions must
    hold.
- A class with no executor permission listed denies everything. External
  processing of a sensitive class needs an explicit override in instance
  policy that names both the class and the executor.
  - Guest nodes receive `public` jobs only unless the policy says otherwise.
- The set of eligible executors must never be empty for a reason that would
  relax privacy. If it is empty, the job waits, or fails with
  `no_eligible_executor`.
- If OpenRouter is ever allowed for a non-public class, requests carry
  `provider.zdr: true`, and only endpoints the policy lists are eligible. ZDR
  filters endpoints; it does not make every free model private.

**Task authorization.**
- Instance policy defines each `profile` as a set of fields:
  - the runner;
  - the credential profile on the node;
  - a sandbox mode;
  - the allowed input roots, as a manifest of files or globs;
  - the privacy ceiling;
  - the nodes the profile may run on.
- Producers are granted profiles per queue.
- A cloud runner receives an isolated workspace holding only the manifest's
  files. It never sees the private instance at large.
- Credentials stay on the node that owns them and are never transported.

**Quotas.**
- Two things are kept apart:
  - the usage the engine measures, in its ledger, per attempt;
  - the headroom the provider reports.
- Provider-reported headroom comes from `/api/v1/key` and from CodexBar
  snapshots. It is keyed by account, model family, window and reset time, and
  carries the sample's freshness and confidence.
- An unknown or stale sample means no headroom, never "assume available".
- Owner reservations are respected: some accounts are reserved for
  interactive use.
- Paid budget is reserved atomically before dispatch, and actual usage is
  settled afterwards, failed and cancelled calls included.
- A quota wall is detected per runner (for example, agy exiting 0 with an empty
  body). It puts that account into cooldown until the reported reset, or a
  default. Jobs are re-planned, not failed.

## 9. Data retention and logging

| Data | Retention |
| --- | --- |
| Inputs and outputs of `mail`, `personal`, `secret` jobs | Stored in a separate database file (`payloads.sqlite3`) with `secure_delete` on, which is never backed up or exported. Deleted at ack; at cancellation; on `failed`, `expired`, `superseded` or `reconciled` after a short inspection window (default 24 h); and for a `succeeded` job that is never acknowledged, after the queue's `unacked_ttl` (default 72 h). That last case moves the job to `unacked_expired` and delivers it as a control result. |
| Other payloads | Stored in the same payload file. Deleted after the queue's retention (default 7 days after ack or terminal state). |
| Errors | Allowlisted fields only: error class, HTTP status, exit code, a truncated provider error code. Never raw provider bodies, generated text or runner output. |
| Backups | Daily `sqlite3 .backup` of the metadata database file only. It holds jobs, attempts, the ledger and quotas, and no content, because content lives in the payload file. On restore, a non-terminal job whose payload is missing becomes `failed` with `payload_lost`, and its producer resubmits it. |
| WAL | Checkpointed on a schedule. `status` shows its size. |
| Logs | Structured, metadata only, under the same allowlist. |

Node reports accept only the host state fields `reason`, `idle_s`, `on_ac`,
`pressure`, `resident`, `unexpected`, `loads_1h` and `unloads_1h`. Reasons
and pressure levels are fixed codes. Model lists retain configured model
names and replace unconfigured names with a fixed marker. Residency logs
use the same rule. Quota wall reports accept numeric reset times keyed by an
instance-configured runner or by a runner and model from a task profile.

## 10. Failure handling

- **Leases.** A lease has a TTL and is renewed by heartbeat. When it expires,
  the job returns to the queue with a new generation.
- **Tasks.** The outcome of a non-idempotent task (one that wrote files) is
  never replayed automatically after an ambiguous loss. It is marked
  `needs_reconciliation`.
- **Retries.** Backoff is exponential. When attempts run out, the job becomes
  `failed` (dead-letter), with the allowlisted error.
- **Schema violations.** Output that does not match the schema counts as a
  failed attempt, and the job is retried on another compatible executor if one
  exists.
- **Stalled tasks.** A progress guard kills the process group of a `task` whose
  output artifact stops advancing for its profile's stall window. `status`
  shows the age of the last advance, not only liveness.
- **Coordinator down.**
  - Nodes stop taking work.
  - A node that finishes its attempt spools the completion locally, in its own
    SQLite. Content-bearing classes are held only in memory, and lost if the
    node restarts. The completion is retried with its fencing data.
  - Producers treat the coordinator being down as "not yet" and retry the
    submit with the same idempotency key.
- **Durability.** SQLite runs with `synchronous=FULL`, and transactions are
  short. No transaction stays open across a long-poll wait or a network call.

## 11. Security

- The API binds to loopback in phase 1. Later it binds to the host's Tailscale
  address, and requests are checked against enrolled node identities through
  Tailscale's LocalAPI WhoIs as well as the tokens.
- Per-producer and per-node tokens live in the private instance. Nodes are
  enrolled and revoked with a CLI command.
- The repository runs secret scanning in CI and keeps no instance data.
  Examples use placeholder names.

## 12. Deployment lifecycle

- The coordinator and the node are user LaunchAgents. They depend on a
  logged-in user session, and that dependency is documented. Locking the screen
  keeps them running. Logging out stops them.
- An unattended always-on server hosts the coordinator only after it has run
  without a memory panic for an agreed period. On that host the coordinator
  either becomes a LaunchDaemon under a dedicated user, or keeps the
  logged-in-session dependency, stated explicitly.
- Recovery objective: after the coordinator host restarts, no queued or leased
  job is lost. Leases expire and are reissued. Payloads of content-bearing
  classes that were only in flight may have to be resubmitted by their
  producers.

## 13. Observability

The CLI supports `--json` everywhere.

- `status` shows:
  - queue depth and age per queue; the age is the oldest queued production
    job, since a shadow copy pinned to a resting executor may wait for days,
    and each queue reports how many queued jobs are sampling
    (`sampling_queued`);
  - useful completed work per hour;
  - wasted preemption time;
  - leases lost in the last hour, per queue;
  - the size of the databases' write-ahead logs;
  - today's OpenRouter requests against their cap, and each resting runner;
  - recent failures of production jobs; shadow copies and their judges are
    sampling, so their failures are left out, and each queue reports how many
    of its failed jobs were sampling (`sampling_failed`).
- `nodes` shows each node's state and the reason it is not taking work, for
  example `user active 12s`, `on battery`, `pressure warn`, `budget` or
  `draining`. It also shows the resident model and any unexpected runner or
  reload that was observed.
- `costs --since` shows the ledger by provider, queue and day.
- `GET /v1/activity?hours=N` (admin, N clamped to 1..168) aggregates finished
  attempts by time bucket (an hour up to 48 hours, six hours beyond), queue,
  provider, sampling (shadow copies and judges), outcome and error code:
  counts, wall seconds and tokens only, never a job id or content.
- Admin job routes (amendment 2026-10-04), all `admin` only:
  - `GET /v1/admin/jobs?queue=&state=&producer=&before=&limit=` lists jobs
    newest first, never a payload or a result;
  - `GET /v1/admin/jobs/{id}` adds the attempts and whether an input and an
    output are still stored;
  - `GET /v1/admin/jobs/{id}/content` returns the stored input and output,
    behind `X-Worker-Reveal` for a sensitive class;
  - `POST /v1/admin/jobs/{id}/cancel`, `/retry` and `/ack` act on any
    producer's job;
  - `POST /v1/admin/cooldowns/{runner[:model]}/clear` removes one runner
    cooldown (amendment 2026-12-24);
  - `GET /v1/admin/audit?days=N` (and `worker audit --days N`) lists the
    audit rows: sensitive reveals and admin actions, never content.

## 14. Testing

- Unit and scenario tests in pytest, with a fake clock and simulated host
  state. They cover leases, fencing, preemption with draining and drain failure, parking and splitting,
  wasted-work bounds, residency, routing, privacy filtering and quota reservations.
- Fake Ollama and OpenRouter HTTP servers, including slow cancellation and
  quota-wall behaviour.
- API contract tests against JSON fixtures that the Python and Rust clients
  share.
- Marked manual tests on real hardware:
  - cancel-to-quiet latency;
  - zero reloads across producers, checked with the node's reload counter,
    runner start times and Ollama logs rather than with `/api/ps` alone;
  - useful work completed under repeated interruptions.
- Gates as in the other engines: codeality-py (at most 150 lines per file, one
  unit per file), ruff, mypy, deptry, and coverage with a ratchet.

## 15. Phases

Each phase is independently useful. Details are in the implementation plan.

1. **One machine, one model, one arbiter.**
   - Coordinator and node on the workstation.
   - Ollama executor with pinned options, draining preemption and incremental
     memory admission.
   - Privacy filtering and CLI `status`, `nodes`, `queue`, `jobs`, `cancel`.
   - Python and Rust clients.
   - Every batch qwen caller migrated:
     - Vexa translation;
     - Vexa enrichment, as an `active_ok` queue;
     - Atrium's local drip lane.
   - Vexa's interactive ask stays direct, as the documented exception.
   - Vexa keeps a single result applier and has no direct fallback.
   - Acceptance:
     - 1000 texts translated through the queue;
     - no model reload across the three producers;
     - measured cancel-to-quiet latency;
     - useful work completed under repeated interruptions;
     - `status` showing progress.
2. **Cost ladder.**
   - OpenRouter free executor, ledger and `costs`.
   - Quota snapshots with reservations and wall cooldowns.
   - Atrium's cursor and agy lanes become `task` jobs under authorized
     profiles, and the drip loop is retired.
3. **Absorb the remaining loose scripts.**
   - brain and clips codex/agy passes, with input manifests.
   - Periodic classification loops.
   - Transcription.
4. **More machines.**
   - The coordinator moves to the always-on server once its stability gate
     passes.
   - That server joins as a `server` node, for ONNX work and small models under
     an enforced budget.
   - The guest laptops join as `guest` nodes, once they are reachable, their
     memory is confirmed, their owners agree, and small models have been
     benchmarked.

## 16. Open items carried into planning

- Pin the Ollama version that phase 1 supports, and measure its cancellation
  behaviour.
- Map the memory-pressure source exactly: the documented dispatch source
  rather than a raw sysctl value.
- Specify the host-level test for HID idle under fast user switching and screen
  lock before any guest node is enrolled.

## Amendments

### 2026-09-29 - phase 1a plan

1. Terminal `failed` and deadline `expired` are also delivered as control
   results (`control: "failed"` / `"expired"`), so a waiting producer always
   learns the outcome through the results feed.
2. "Backend quiet" is detected with a one-token probe request using the model's
   pinned options: with `OLLAMA_NUM_PARALLEL=1` the probe cannot start until the
   previous request has stopped, so its latency measures the drain. Ollama
   exposes no in-flight request API. Escalation after failed probes: unload
   (`keep_alive: 0`), then restart the model server's LaunchAgent
   (`launchctl kickstart -k gui/<uid>/<label>`).
3. Instance layout: `<instance>/worker/config.json` is tracked in the private
   instance; `<instance>/worker/state/` is ignored there and holds
   `meta.sqlite3`, `payloads.sqlite3`, `principals.json` (token SHA-256 only)
   and `tokens/<name>.token` (0600). The directory is `worker.path` from
   `syntopica.local.json`, then `syntopica.config.json`, default `worker`.
4. Producer grants (which queues a producer may use) live in the tracked
   instance config; nothing grants a queue implicitly.
5. Open item on the memory-pressure source: phase 1a reads
   `kern.memorystatus_vm_pressure_level` (1 normal, 2 warn, 4 critical;
   measured on the reference workstation) and treats any other value or a
   failed read as busy. The dispatch-source reader stays open for plan 1c.

### 2026-09-30 - phase 1a final review

1. Retention (section 9): an unacknowledged `succeeded` job of any privacy
   class becomes `unacked_expired`, with its control result, at its deadline:
   `unacked_ttl` for sensitive classes, the queue retention for the others.
   A terminal job whose payloads are gone is removed, with its results and
   attempts, once `retention_days` have passed since its last transition or
   ack; this releases its idempotency key (section 6). Payloads are deleted
   exactly once and swept in bounded batches.
2. Restore (section 9): `payload_lost` is also applied at lease and
   completion time, and `serve` reconciles every live job before serving.
3. Submit validates the inference input shape and answers `400 bad_input`.
4. Node (section 7): memory pressure releases work or unloads only after
   three consecutive warn/critical samples; only models the node made
   resident, or released for pressure, are unloaded; each pressure release
   starts `pressure_backoff` (15 min doubling to 2 h, reset by a success).
   An unreachable `/api/ps` is `backend_down`. An unexpected node failure is
   reported as `node_error`.
5. Drain (amendment 2 of 2026-09-29): probes only a resident model; after an
   unload, quiet is `/api/ps` no longer listing the model; the LaunchAgent is
   restarted only if the model is still resident after the unload. A failed
   drain clears through `/api/ps`, never a probe, and only while pressure is
   normal.
6. Content files: the state directory is 0700 and its files 0600; the payload
   file is excluded from Time Machine and its WAL is truncated after each
   deleting sweep.

### 2026-09-30 - memory check

1. Memory pressure (section 7) is no longer the raw
   `kern.memorystatus_vm_pressure_level`. That level read 2 (warn) with 72%
   and with 28-30% of memory free on the reference workstation, while the
   node's own 22 GB model was the largest resident. Acting on it made the node
   release and unload its own model, reload it on the next lease and warn
   again: the first `clips.triage` job was preempted twice and never finished
   in 45 minutes.
2. The node now also reads `kern.memorystatus_level`, the free-memory
   percentage `memory_pressure` reports. Level 4 is `critical` regardless of
   free memory. Level 2 is `warn` only while free memory is below the node's
   `min_free_pct` (default 15); above it the sample is `normal`. Level 1 is
   `normal`. Any other level, or a failed read of either value, is `unknown`
   and blocks work, as before.
3. The dispatch-source reader of amendment 5 (2026-09-29) stays open.

### 2026-09-30 - phase 2a: read-only tasks

Phase 2a brings `kind: "task"` (section 6) forward for the tasks whose only
product is a final message: classification, refinement, grading. Tasks that
write files (synthesis) need `needs_reconciliation` and stay for phase 2b.

1. **Input.** `{"runner"?, "profile", "prompt", "inputs"?, "output_schema"?}`.
   `runner` may be left to the profile; when given it must match.
   `inputs` is a list of paths relative to the profile's `input_root`; no
   absolute path, no `..`. A profile without an `input_root` takes no inputs.
   The coordinator validates `output_schema` exactly as it validates `schema`.
2. **Profiles** live in instance configuration under `profiles`:
   `runner` (`codex`, `agy` or `cursor`), `model` (optional), `reasoning`
   (codex only, optional), `privacy` (the classes it accepts, default
   `public` and `internal`), `timeout_s` (default 900), `nodes` (optional
   allowlist) and `input_root` (optional, resolved against the instance). A
   queue grants profiles with `profiles: [...]`; a submit naming a profile the
   queue does not grant, or a runner other than the profile's, is refused.
   `agy` profiles take no inputs in 2a: reading files needs
   `--dangerously-skip-permissions`, which stays an explicit later decision.
3. **Storage.** A task is stored with `kind='task'` and its profile in the
   `model` column, which already means "the executor target". No migration
   beyond a new `cooldowns` table.
4. **Execution** is a separate loop, `worker tasks --name <node>`, so a task
   running for minutes never holds the inference slot. It leases only tasks,
   one at a time, obeys the queue's `run_when` against HID idle and power,
   and ignores memory pressure (the runner is a CLI talking to a remote model).
   It copies the manifest into a fresh temporary workspace, runs the runner
   there in its own process group with the profile's timeout, heartbeats
   every 20 s, kills the group when fenced out or timed out, and deletes the
   workspace afterwards. Runners always run in their read-only posture:
   codex `-s read-only`, agy `--sandbox --mode plan`, cursor `--mode ask`.
5. **Output** is `{"text", "json"}` like inference: codex's `-o` last message,
   agy's `structured_output` (else `response`), cursor's `result` (else the
   last balanced JSON object in it). `executor` carries the runner as
   `provider` and the profile's model.
6. **Quota walls.** The node reports `quota_wall` when the runner's own wall
   sentence appears (codex "out of credits ... refill", agy "Individual quota
   reached ... upgrade", or agy exiting 0 with no answer; cursor "You're out
   of usage ... increase your limit" or "You've hit your usage limit ...
   Spend Limit", only when the run produced no answer). The coordinator
   puts that runner in cooldown for its `runners.<name>.cooldown_s` (default
   3600) and requeues the job for after the cooldown without charging an
   attempt; no task for a cooling runner is leased. New error codes:
   `quota_wall`, `timeout`, `runner_failed`, `no_output`.
7. **Privacy.** Runners are the `runner` executor of section 8, so by default
   only `public` and `internal` jobs reach them, on `owner` or `server` nodes.

### 2026-09-30 - phase 1a backlog fixes

1. **Loopback only.** `listen` must name `localhost` or a loopback address;
   any other host, wildcards included, refuses to load the configuration
   until phase 4 binds Tailscale.
2. **Retention covers the unacked TTL.** A queue's `retention_days` must be at
   least 1 and at least `unacked_ttl_hours / 24`.
3. **Candidates per queue.** A lease considers at most 200 queued jobs per
   configured queue; jobs in a queue no longer configured are never
   candidates, and declining a split on such a queue still parks the job.
4. **Transport backoff.** Consecutive `transport_error` attempts hold the node
   back 30 s, doubling to 30 minutes; any other outcome resets it. The node
   reports `transport_backoff` meanwhile.
5. **Failed drain retry.** While a drain-failed model is still listed by
   `/api/ps`, the node sends another unload every 5 minutes.
6. **Attempt errors cancel the call.** An exception inside an attempt cancels
   its backend call before the `node_error` report.
7. **Host readers.** A failed or unparsable host reader is logged by its fixed
   name (`ioreg`, `pmset`, `pressure_level`, with `_parse` for a parse
   failure). The Time Machine exclusion is remembered only when it succeeded.

### 2026-09-30 - operability after the first producers

1. **Outcome log.** A node or task attempt that does not succeed logs one
   stderr line: the outcome, its allowlisted code and the opaque job id.
2. **Schema path.** A final `schema_violation` failure adds `schema_path` to
   the control result's `detail`: a JSON pointer into the producer's schema
   naming the first rule the output broke. Never a path into the output.
3. **Config reload.** `serve`, `node` and `tasks` reload `config.json` when its
   mtime or size changes; an invalid file is refused with its exception class
   and the last good configuration stays. The listen address still needs a
   restart.
4. **Worker state is never an input.** A task entry inside the worker's own
   state directory fails `input_denied`, whatever the profile's `input_root`.
5. **Status.** `GET /v1/status` adds `cooldowns` (runner to seconds left) and,
   per node, `last_release` (the last preemption code in a day and its age).

### 2026-09-30 - queue fallback profiles

A queue may map a granted profile to fallback profiles, in order:
`"fallbacks": {"<profile>": ["<profile>", ...]}`. While a task's runner rests
after a quota wall, the task leases under the first fallback whose runner is
not resting and that may run on the node; the job then keeps that profile, so
a later wall is charged to the runner that ran. A walled task with a fallback
is due at once instead of after the cooldown, and `cooling_until` reports a
cooldown only while every runner it could use rests. Configuration refuses a
fallback that is not granted by the queue, accepts fewer privacy classes than
its primary, or reads a different `input_root`. This replaces the per-lane
choice that `drip-loop.sh` makes today.

### 2026-09-30 - phase 2b: OpenRouter free rung and the ledger

1. **Route.** A queue's `openrouter` entry maps a local model to a `:free`
   OpenRouter model and sets `after_s`, how long a job waits before it may
   escalate; paid ids are refused (rung 5 needs a budget, not built). The
   class must also allow the `openrouter` executor (by default only `public`).
   `zdr` (default true) sends non-public jobs to zero-data-retention endpoints
   only; on 2026-09-30 no free endpoint offered ZDR, so turning it off is an
   explicit, per-queue owner decision.
2. **Executor.** `worker remote --name <node>` leases with kind `openrouter`,
   one job at a time, at most one call per 3.1 s (20 rpm), and only while
   `GET /api/v1/key` reports free daily requests left; unknown headroom is no
   headroom. The key lives in the node's `openrouter_key_file` and never
   leaves the node. The lease carries the remote model id, `queue` and
   `privacy`; the job keeps its local model, so a failed remote attempt
   retries at home under the normal attempt budget.
3. **Ledger.** Attempts record `provider` and `cost_usd` (store version 5);
   `GET /v1/costs?days=N` (admin) and `worker costs` show attempts, tokens,
   cost and wall time by UTC day, provider and queue.
4. **Rate limits.** A 429 from a free endpoint is `rate_limited`: the job is
   requeued at once without charging an attempt (it may run locally next),
   and the remote loop rests 5 minutes. Seen on the first live call, 2026-09-30.

### 2026-09-30 - reload counter

The node report adds `loads_1h` and `unloads_1h`: residency changes of any
model seen in `/api/ps` over the last hour, whatever caused them (lease,
pressure unload, keep-alive expiry, another application). This is the
measurement behind the 1c criterion "zero model reloads"; `worker nodes`
prints it.

### 2026-09-30 - quota headroom from CodexBar

`runners.<name>` may name a CodexBar `quota_provider` and `quota_windows`
(substrings of labelled windows; none means the unlabelled ones). Every ten
minutes the task loop reads each and reports a known spent window (used at
least 95%, reset in the future) to `POST /v1/nodes/{name}/walls`; the
coordinator rests that runner until the reset, never shortening a cooldown and
refusing a reset more than 40 days out. Unknown usage is no evidence either
way here: the reactive wall remains the backstop. This is the headroom check
before dispatch that `drip-loop.sh` did with `drip-quota.py`.

### 2026-09-30 - quality tiers and model quality

A producer may say how much a job needs, and the owner must be able to see
whether cheap models are good enough.

1. **Tier.** A submit may carry `tier`: `basic` (the default) or `strong`.
   A queue maps a tier in `tiers.<tier>`: `models`, local models tried before
   the producer's own preference list, and `profiles`, a map from a granted
   profile to the profile a task of that tier runs under instead. A mapped
   profile must be granted by the queue, accept every privacy class of the
   profile it replaces and share its `input_root`, checked at load like a
   fallback. A tier the queue does not map behaves as `basic`, so a producer
   can state intent before the owner configures it. The tier never relaxes
   privacy: it only reorders what the queue already grants. OpenRouter
   escalation keys on the job's model as before, so a strong model is
   escalated only where the queue routes it.
2. **Quality signals.** Jobs record `tier`; attempts record the executor's
   `model` (store version 6). `GET /v1/quality?days=N` (admin) and
   `worker quality` report, per queue, tier, provider and model: attempts,
   successes, schema violations, other failures, preemptions and mean wall
   time. These cost nothing to collect and catch a model that cannot follow
   the schema.
3. **Producer rating.** An ack may carry `rating`: `good`, `edited` (used
   after correction) or `discarded` (unusable). It is stored on the result,
   never required, and reported next to the signals above grouped by the
   result's executor model.
4. **Later.** Shadow sampling - re-running a fraction of results on a strong
   model and scoring agreement with a judge - is deferred; when it comes it is
   only for privacy classes already allowed on the executors it uses.

### 2026-09-30 - clean shutdown and a flaky power reader

1. **Clean shutdown.** The node, task and remote loops turn SIGTERM into an
   exit that first completes the running attempt as `preempted` with code
   `node_shutdown` (a task's runner group is killed first). The coordinator
   requeues it at once charging neither an attempt nor a preemption, like
   `rate_limited`. Before this, every service restart lost the lease and
   charged an attempt: a weekly-review map job ended `failed lease_lost`
   after restarts on 2026-09-30. A report that cannot reach the coordinator
   falls back to lease expiry, as before.
2. **Power source hold.** `pmset -g ps` kept failing now and then after its
   one retry (nine times on 2026-09-30), and each failure released the
   running attempt as `host_state_unreadable`. A failed power read now reuses
   the last good one if it is at most two minutes old; idle time and memory
   pressure are never carried over.

### 2026-09-30 - deferred engine items closed

1. **Fence by node.** Heartbeats and completions must come from the node
   holding the lease; any other node's report is `stale_attempt` (409), so one
   node's token cannot settle another node's attempt.
2. **Node privacy re-check (section 8).** Before running anything, the
   inference, task and remote loops check the lease's privacy class against
   their own configuration for their executor (`ollama`, `runner`,
   `openrouter`) and trust. A refusal completes the attempt as `failed` with
   `privacy_refused`; a lease without a class is refused.
3. **Unanswered split requests.** A job left in `split_requested` longer than
   its queue's `unacked_ttl_hours` is declined by the sweeper on the
   producer's behalf: it is parked and its control result marked
   acknowledged, so it no longer holds an outstanding slot forever.
4. **Completion spool (section 10), memory only.** A completion the
   coordinator could not receive is held in the node's memory and retried
   before its next lease request; while any is undelivered the node takes no
   new work. Nothing is written to disk, content-bearing or not, which is
   stricter than section 10 allows; a node restart loses held completions and
   lease expiry reclaims them, as before.

### 2026-09-30 - phase 1c decisions

1. **Keep-alive.** The pinned model's `keep_alive` is 30 minutes (instance
   config), not 5: a 5-minute gap between producers' bursts was enough to
   unload it. Keeping it forever (`-1`, a second opinion's choice) was
   rejected: 30 GB permanently resident on the owner's workstation, whose
   swap was already near full on 2026-09-30, contradicts idle-only work. The
   1c criterion reads "zero reloads while work is queued"; an unload after 30
   idle minutes is expected, and a pressure unload is counted and reported.
2. **Cancel-to-quiet** is measured from real preemptions: the node logs
   `drain quiet in <s>` (or `drain failed`) for each one, and 1c reads the
   distribution from `node.err.log` instead of a synthetic probe run.
3. **Memory-pressure dispatch source dropped.** A dispatch memory-pressure
   source reports the same kernel pressure level the node already reads
   (`kern.memorystatus_vm_pressure_level`), the one found misleading on its
   own (memory check amendment). It would add a native helper for no new
   signal; the level plus free percentage stays the source.
4. **No CPU-time progress guard for tasks.** Runners (codex, agy, cursor)
   wait on a remote model, so near-zero CPU is normal progress and a CPU guard
   would kill healthy runs; they write their answer only at the end, so no
   artifact moves either. The profile's hard `timeout_s` remains the guard.

### 2026-10-01 - remote executors and credential redaction

1. **Owner policy.** The owner accepts content of any class going to remote
   models (OpenRouter free models, Chinese models included; subscription
   runners) as long as no credential is sent. The instance policy may
   therefore list `runner` and `openrouter` for `personal` and `mail`;
   `secret` stays local-only.
2. **Redaction at the edge.** The node removes credentials from everything
   it sends to a remote executor: the messages of an OpenRouter call and the
   prompt of a runner task (every runner is a remote model). Private keys,
   known token formats (OpenAI, Anthropic, GitHub, GitLab, Slack, AWS,
   Google, Stripe, JWT), bearer tokens, URL passwords, labelled secrets
   (`password:`, `contraseña`, `token=`, `api key` ...), one-time codes near
   a code word, and secret-looking query parameters become `[REDACTED]`. The
   patterns err toward redacting. The stored input is untouched, so a local
   attempt still sees it whole. A task's input files are not redacted: a
   profile with an `input_root` must point at material fit to leave.

### Amendment 2026-10-01 - OpenRouter fallback models

Free endpoints rate limit per model upstream: about half of the escalated
calls to one free model came back 429, and every 429 rests the remote loop
five minutes. A queue's `openrouter` route may therefore carry `fallbacks`, an
ordered list of further `:free` model ids. They are sent as OpenRouter's
`models` list after the mapped model, so OpenRouter itself tries the next one
on an error or a rate limit within the same request. The attempt records the
model OpenRouter reports it actually used, so `worker quality` rates each
fallback separately. Paid ids stay refused in `fallbacks` as in `models`.

### Amendment 2026-10-01 - bridging an unreadable idle or pressure sample

Section 7 treats an unreadable signal as busy. Under load `ioreg` and
`sysctl` occasionally fail a single two-second sample, and on 2026-10-01 that
caused 17 of 20 preemptions (`host_state_unreadable`). A failed idle or
memory-pressure read now reuses the last successful reading when it is at
most ten seconds old; the idle time is reused as read, never advanced. Past
ten seconds the signal is unreadable and releases work as before. The power
source keeps its two-minute hold.

Correction 2026-10-14: the window is thirty seconds. Each reader runs in turn
with a five-second timeout, so one sample in which they time out lasts up to
about 25 s and outlived a ten-second window; 17 of 30 drains from 2026-10-11
to 2026-10-13 were still `host_state_unreadable`, all from reader timeouts.

### Amendment 2026-10-01 - concurrent OpenRouter slots

A free model takes 150-440 s per call, so one call in flight moved 10-20 jobs
an hour against a 20 per minute allowance. A node's `remote_slots` (default 1)
is how many OpenRouter calls `worker remote` keeps in flight: each slot is a
thread with its own coordinator link, leasing, heartbeating and resting on a
429 independently; the headroom check runs before every lease as before. On
SIGTERM the first slot stops as before and the others hand their running job
back as `node_shutdown` within a second (the stop flag is checked every
second, the heartbeat stays every 15 s), all waited for together for at most
12 s, inside launchd's 20 s exit timeout: waiting 18 s per slot in turn
overran it and launchd killed the loop (exit -9, leases lost).

### Amendment 2026-10-01 - executor ladder: runner, then OpenRouter, then local

Owner's routing order (2026-10-01): producers submit, the worker decides where
work runs. Free remote quota is spent before the owner's machine: a runner
(agy) first for every kind of work, then OpenRouter's free endpoints, then the
local model, which is the slowest and costliest but the only executor for
classes no remote may see (`secret`). Local still helps when work is delayed.

The ladder is staggered by job age, so no executor needs to know another's
state beyond the runner cooldowns the coordinator already keeps:

- A queue's `runner` route (`{"profile": "<task profile>", "after_s": 0}`)
  lets its inference jobs run on that task profile. The task loop leases them
  like tasks: the coordinator renders the messages into one prompt and passes
  the job's `schema` as the output schema; the answer is checked against that
  schema on completion as for any inference job, and the job keeps its own
  model for a later local attempt. The profile's own `privacy` list and the
  class's `runner` permission both apply.
- An `openrouter` route waits its `after_s` only while the queue's runner
  route is usable (profile configured, runner not resting, class allowed);
  otherwise it escalates at once.
- `local_after_s` (default 0) holds an inference job off the local model
  until it is that old, but only while some remote route could take it. A
  job no remote may take runs locally at once.

### Amendment 2026-10-01 - judged shadow sampling

Reliability counts and sparse producer ratings cannot say which executor
answers best. The owner asked to measure each executor's quality to set a
preference. A queue may carry `shadow`:
`{"rate": 0.05, "targets": ["ollama:<model>", "openrouter:<model>", "runner:<profile>"], "judge": "<task profile>", "max_pending": 20}`.

- When an inference job of that queue succeeds and its id hashes under
  `rate`, the coordinator opens a shadow group in the same transaction: one
  member per target other than the executor that just answered, each a copy
  of the job (producer `_shadow`, priority 0, one attempt, `shadow_of` the
  original, `pin` the target), plus an already succeeded member holding the
  original answer, so the original's ack cannot remove it. Targets the job's
  class may not use are skipped; a class the judge may not see is not
  shadowed at all. No group opens while the queue has `max_pending` unfinished
  members.
- A pinned job is leased only by its target: `ollama:` by the local model
  (never held for remote), `openrouter:` by the remote loop with no wait,
  `runner:` by the task loop under that profile. Unpinned jobs are untouched.
- The sweeper submits a judge task (producer `_judge`, pin `judge`, the
  queue's `judge` profile) once every member has finished. The prompt holds
  the job's messages and the answers under shuffled letters, so the judge
  never sees which executor wrote which; the output schema asks for a 1-5
  score per letter and the best letter. When the judge succeeds the sweeper
  maps the letters back and stores one `judgements` row per answer (queue,
  provider, model, score, best).
- A pinned job never runs under a queue fallback, and a judge's profile is
  re-checked against the class at lease time. Shadow members and judges no
  executor took within a day are cancelled, so an unreachable target cannot
  hold a group open; `max_pending` counts the members a new group would add.
  The sweeper advances groups before applying retention.
- Shadow and judge results are never acked; the unacked TTL and retention
  remove their payloads like any other. `worker quality` reports, per queue
  and executor, judged answers, mean score and best rate; producers' own
  rating counts exclude `_shadow` and `_judge`.

### Amendment 2026-10-01 - quota walls rest one model, not the whole runner

agy meters its models separately: on 2026-10-01 its default model was spent
while `gemini-3.8-flash-medium` and `gemini-3.1-pro-high` both answered, yet
one wall rested every agy profile for three hours. A wall now rests the
cooldowns key `runner:model` when the profile (or, for an inference job sent
to a runner, the reporting executor) pins a model, and the runner alone
otherwise. A profile is resting when either its runner key or its model key
is. A runner-wide reading (CodexBar's) still rests the runner key, which
holds back every model of that runner.

### Amendment 2026-10-01 - concurrent task slots; the local model stays single

Owner, 2026-10-01: parallelise everything except the local model, which
overloads the machine. A node's `task_slots` (default 1) is how many runner
tasks the task loop runs at once, each slot a thread with its own coordinator
link. Only the first slot probes runner quotas. On SIGTERM the first slot
stops as before; the others raise the same shutdown from their next sleep
(within one two-second poll), so their runner's process group is killed and
the job handed back as `node_shutdown`; all are waited for together for at
most 12 s. The inference node keeps one job at a time.

### Amendment 2026-10-01 - a headless Linux server as a node

Owner, 2026-10-01: an always-on hosting server with spare CPU and memory, and
no GPU, may run the local model at night. A probe of a 35B mixture-of-experts
model on 12 CPU threads measured about 120 prompt and 10 generated tokens a
second, slow but useful for batch work.

- On Linux the node samples `/proc` instead of macOS readers. The server's
  users are the services it hosts: `idle_s` is the time since the one-minute
  load average last exceeded the node's `max_load` (unset: since the node
  started), so a busy host blocks idle-only queues and releases their
  attempts as a returning user does. The load includes the node's own model,
  so `max_load` leaves room for it. `on_ac` is always true; memory is `warn`
  below `min_free_pct` available (`MemAvailable` over `MemTotal`).
- A node may name its own `coordinator_url`. The coordinator stays bound to
  loopback; the server reaches it through an SSH reverse forward that the
  coordinator's host opens to a privileged loopback port on the server, which
  no unprivileged account there can bind first, so no hosted account can pose
  as the coordinator and collect a node token or a payload. This stands in for
  the Tailscale binding of section 11 for this one node.
- The night window, CPU quota, memory ceiling and scheduling priority are the
  server's own service limits, not engine policy. The model drain's restart
  step uses launchd and degrades to a failed restart elsewhere.
- Privacy is unchanged in the engine; the instance decides which classes
  `server` trust may take.

### Amendment 2026-10-01 - an empty runner answer moves an inference job on

A runner whose quota exists only for this work stays first for every queue
and its quota is spent in full. What must not happen is losing jobs to it: a
runner nearing its quota can answer with nothing, and a job could spend every
attempt on it and fail. A runner's empty
answer (`no_output`) to an inference job is now handed back uncharged, and
the runner rung skips a job last handed back that way, so OpenRouter or the
local model answers it next without waiting for the route's `after_s`. A task
job's empty answer is still charged.

Correction 2026-10-14: a pinned job (a shadow member or a judge) has no next
executor, so the uncharged hand-back looped it on the same runner (one shadow
member drew 218 empty answers in two hours). A pinned job's empty answer is
charged like any other failure.

### Amendment 2026-10-03 - quota windows rest the models they meter

A provider can meter model families apart: Antigravity reports a Gemini
weekly window and a separate Claude/GPT one, yet a spent Gemini window rested
every agy profile through the runner-wide key. `runners.<name>.model_windows`
maps a window label (a substring of the labelled window's id or title) to the
model-name fragments it meters, for example
`{"gemini": ["gemini"], "3p": ["claude", "gpt"]}`. For such a runner the
quota probe reads each window on its own and rests `runner:model` for every
profile model on that runner that a spent window meters, never the runner key;
`quota_windows` is then unused. A malformed `model_windows` is refused at load.

### Amendment 2026-10-03 - fixed error codes, runner caps, named runner failures

1. **Fixed codes.** A completion's `error_code` must be one of the fixed
   vocabulary (`worker/jobs/error_codes.py`) or `http_###`. Anything else is
   settled as `executor_error` after the fence check, so a valid completion is
   never lost and the reported text is never stored; the coordinator logs only
   that a code was replaced. A task's workspace refusal is held to the same
   list before the node logs it.
2. **Runner caps.** `runners.<name>.max_concurrent` caps a runner's live
   attempts across every node: live tasks count by their profile, pinned
   inference by its `runner:` pin. A runner at its cap is passed over at lease
   like a resting one.
3. **Named runner failures.** A runner that exits non-zero without an answer
   is classified from the last 2 KiB of its own stderr, never stdout, into
   `runner_auth`, `rate_limited` or `runner_unavailable`, else
   `runner_failed`. Only the code is kept; the stderr text is discarded with
   the scratch directory as before.
4. **Runner route fallbacks.** A queue's `runner` route may list
   `fallbacks`, task profiles tried in order when the route's `profile`
   cannot take the job now (resting, not on this node, or the class not
   allowed). With `model_windows` this keeps inference on the same runner's
   other model family while one family's allowance is spent, before the
   ladder moves on to OpenRouter and local.

### Amendment 2026-10-04 - admin job browser, content reveal and actions

An operator console needs to browse jobs, read a job's content and act on a
job of any producer. Every route below is `admin` only (`403 forbidden`
otherwise) and answers errors as `{"error": <code>}` with codes only.

1. **List.** `GET /v1/admin/jobs` filters by `queue` (a configured queue,
   else `400 unknown_queue`), `state` (a job state, else `400
   unknown_state`) and `producer`, newest first by `(created, id)`. `limit`
   defaults to 50 and is clamped to 1..100. `before` is the opaque `next`
   cursor of the previous page (`400 bad_cursor` when malformed); `next` is
   null on the last page. A row carries `id, queue, producer, state,
   privacy, tier, created, updated, attempts` (the count of attempt rows),
   `last_error, acked` (epoch seconds or null), `retry_of` and `sampling`
   (the producer is `_shadow` or `_judge`). Never a payload or a result.
2. **Detail.** `GET /v1/admin/jobs/{id}` is the same row plus
   `attempt_details` (`node, provider, model, outcome, error, started, ended,
   tokens_in, tokens_out`, oldest first) and `has_input` / `has_output`, whether
   the payload file still holds them. `404 not_found` for an unknown id.
3. **Content.** `GET /v1/admin/jobs/{id}/content` returns `{input, output}`:
   the stored input object and the job's latest stored output, each null
   once deleted; both gone is `410 content_gone`. A `public` or `internal`
   job is served as is. A `personal`, `mail` or `secret` job needs the
   request header `X-Worker-Reveal` naming exactly the job's class, else
   `403 reveal_required`, and every such read appends an audit row.
4. **Audit.** A metadata table `audit` (store version 8) holds `action`
   (`reveal`, `cancel`, `retry`, `ack`), the job id, its privacy class, the
   principal name and the time. It never holds content, so it lives in the
   metadata file and is backed up with it. `GET /v1/admin/audit?days=N`
   (default 7, clamped to 1..365) lists it newest first as `{time, action,
   job_id, class, principal}`, and `worker audit --days N [--json]` prints it.
5. **Cancel.** `POST /v1/admin/jobs/{id}/cancel` is the producer cancel
   without the ownership check: a terminal job keeps its state.
6. **Retry.** `POST /v1/admin/jobs/{id}/retry` takes a `failed`, `expired` or
   `cancelled` job (else `409 not_retryable`) whose input is still stored
   (else `410 content_gone`). It admits a new job exactly as a submit would:
   the producer must still be granted the queue, task grants and privacy
   ceilings are re-checked, the model is resolved from the queue's tier
   route with the original model as the request, and the outstanding limit
   applies (`429 outstanding_limit`). The new job copies queue, producer,
   kind, privacy, tier, priority, max attempts and input, has no deadline,
   carries `retry_of` (a new `jobs` column) and the idempotency key
   `retry:<original id>`, so a repeated retry returns the same new job. In
   the same transaction the original and its unacknowledged results are
   acknowledged, and a sensitive original's payloads are deleted, so the
   original no longer counts against the limit the new job is checked
   against. Shadow and judge jobs have no granted queue and are refused
   with `403 queue_not_granted`.
7. **Ack.** `POST /v1/admin/jobs/{id}/ack` acknowledges every unacknowledged
   control result of the job as the producer ack would (no decline, no
   rating). A job with an unacknowledged output, or with nothing to
   acknowledge, is `409 not_ackable`: an output is the producer's to collect.
8. Cancel and ack answer `{id, state}`; retry answers the new job's
   `{id, state, retry_of}`. Each appends an audit row.
9. **Routing.** A route pattern's `*` segments match any one path segment;
   `/v1/admin/jobs/{id}` carries its id in the fourth segment.

### Amendment 2026-10-04 - admin job metrics and running-now filter

An operator needs to see what is being processed now and what each job cost,
without opening its content. All additions are metadata; no route returns a
payload or an output body that it did not return before.

1. **Several states.** `state` on `GET /v1/admin/jobs` is one state or a
   comma-separated list, matching any of them; every listed state must be
   known, else `400 unknown_state`. `state=leased,running,draining` is what
   is running now.
2. **Row fields.** A row also carries the job's `kind`, requested `model`,
   `priority`, `finished`, `deadline`, `lease_node`, `lease_expires`,
   `parent_id` and `preemptions`; the sums over its attempts of `tokens_in`,
   `tokens_out`, `cost_usd` and `wall_s` (null when no attempt reported one,
   so a running attempt adds nothing until it settles); and `last_model`,
   `last_provider`, `last_started` and `last_outcome` of the newest attempt
   by `(started, id)`, running or not.
3. **Detail.** Each of `attempt_details` also carries `wall_s` and
   `cost_usd`. The detail adds `results`, oldest first: `result_id, control,
   detail` (the allowlisted control detail), `executor, usage, rating,
   created, acked`. Never the output body.
4. OpenRouter usage accounting is returned with every completion, and its
   `usage.cost` is already recorded as `cost_usd`. Routes accept `:free`
   endpoints only, so the recorded cost is 0 until a paid rung exists.

### Amendment 2026-10-05 - per-queue daily OpenRouter cap

The free tier's daily request allowance is one number for the whole key, and
the weighted share in `pick_remote` only arbitrates between jobs that are
waiting at the same moment. A queue that submits in bulk therefore spends the
allowance before a queue that submits one job at a time gets a turn.

1. **Cap.** A queue's `openrouter` route may set `daily_cap`, a positive
   integer. Once the queue's attempts recorded with provider `openrouter`
   since 00:00 UTC reach it, its jobs are not leased to the OpenRouter rung for
   the rest of that UTC day; they keep the rest of the ladder. No `daily_cap`
   means no per-queue limit.
2. **Counting.** Only attempts whose provider is recorded count, so up to the
   node's `remote_slots` attempts in flight may overshoot the cap.

### Amendment 2026-10-10 - a cap on the key, not only the queue

A fixed per-queue `daily_cap` left most of the key's allowance unused: with the
bulk queue capped, the key spent well under its daily allowance on most days,
because the other queues rarely need their share.

1. **Key cap.** A queue's `openrouter` route may set `daily_key_cap`, a
   positive integer. Once every queue's attempts recorded with provider
   `openrouter` since 00:00 UTC reach it together, that queue's jobs are not
   leased to the OpenRouter rung for the rest of the UTC day; they keep the rest
   of the ladder. Set below the key's allowance, it lets a bulk queue use
   whatever the others leave while keeping the difference as their reserve.
2. **With `daily_cap`.** Both may be set; either one reached stops the queue.
   Counting and overshoot are as for `daily_cap`.

### Amendment 2026-10-07 - on-demand profiles and the max-lane runner

1. **On-demand profiles.** A task profile with `"on_demand": true` is never
   chosen by a queue's runner route, its fallbacks, a shadow or judge pin, or
   as a task's own profile: it runs only when a task loop asks for it by name,
   `worker tasks --name <node> --profile <name> [--slots K]`. That loop sends
   `profile` in its lease request (`400 unknown_profile` when it names no
   on-demand profile), skips the idle and host checks because the owner started
   it, and exits once a lease comes back empty. It takes unpinned queued
   inference jobs from any queue, rendered as tasks as a runner route renders
   them, ordered by priority, weighted share and age. Privacy is unchanged: the
   job's class must be in the profile's `privacy` and allowed for `runner`
   executors on the asking node's trust. A quota wall rests the profile like any
   runner, which ends the drain.
2. **The `max-lane` runner.** `max-lane-run` (from the separate max-lane
   library) makes one forced-tool call on a Claude subscription's OAuth
   credentials. The worker passes the prompt on stdin and the output schema as
   `--schema <file>`, and reads `answer` and `usage` (`input_tokens`,
   `output_tokens`) from the JSON envelope on stdout. A max-lane profile must
   name its `model`, takes no `input_root`, and must be `on_demand`: it spends
   a subscription the owner releases explicitly. Its wall is the runner's own
   stderr sentence once every account answered HTTP 429; a run that answered is
   never a wall.

### Amendment 2026-10-24 - on-demand tasks and judges

An explicitly requested on-demand profile may also execute queued tasks with no input files, including blind judges pinned as `judge`. Inference comparison pins and other task pins keep their exact executor. The source task profile and the requested profile must both permit the job's privacy class and the asking node; a missing source profile denies the override. A judge cannot use the same provider and model as an answer it is judging. Automatic routes continue to exclude on-demand profiles.

The job retains its original task profile when overridden. Schema version 9 adds nullable `attempts.profile`, recording the selected task profile for concurrency accounting and quota cooldowns. Existing attempts remain readable. A quota wall on the override rests that executor and leaves the original job due for its normal route. Completion still requires the current attempt id, generation and lease holder, and validates the original output schema. Input-bearing tasks stay on their original route.

Runner failure diagnostics log fixed error codes and configured executor metadata only. Raw runner stderr and stdout can contain task content and must never be copied to logs.

The 24-hour sampling expiry also covers shadow members waiting for a split. Internal sampling producers cannot answer a split request, so those members must not keep a comparison group open indefinitely.

`worker tasks --profile <name> --snapshot` limits an on-demand run to jobs created by the command's start time. Its lease requests carry finite, nonnegative `created_before` seconds since the epoch; the coordinator filters creation time before applying candidate limits. New producer work keeps its ordinary routes. A snapshot does not include judges created later; another explicit run can collect those.

### Amendment 2026-10-24 - explicit comparison executor overrides

`worker tasks --profile <name> --override-pins` explicitly permits an on-demand run to execute inference comparison members originally pinned to an Ollama, OpenRouter or runner target. The default remains exact pin enforcement. The API accepts boolean `override_pins` only with an explicit on-demand profile. Profile, node, privacy, cooldown, concurrency, snapshot and fencing checks still apply. Original pins stay on the jobs for provenance; `attempts.profile` records the selected executor profile, an `override_pin` audit row records the node and job at lease time, and result metadata and blind-judge labels name the executor that actually answered. Original-answer markers and other task pins cannot be overridden. Existing self-evaluation exclusions remain in effect, so substitute inference and judging require different executor models.

Codex task runs use `--ephemeral` and `--ignore-user-config`: job prompts and answers must not become persistent session rollouts, and task execution must not load unrelated user plugins, hooks or MCP servers. Prompt-only profiles also disable `shell_tool` and `shell_snapshot`. The explicit model, output schema and read-only sandbox remain in the invocation.

### Amendment 2026-10-24 - agy prompts over stdin

The agy runner sends exactly one newline-delimited `user` message through stdin using `--input-format stream-json --output-format stream-json`. Its plain-answer preface stays inside that message. The stdin pipe closes after the record so the CLI finishes the turn and exits. Prompts never appear in argv, including option-like text and embedded newlines.

Only a terminal `result` event supplies an answer, structured output and cumulative token usage. Step updates and partial response text cannot complete a job. Legacy single-result JSON remains readable for older fixtures and rolling upgrades. The silent-wall heuristic applies only to complete legacy envelopes. An incomplete stream without an explicit wall is `no_output` on exit zero and `runner_failed` on nonzero exit. Runner diagnostics and quota detection read the terminal error and stderr rather than intermediate or successful model prose. Structured output retains priority over response text; schema validation, read-only sandbox flags, disabled slash commands, timeouts and attempt fencing remain unchanged.

### Amendment 2026-10-11 - codex usage from its event stream

`codex exec` runs with `--json`, which prints JSON Lines events on stdout; the
answer still comes from the `-o` last-message file. The attempt's `tokens_in`
and `tokens_out` are the sums of `usage.input_tokens` and
`usage.output_tokens` over every `turn.completed` event (input already counts
the cached part, output the reasoning part); a run in which no turn completed
records no usage, and `cost_usd` stays null because codex prints no price.
With `--json` codex moves its own failures from stderr to `error` and
`turn.failed` events, so a failed run is named (section "fixed error codes")
from stderr followed by those messages; agent messages and warning items are
never read for it.

### Amendment 2026-10-11 - a task prompt is never an argv option

A task prompt is untrusted, so no runner may read it as an option or a
subcommand. codex takes it on stdin (`codex exec -`), as cursor and max-lane
already do: an argv prompt starting with `-` was parsed as codex options able
to lift the read-only sandbox, and one equal to `resume` or `review` ran that
subcommand. agy reads stdin in print mode only as `stream-json`, so its prompt
is joined to the flag as `--print=<prompt>`; agy pre-scans argv for `--help`
and `--version` even as the value of `-p`, never inside a joined value.

### Amendment 2026-10-11 - the drain line names its phase

Section 7 measures cancel-to-quiet "during both prefill and generation", and
the 1c decision reads it from real preemptions. The node therefore streams
`/api/chat` (`stream: true`) and joins the chunks into one answer whose counts
come from the final `done` chunk; a chunk carrying `error`, a line that is not
a JSON object, or a stream ending without `done` is `bad_response`. A cancel
before the first chunk lands in `prefill`, after it in `generation`. Each
drain line reads `drain quiet|failed in <s>s phase=<prefill|generation>
reason=<release reason> at=<UTC ISO 8601>`; every field is a fixed word or a
number, so the line stays content-free. The quiet probe is unchanged.

### Amendment 2026-10-11 - a Linux drain line carries its load

On a headless Linux server `user_active` means the one-minute load exceeded
`max_load`, a load that includes the node's own model. The sampler keeps that
reading in `HostState.load_1m` (None on macOS), and the drain line appends
`load=<1-minute load>` when it is known, so a release can be told apart from
one the node's own model caused.

### Amendment 2026-10-11 - residency changes are logged with their time

`loads_1h` and `unloads_1h` cover a rolling hour, and the coordinator keeps
only a node's latest report, so a day of reloads cannot be summed afterwards.
The node therefore also logs each residency change it sees as `residency
load|unload model=<name> at=<UTC ISO 8601>`; the 1c count of "reloads while
work is queued" matches these lines against the jobs' submit and finish times.

### Amendment 2026-10-11 - a laptop node holds no sleep assertion

A node on an owner's laptop holds no idle-sleep assertion, during an attempt
or otherwise: running only while the owner is idle must not change how the
machine sleeps. When the laptop sleeps mid-attempt, the attempt stops
heartbeating, its lease expires, and the job returns to the queue with a new
generation (section 10, "Leases"), exactly as for any other lost node. A node
that wakes holding the old lease is fenced by its stale generation: the
coordinator rejects its heartbeat and its result (section 6).

### Amendment 2026-10-12 - a local-idle-only node

`active_ok` exempts a queue from the idle requirement on every node, and a
released attempt leaves its model resident for the whole `keep_alive`. On an
owner's workstation that let a 22 GB model and its producer fill swap while the
owner was working. A node may therefore set `local_idle_only: true` (default
false). On such a node the local model never runs while the owner is active,
whatever the queue says:

- the node takes no local lease while idle time is below its threshold;
- every local attempt is released on user input (idle below 10 s), as an
  idle-only attempt is, `active_ok` included;
- while idle time is below the threshold, the node unloads the models it owns
  (`memory.owned`, as for pressure and battery), once per active spell.

Remote and task executors are unaffected: an `active_ok` queue keeps running
through the runner and OpenRouter rungs while the owner works. A server node
leaves the flag off and keeps `active_ok` local work under its load and memory
checks.

### Amendment 2026-10-14 - status shows today's OpenRouter use

A free OpenRouter key's daily allowance can be spent by mid-morning, after
which the remote loop rests until 00:00 UTC; nothing in `status` said so.
`GET /v1/status` now carries `openrouter`: `spent_today` (attempts recorded
with provider `openrouter` since 00:00 UTC, the count the daily caps use),
`key_cap` (the strictest `daily_key_cap` of any queue, or null) and `capped`
(the queues already at their `daily_cap` or `daily_key_cap`). `worker status`
prints it as one line.

### Amendment 2026-10-14 - an unavailable runner is retried after its outage

A charged failure is retried after 30 s, doubling. When a runner reports its
service unavailable (`runner_unavailable`: a 5xx, an overload, a dropped
stream) the outage was seen lasting 5-10 minutes, so a judge spent both of
its attempts inside one outage (21 failed judges from 2026-10-07 to
2026-10-14). A `runner_unavailable` retry now waits at least ten minutes. The
attempt is still charged, so a lasting outage cannot loop a job.

### Amendment 2026-10-14 - agy's prompt asks for a plain answer

agy has no flag that removes its tools, and in print mode a denied tool
request still ends the turn `SUCCESS` with an empty response, which the
worker records as `no_output`. Large prompts drew it most: a clips synthesis
prompt failed on agy in 282 of 341 attempts while short prompts on the same
model answered. Every agy prompt now opens with one line asking for a plain
answer from the prompt alone, without tools, commands or files. The posture
flags are unchanged: a tool request is still denied, never approved.

### Amendment 2026-10-14 - a pinned remote job asks its own model only

A shadow member pinned to an OpenRouter model was sent with its queue's
`fallbacks` as OpenRouter's `models` list, so when the pinned model was gone
(a free model withdrawn on about 2026-10-05) another model answered and the
member was judged under the wrong label. A lease now carries `pinned`, true
for a shadow member or a judge, and a pinned OpenRouter request names only
its own model. A withdrawn pinned model therefore fails the member, which is
the signal to drop the target.

### Amendment 2026-11-05 - the claude runner and per-profile environment

1. **The `claude` runner.** A profile with `"runner": "claude"` runs the
   Claude Code CLI in print mode on the subscription login of whatever
   configuration directory its environment names: `claude -p --model <model>
   --output-format json --tools "" --strict-mcp-config --setting-sources ""
   --no-session-persistence`, plus `--json-schema <schema JSON>` when the task
   has an output schema. No tools, no MCP servers, no settings (so no hooks or
   plugins) and no session file; the prompt goes on stdin. A claude profile
   must name its `model` and takes no `input_root`. The answer is the
   envelope's `structured_output` (serialized as JSON) or else its `result`,
   unless `is_error` is true; usage is the envelope's `input_tokens` and
   `output_tokens`. Its wall is the CLI's own limit sentence, or an envelope
   with `api_error_status` 429, and a run that answered is never a wall.
   Unlike max-lane it is not on demand: it is an ordinary route or fallback
   rung, because it goes through the official CLI rather than reusing OAuth
   credentials outside it.
2. **Per-profile environment.** A profile may carry `env`, an object of string
   variables set in the runner's environment after `env_unset` is applied.
   Values are taken literally; a leading `~/` expands to the home directory.
   It exists to select a runner's account (for claude, `CLAUDE_CONFIG_DIR`),
   never to carry a credential.

### Amendment 2026-11-05 - the task loop admits work on an unreadable host

The task loop's runners are CLIs talking to remote models, so its host check
only protects the battery and tells the coordinator whether the user is
active. Under sustained load `ioreg` and `pmset` time out on every sample, and
treating that as busy stopped every runner queue for hours while nothing on
the machine was at risk (2026-11-05, load 60-110). The task loop now reads an
unreadable idle time as an active user, so only `active_ok` queues are leased,
and an unreadable power source as mains: only a reading that says battery
stops admission. Memory pressure stays ignored. The inference node keeps the
section 7 rule, an unreadable signal is busy.

### Amendment 2026-11-05 - OpenRouter's free router counts as a free endpoint

OpenRouter retires and renames `:free` models every few weeks, and each change
left a route failing with 404 until someone edited the configuration
(`nemotron-3-super-120b-a12b:free` on 2026-11-05, `qwen3.8-27b:free` on
2026-10-12). A route, a fallback or a shadow target may now also name
`openrouter/free`, the router that picks among the free models that support the
request's parameters and is priced at zero. Any other id still has to end in
`:free`. The attempt records the model that answered, so quality and cost stay
attributed to a real model.

### Amendment 2026-11-05 - the task loop runs at standard priority

The task loop and the inference node used to share `ProcessType` Background.
The node keeps it. The task loop's runners inherit the class, and on a host
at load 120-170 a background `claude -p` got about one CPU-second in fifteen
minutes and timed out, while the same call at standard priority answered in
four seconds (2026-11-05). The runners are network clients that use little CPU
themselves, so the task loop now runs as `Standard`.

### Amendment 2026-11-23 - the engine moves to Go

Decision 4.3 changes in one word: the engine is Go, not Python. Everything else
in it stands: SQLite in WAL mode, the HTTP API, one pull-based node per machine.
The reasons are a single static binary per machine instead of an interpreter and
a virtual environment on every node, cancellation and deadlines carried by
`context` through every lease, heartbeat and executor call instead of threads
and flags, and a node whose idle footprint is a few megabytes.

Contract v1 does not change, and is what makes the move safe: the two
implementations are interchangeable on either side of it.

- The port goes component by component, each one replacing its Python
  counterpart only when it passes the same scenarios: the contract types and
  the producer client, then the inference node, the remote and task loops, the
  coordinator, and last the CLI. Until the coordinator moves, Go nodes talk to
  the Python coordinator.
- The Go coordinator opens the same database and applies the same numbered
  migrations; no data is converted. A migration already applied is never
  rewritten.
- Python code is deleted in the commit that makes its Go replacement the one
  the launchd templates start, never before.
- Behaviour is ported, not redesigned. A difference found on the way is either
  a bug fixed on both sides or its own amendment.

Layout: one module at the repository root, `cmd/worker` for the binary and
everything else under `internal/`, one package per component of section 5.

Section 14's gates become, for Go code, `codeality-go gate`: gofumpt and gci,
`go mod tidy`, golangci-lint under the strict shipped configuration, one
exported unit per file named after it (at most 200 lines), duplicates,
`go test -race -shuffle=on` with the coverage floor, and govulncheck. The fake
clock, the simulated host state and the fake Ollama and OpenRouter servers are
ported with the scenarios that use them. The contract fixtures are decoded by
the Go types with unknown fields refused, so a field added on one side fails
the other's tests.

### Amendment 2026-12-22 - a model its runner no longer serves rests like a wall

A CLI update withdrew the models several profiles named. Every attempt ended
`runner_failed` in about two seconds, the attempts were charged, and 56 jobs
failed without reaching their configured fallbacks (2026-12-15 to 2026-12-21).
A runner that says it does not know the model now ends `unknown_model`. The
coordinator settles it as it settles `quota_wall`: the `runner:model` key rests
for the runner's cooldown, the attempt is not charged, and the job is leased to
its next fallback. With no fallback the job waits and the model is tried again
once per cooldown, so correcting the profile releases it. An `unknown_model`
from a local or remote endpoint still charges the attempt. The node logs the
code with the runner and model names, as for `runner_failed`.

### Amendment 2026-12-24 - a runner's rate limit rests its model for five minutes

A runner that ended `rate_limited` was requeued uncharged and due at once, and
the task loop asked for work again without resting, so the same job was leased
to the same runner in a tight loop while the provider was refusing it. The
coordinator now settles a runner's `rate_limited` as it settles `quota_wall`,
with a fixed rest of five minutes in place of the runner's cooldown: the
`runner:model` key rests, the attempt is not charged, and the job goes to its
next fallback or waits. The slot that met the limit rests before its next lease,
and an on-demand drain stops on it. `rate_limited` from OpenRouter is unchanged:
the job is due at once and the remote loop rests.

### Amendment 2026-12-24 - an administrator can clear one cooldown

A cooldown only ever grew, so a wrong wall reading could only be undone by
editing the database. `POST /v1/admin/cooldowns/{key}/clear` (and
`worker clear-cooldown KEY`) removes one key, `runner` or `runner:model` as
`worker status` prints it, or answers `404 not_found`. The same transaction
makes every queued job that a wall, a rate limit or an unknown model parked due
again: a job whose runner still rests is not leased, so the release is safe. It
also writes a `clear_cooldown` audit row, whose `job_id` holds the cooldown key
and whose class is empty. A quota probe that still reads a spent quota rests the
runner again.

### Amendment 2026-12-24 - a loop that keeps failing the same way rests

Retry backoff is per job, so one missing binary, unpulled model or failing
endpoint failed a whole queue within minutes. Each node, remote and task loop
now counts the different jobs that failed in a row with one error code. The
third rests that loop for 5 minutes, and each further one doubles the rest up to
30 minutes. A success or another code restarts the count. Meanwhile the node reports
`failure_backoff`, and an on-demand drain ends.

Not counted: a preempted or fenced attempt; codes with a rest of their own
(`transport_error` on the node, `rate_limited`, `quota_wall`, `unknown_model`
from a runner); and faults of the job itself (`http_400`, `http_413`,
`http_422`, the `input_*` codes,
`inputs_not_allowed`, and `node_error` on the node and remote loops, which is an
input that cannot be sent).

`runner_auth` is read from the runner's messages and may be wrong, so it still
charges the attempt, and the first one rests only its `runner:model` key for the
runner's cooldown. When the runner's previous attempt, of another job, ended the
same way, the whole runner rests: every model it serves would fail until a
person signs it in again. After signing in, `worker clear-cooldown RUNNER` ends the rest early.

### Amendment 2026-12-24 - a restart gives live attempts one more lease

Executors keep working while the coordinator is down. An outage longer than the
lease TTL used to charge every attempt in flight at the first sweep after the
start, and to discard its finished work. The coordinator now extends every live
lease to at least one TTL from its start, before it serves or sweeps. An
executor that is still there heartbeats within that time; one that is gone loses
its lease one TTL later than before.

### Amendment 2026-12-24 - a finished answer survives a failing coordinator

An executor holds a completion and retries it before its next lease not only
when the coordinator is unreachable, but also when it answers `429` or a `5xx`.
Any other answer settles it; a report the coordinator keeps failing on ends with
its lease, whose expiry answers `409`.

`max_payload_bytes` bounds a completion too. An executor reports a larger one as
`failed` with `output_too_large`, without the answer and with its usage, and does
the same when the coordinator answers `413`. The attempt is charged like any
other failure, and the code does not count towards a loop's rest.

### Amendment 2026-12-24 - a codex wall is read from codex's own messages

With `--json` codex prints model messages and tool output on stdout too, and
either may quote the wall sentence from the material it was given. A codex wall
is now read only from stderr and the `error` and `turn.failed` events, and a run
that answered is never one.

### Amendment 2026-12-24 - redaction covers environment files and request headers

The credential patterns also match a label that ends a longer name
(`DB_PASSWORD=`, `SECRET_KEY=`), a PGP private key block, a private key block cut
before its end line (redacted to the end of the text), `Authorization: Basic`,
`Cookie:` and `Set-Cookie:` values, and the token prefixes of more vendors. A
cookie that is a cleanly quoted JSON or Python value ends at its quote; any other
cookie header is masked to the end of its line.

### Amendment 2026-12-24 - bounds on configuration, requests, leases and runner output

- Loading refuses a profile `timeout_s` outside 0 (exclusive) to 86400 and a
  runner `cooldown_s` outside 0 (exclusive) to 40 days, the longest wall a node
  may report.
- The API authenticates a request and checks its route and role before it reads
  the body, so a refused principal gets `401`, `403` or `404` whatever it sends.
- `lease_expires` comes from a clock read once the write lock is held, so the
  wait for the lock no longer shortens a lease. A heartbeat never moves it back.
- A task executor reads at most the last 64 MiB of a runner's stdout, stderr and
  answer file.

### Amendment 2026-12-24 - lost and unreadable payloads settle one job, not a sweep

The two database files commit separately, so a crash can leave a `succeeded` job
without its output. At start the coordinator turns such an unacknowledged job
into `failed` with `payload_lost`, as it already does for a non-terminal job
without its input. A judge whose stored verdict cannot be read settles the same
way, and a comparison with an unreadable input or answer gets no judge.

Each sweeper pass runs lease expiry, shadow groups, retention and file
protection independently: a failing step is logged and does not stop the rest.

### Amendment 2026-12-24 - no step of an attempt outlasts its lease

A lease lasts 60 seconds and one heartbeat may take 30. Between two heartbeats
the inference node therefore gives an unload 20 seconds and a host sample 15, and
a command that ended gets one second to close its output. A reader cut short
counts as unreadable.

### Amendment 2026-12-24 - a killed executor leaves nothing running

Each task attempt works in its own locked directory under one private root in
the temporary directory, and records its runner's process group and start time.
The lock ends with the executor. When a task executor starts, it deletes every
directory nobody holds, after killing the recorded runner. It kills only a group
whose leader started at the recorded time, since the system reuses process ids;
a helper that outlived its leader there is left alone. A root that is not the
user's own private directory is refused, and tasks fail with `node_error`.

When a runner ends normally, whatever is left of its process group is killed.

### Amendment 2026-12-24 - uncharged hand-backs have a ceiling

A job handed back uncharged (`rate_limited`, `node_shutdown`, or an unpinned
inference job's `no_output`) is still due at once. After more than
`max_uncharged_requeues` such attempts (default 100) each further one is charged
like a failure, with its backoff, so a job that keeps coming back ends.

### Amendment 2026-12-24 - token revocation and credential file modes

`worker token revoke --name NAME` removes a principal and its token file on the
coordinator's machine. The token stops authenticating at once; a lease its node
still holds expires and is charged like any lost lease. The commands refuse a
token or OpenRouter key file that its group or other users can read.

### Amendment 2026-12-24 - what a remote call may cost and carry

- The remote loop sends the `role` and the redacted `content` of each message
  and drops every other key.
- A lease whose model or fallbacks are not free ends `model_not_free` before
  anything is sent. An answer that reports a cost above zero is delivered, logged
  as `cost_reported`, and rests every slot for an hour.
- A node's slots share one pace: one call every 3.1 seconds together, and a
  `rate_limited` answer to one rests them all. `remote_slots` is at most 16.
- A queue's `openrouter` route may set `max_tokens`. A longer answer is cut
  there and delivered as it is; one that must match a schema then fails it.
- An attempt leased to the OpenRouter rung records its provider when it is
  leased, so calls in flight and calls whose executor was lost count against
  `daily_cap` and `daily_key_cap`. This replaces the overshoot allowed on
  2026-10-05.
- `coordinator_url` must be `https`, or `http` on a loopback host. An executor
  follows no redirect.

### Amendment 2026-12-24 - what a backup, a log file and a runner may give away

- Schema version 11: `jobs.payload_hash` holds the HMAC of the content hash,
  after a mark that names the key. The key is random and lives in the payload
  file, which is never backed up, so a backup cannot confirm a guess of what a
  job said. Migration rewrites the plain hashes, and both files zero the space
  they free. After a restore the old hashes have no key; a repeated idempotency
  key then returns its job without comparing the content.
- Every sweep checkpoints the payload file, so content deleted by an ack or a
  cancel leaves the write-ahead log within about a minute.
- A runner does not inherit provider API keys (Anthropic, OpenAI, Codex, Gemini,
  Google, OpenRouter) or `SYNTOPICA_DATA`. A profile keeps one by naming it in
  `env_keep`; `env_unset` and `env` apply as before.

### Amendment 2026-12-24 - commits reach the disk on macOS

The SQLite driver calls plain `fsync` on macOS, as SQLite does by default, and
that leaves data in the drive's cache. The store sets `fullfsync`, which makes
commits and checkpoints use `F_FULLFSYNC`. A commit then took about 14 ms instead
of 0.1 ms on one laptop. The setting has no effect on Linux.

### Amendment 2026-12-24 - a store belongs to its newest binary

- A store migrated by a newer worker is refused, by `serve` with a message that
  says so, instead of being opened and marked with the older version. Going back
  to an older binary therefore needs a store from before the upgrade.
- `worker backup` copies the metadata at the version it has. Only `serve`
  migrates, so a backup taken by a newer binary changes nothing under a running
  coordinator.

### Amendment 2026-12-24 - what a job schema may cost

- A `schema` or `output_schema` that does not compile, or that needs a resource
  outside itself, is refused at submission with `bad_input`. Before, the job ran
  and failed `schema_violation` after its last attempt.
- So is one with more than 10,000 JSON values or 100 levels of nesting, since
  compiling time grows much faster than size, and one with `$dynamicRef` or
  `$recursiveRef`, whose cost cannot be known beforehand.
- Checking an answer may take one second. References can double the work at every
  level, and the check runs while the store is held. An answer cut short is a
  schema violation without a path.
- Numbers are compared exactly, so one of more than 100 characters or with an
  exponent beyond 400 is refused in a schema and is a violation in an answer.

### Amendment 2026-12-24 - a task keeps its own profile

This replaces "the job then keeps that profile" in the fallback section of
2026-09-30. A task that runs under a fallback keeps the profile it was submitted
with; the attempt records the one that ran, and a wall is charged to that one. The
next lease tries the task's own profile first, so a wall on the fallback no longer
holds a task whose primary runner has rested. Quality and rating reports name the
profile that ran when a runner reports no model.

### Amendment 2026-12-24 - the candidate limit counts jobs that share a fate

The limit of 200 jobs applied to each queue, so 200 jobs that no node could take
hid every job behind them. It now applies to each group of jobs in a queue that
have the same kind, model, privacy class, pin, excluded providers, parking and
last error: what decides whether a node may take them, apart from their age.

### Amendment 2026-12-24 - calls, polls and split requests that could stay open

- A local model call may take two hours in all, besides the 30 minutes of
  silence. A model stuck in a loop is never silent. The node then drains the
  server and reports `failed` with `timeout`, which charges the attempt.
- Stopping the coordinator ends its long polls with an empty answer instead of
  waiting for the grace period and cutting every connection.
- Cancelling a job acknowledges its open split request, so the producer is no
  longer asked to split work it has withdrawn.
- `worker run` acknowledges a result after printing it. When it cannot be
  printed, it stays available to the producer.

### Amendment 2026-12-24 - configuration that cannot work is refused

- `ollama_url` must be on a loopback host, or empty for a node without a model
  server. Every privacy class trusts the local executor because content stays on
  its node.
- A limit that would stop the work it limits, or a negative duration or size, is
  refused at load. `max_outstanding: 0` stays valid and closes a queue to new
  jobs; `max_uncharged_requeues: 0` charges every requeue.

### Amendment 2026-12-24 - after a restore

- A payload whose job or result is no longer in the metadata is deleted by the
  retention sweep once it has been in that state for seven days. The day it was
  first seen is kept in the payload file, so restoring other metadata does not
  reset it, and a job that comes back is forgotten as an orphan. This needs
  store version 12.
- Metadata without any job deletes no payload and starts the seven days again:
  it is more likely a lost or misplaced file. Restore the right metadata within
  seven days of the first job submitted to the wrong one.
- `results.seq` goes back with the metadata, so new results may repeat numbers
  a producer has already seen. A producer that keeps `after` must set it back to
  0 after a restore; results it has acknowledged are not listed again unless the
  backup is older than the acknowledgement.

### Amendment 2026-12-24 - resident models and lost calls

- `free_gb` is the node's budget minus the cold footprint of every resident
  model in the configuration, not only the first. A model outside it has no known
  footprint and is not subtracted; host pressure still ends the attempt.
- A local call that ends in `transport_error` drains the server before it is
  reported, as a release does, because the server may still be working on it. A
  drain that fails while the server still answers blocks the node with
  `drain_failed`; the transport backoff applies either way.

### Amendment 2026-12-24 - a revoked node stops, and remote answers are bounded

- A heartbeat answered with 401 or 403 ends the attempt like a 409: the node, task
  and remote loops cancel the work and report nothing, and the lease expires.
  Before, a node whose token had been revoked or replaced worked on until the end
  and its result was then refused.
- At most 16 MiB of an OpenRouter answer are read. A longer one is `bad_response`.

### Amendment 2026-12-24 - shadow copies keep the job's exclusions

A job's `requirements.exclude_providers` also binds its shadow group. Targets of
an excluded provider are skipped, no group opens when the judge's runner is
excluded, and the copies and the judge store the exclusions, so neither a pin
override nor a configuration change after the group opened can send the content
to an excluded provider.

### Amendment 2026-12-24 - every loop uses the node's `coordinator_url`

The task and remote loops reach the coordinator through the node's own
`coordinator_url`, as the node loop does. Before, they used the listen address,
which on a node behind a forward is a port of that node, and sent the node's
token there.

### Amendment 2026-12-24 - a task's privacy is checked again at lease time

A queued task runs only under a profile that accepts its privacy class as
configured when it is leased. After the owner narrows a profile's `privacy`,
tasks already queued under it wait for a fallback that still accepts their
class, or expire.

### Amendment 2026-12-24 - an unreadable input ends its own job only

A stored input that cannot be read is treated like a lost one wherever a job is
leased or completed: that job fails with `payload_lost`. Retrying one answers
`content_gone`. Before, every lease
request that reached it was refused with an error.

### Amendment 2026-12-24 - an empty answer ends an on-demand profile's turn

An unpinned inference job that an on-demand profile answered with nothing is
still handed back uncharged, but it is due after 15 minutes instead of at once.
The drain that took it asks for the next job straight away and would otherwise
lease the same job until `max_uncharged_requeues`.

### Amendment 2026-12-24 - a probed quota rest lasts at most 35 days

The task loop reports a reset further ahead as 35 days from now. The coordinator
refuses a whole report over one rest beyond 40 days, so one provider's distant
reset kept every other spent runner from resting.

### Amendment 2026-12-24 - what counts as a cursor answer

`text` is cursor's whole `result`, and `json` is that result when it is one JSON
document (a surrounding code fence is allowed), else the last balanced object in
it. When the task has an output schema and its answer is narrated, `text` is that
object too. Before, an answer without a schema that mentioned an object was
reduced to it, and an array of objects to its last element.

### Amendment 2026-12-24 - a runner's answer is reported as UTF-8

Bytes of a runner's answer that are not UTF-8 are replaced by U+FFFD before it
is reported. The coordinator refuses a body that is not UTF-8, so one stray byte
lost the answer and charged the attempt as a lost lease.

### Amendment 2026-12-24 - an unusable answer moves a job to the next executor

This replaces the rule that a runner rung is skipped after `no_output`.

An answer is unusable when it is empty (`no_output`), breaks the job's schema
(`schema_violation`) or could not be made because the prompt does not fit the
local model (`context_too_small`). For six hours after one, that executor kind (local model,
OpenRouter or runners) leaves the unpinned inference job to a kind of its
queue's ladder that has not failed it this way and can take it now on some
configured node: not excluded by the job, allowed for its class, no runner
cooldown, the runner route's `after_s` passed, no OpenRouter cap reached and a
key on the node, or a local model within the node's memory budget. Nor does the
local model hold a young job for OpenRouter when no node has a key. A runner that is only busy still counts.
When none is left, every kind may try again, so a job with one possible executor
keeps retrying there.

An empty answer is still uncharged only when a runner gave it to an unpinned
inference job and another such kind is left. The local model and OpenRouter now
report `no_output` too, and that is charged with the usual backoff, since each
costs time or a daily request. Before, their empty answers were delivered as
`succeeded`.

An error OpenRouter reports inside a 200, for the call or for its choice, is
never an answer, even with partial text: `rate_limited` for a 429, else
`bad_response`.

### Amendment 2026-12-24 - an empty answer rests the profile, not the job

This replaces the 15-minute wait of "an empty answer ends an on-demand
profile's turn". The job is due at once for every other executor. The on-demand
profile that answered it with nothing is not offered it again for 15 minutes.

### Amendment 2026-12-24 - only a corrupt input is lost

A stored input that decodes but that a runner prompt cannot be made of stays
queued for the other executors. Only an input that cannot be decoded ends its
job with `payload_lost`, which also deletes the job's payloads.

### Amendment 2026-12-24 - a narrated array

For a runner that narrates, under a schema whose `type` is `array`, `json` is
the last balanced array of the answer, else its last object. The search gives up
after reading 64 MiB of text that does not parse.

### Amendment 2026-12-24 - held completions, denied inputs and cooling

- Every loop retries its held completions at the start of each iteration, before
  any reason to rest, so a finished answer does not outlive its lease on battery
  or under memory pressure.
- The worker's state directory is recognised by file identity, whatever the
  spelling of an entry's path.
- A failed agy run is classified from the error in its final result as well as
  from stderr.
- `cooling_until` counts only the profiles that accept the job's class.

### Amendment 2026-12-24 - configuration is read strictly

A key at any level that the engine does not know, or a class in `privacy` that
section 8 does not define, is refused by name. Defaults are often the wider
setting, so a misspelled restriction must not pass. An older engine therefore
refuses a file with a newer key: upgrade every machine first. A reload that is
refused keeps the last good configuration, as before.

Model names are compared as Ollama compares them: without letter case, and
without a tag meaning `latest`. The node reports and unloads a resident model
under its configured name.

`min_free_pct` and `max_load` apply to the next sample after a reload. Only
`listen`, `coordinator_url`, `openrouter_key_file`, `task_slots` and
`remote_slots` need a restart. An on-demand drain keeps the configuration it
started with.

### Amendment 2026-12-24 - requirements are honoured or refused

`min_context` passes over a local model configured with a smaller `num_ctx`,
tier models included, and refuses the submit with `context_too_small` when none
is left. `capability` is informative. A task that lists `exclude_providers` is
refused with `exclusions_not_supported`.

### Amendment 2026-12-24 - wall reports, retries, waiting and backups

- A wall report's rest for a key the coordinator's configuration lacks is
  ignored; the others apply. A malformed value still refuses the report.
- A repeated retry of a job finds its copy before it reads the original's input,
  which the first retry may have deleted. The copy of an inference job keeps its
  model while that is configured, since `min_context` is not stored.
- `worker run` polls again after an unanswered poll or a 5xx until `--wait` ends,
  then exits 4. The producer and admin commands refuse redirects.
- `worker backup --daily [--keep N] DIR` writes the day's file and removes its
  oldest beyond N (default 14). A launchd template runs it once a day.
- Section 13 no longer promises a `queue` command, database busy time or
  headroom per account, which were never built.

### Amendment 2026-12-24 - a prompt is never cut to fit

Requests to Ollama carry `truncate: false`. Without it Ollama drops the start of
a prompt longer than `num_ctx` and answers the rest, which was delivered as
`succeeded`; measured with 0.34.4, 2017 tokens became 258. It now refuses, and
the attempt fails with `context_too_small`, which is charged and moves the job to
another executor as an unusable answer does. `shift` is left at its default: an
answer that outgrows the window may still lose the start of the context.
