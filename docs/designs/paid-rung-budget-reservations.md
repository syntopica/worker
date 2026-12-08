# Design: paid rung with budget reservations

Status: proposal, 2026-12-08. Not implemented and not to be implemented
until the owner sets an explicit dollar cap (decision of 2026-10-11: the
budget stays $0 and the paid rung inactive). Covers the open backlog item
"Paid rung with budget reservations: deferred until the owner sets a dollar
cap (budget stays $0)". The purpose of writing it now is that the day a cap
is named, the remaining work is implementation, and that the invariants the
free rung must keep in the meantime are written down.

Spec references: section 8 (cost ladder rung 5; "Paid budget is reserved
atomically before dispatch, and actual usage is settled afterwards, failed
and cancelled calls included"), the amendment "2026-09-30 - phase 2b" and the
amendment "2026-10-01 - OpenRouter fallback models".

## 1. What exists today

- `internal/config/parse_open_router.go` refuses any route model or fallback
  that is not a `:free` id. This is the only thing that keeps spend at zero:
  the request itself carries no price ceiling.
- `internal/remote/request_body.go` builds the chat-completions body with
  `model`, optional `models`, `temperature`, `response_format` and
  `provider.zdr`. It sets no `max_tokens` and no `provider.max_price`.
- `internal/remote/open_router.go` reads `usage.cost` from the answer and the
  attempt stores it (`attempts.cost_usd`, `internal/jobs/sql/end_attempt.sql`).
  Nothing compares it with a limit; `worker costs` only reports it.
- Daily request caps exist per queue and per key (`DailyCap`, `DailyKeyCap`,
  `internal/policy/capped_queues.go`), counted from finished and running
  attempts inside the lease transaction (`internal/jobs/lease_job.go`). They
  count requests, not dollars.
- Leases are minted inside one immediate write transaction
  (`internal/store/connector.go`: `_txlock=immediate`), which is where an
  atomic reservation belongs.

## 2. Goals and non-goals

Goals:

1. A hard dollar ceiling that cannot be exceeded by concurrency, retries,
   crashes, lost completions, a second remote loop or a provider that
   answers with a more expensive model than asked.
2. Default behaviour unchanged: with no budget configured the paid rung does
   not exist and paid ids stay refused at load.
3. Spend is visible before it happens (reserved) and after (settled), per
   queue and per day.

Non-goals: paid subscription runners (their cost is the subscription),
per-producer budgets, currency other than USD, automatic top-ups.

## 3. Configuration

```json
{
  "budget": {
    "usd_per_day": 1.00,
    "usd_per_month": 10.00
  },
  "queues": {
    "<queue>": {
      "paid": {
        "budget_usd_per_day": 0.25,
        "after_s": 3600,
        "max_output_tokens": 2000,
        "models": {
          "<local model>": {
            "id": "<provider/model>",
            "usd_per_mtok_in": 0.10,
            "usd_per_mtok_out": 0.40
          }
        }
      }
    }
  }
}
```

Load rules:

- `paid` is refused unless the top-level `budget` exists with both caps
  positive. An absent or zero budget means no paid rung, never "unlimited".
- Every paid model carries its own price ceiling. The engine does not fetch
  prices: the configured price is the maximum the owner accepts, and it is
  sent to the provider as a hard limit (section 5).
- `max_output_tokens` is required and positive.
- `after_s` is required: a job reaches the paid rung only after the free
  rungs had that long.
- The privacy class must allow the `openrouter` executor exactly as for the
  free rung; the paid rung adds no permission.
- A queue's `budget_usd_per_day` may not exceed the global daily cap.

## 4. Store

One new table and no change to existing columns (forward-only migration, new
store version):

```sql
CREATE TABLE budget_reservations (
  attempt_id TEXT PRIMARY KEY,
  job_id     TEXT NOT NULL,
  queue      TEXT NOT NULL,
  day        TEXT NOT NULL,      -- UTC day of the reservation
  month      TEXT NOT NULL,      -- UTC month
  reserved   REAL NOT NULL,      -- worst case, USD
  settled    REAL,               -- NULL while the attempt is open
  created    REAL NOT NULL
);
CREATE INDEX budget_reservations_day ON budget_reservations(day, queue);
```

Committed spend for a window is `sum(coalesce(settled, reserved))`. An open
reservation counts at its worst case, so the ceiling holds while calls are in
flight.

## 5. Flow

### 5.1 Reserve, inside the lease transaction

In `mintLease`, when the candidate was picked for the paid rung:

1. `worst = (input_token_estimate * in_price + max_output_tokens * out_price) / 1e6`.
   The input estimate is `ceil(len(input bytes) / 2)`: deliberately high (two
   bytes per token), so a tokenizer difference cannot under-reserve.
2. Read committed spend for the queue's day, the global day and the global
   month. If `committed + worst` exceeds any of the three, the candidate is
   not eligible for the paid rung in this lease (it stays queued for the free
   rungs). Nothing is written.
3. Otherwise insert the reservation row and mint the lease, in the same
   transaction. Two concurrent remote slots cannot both pass: the write
   transaction is serialized.

The lease carries `max_output_tokens` and the two prices to the node.

### 5.2 Call, on the node

The request body adds, for a paid lease only:

- `max_tokens: <max_output_tokens>`;
- `provider.max_price: {"prompt": <in>, "completion": <out>}` so the provider
  refuses to route to a dearer endpoint;
- no `models` fallback list unless every fallback has a configured price at
  or below the primary's; the simplest first version sends none.

The node refuses an answer whose reported model is not the requested id (or a
listed fallback) with the fixed code `model_mismatch`. The reported cost is
still sent so that it is settled.

### 5.3 Settle

In `CompleteAttempt`, in the same transaction that ends the attempt:

- reported cost present: `settled = cost`;
- no cost reported (failure before the provider answered, `transport_error`,
  `rate_limited`, `node_shutdown`): `settled = 0` only for codes that prove no
  request was accepted by the provider (`rate_limited`, a refused 4xx);
  otherwise `settled = reserved`. An ambiguous loss is charged in full.
- `settled > reserved` is recorded as it is, logs the fixed code
  `budget_overrun` with the two numbers, and closes the paid rung for the day
  (section 5.5).

### 5.4 Attempts that never complete

`ExpireLeases` settles the reservation of an expired paid attempt at
`reserved`. A stale completion that arrives later is fenced out as today and
does not reopen the reservation. This is the conservative reading of "failed
and cancelled calls included": the money may have been spent, so it counts.

### 5.5 Circuit breaker

A row in the existing cooldown mechanism under a fixed key (`budget:paid`)
rests the paid rung until the next UTC day when any of these happens: a
`budget_overrun`, a `model_mismatch`, or three consecutive paid attempts
settled at `reserved` for lack of a reported cost.

## 6. Invariants

1. `sum(coalesce(settled, reserved))` over a UTC day never exceeds the day
   cap by more than one attempt's overrun, and an overrun closes the rung.
2. No request leaves the node for a paid model without a reservation row
   committed before the lease was sent.
3. A lease retry, a duplicate completion and a coordinator restart never
   create a second reservation for one attempt (primary key on attempt id).
4. Removing `budget` from the configuration closes the rung at the next
   config reload; open reservations still settle.
5. Privacy never relaxes: the paid rung is filtered by the same
   `PrivacyAllows` check as the free rung.

## 7. Observability

- `worker costs` adds reserved and settled dollars per day and queue, and the
  remaining headroom against each cap.
- `GET /v1/status` adds `budget`: caps, committed today and this month, open
  reservations, and whether the rung is resting and why (fixed codes).
- Nothing content-bearing: amounts, queue names, fixed codes.

## 8. Tests

- Two leases racing for the last dollar: exactly one gets the paid rung.
- Reservation settled at cost, at zero and at `reserved` for each outcome
  code; expiry settles at `reserved`; a stale completion changes nothing.
- A config without `budget` refuses `paid`; a zero cap refuses it.
- Day and month rollover at the UTC boundary.
- `settled > reserved` rests the rung.
- The request body carries `max_tokens` and `provider.max_price` for a paid
  lease and neither changes for a free lease.

## 9. Work the free rung should get regardless

These do not need a budget and are worth doing before any paid rung, because
they bound the free rung against the same failure modes. They are tracked as
findings in `docs/audits/review-2026-12-08.md`, not here.

## 10. Decisions the owner must make

- D1. The daily and monthly dollar caps. Without them nothing here is built.
- D2. Which queues may spend, and each queue's share.
- D3. Whether an ambiguous loss is charged in full (proposed) or at zero.
- D4. Whether paid fallbacks are allowed at all in the first version
  (proposed: no).

## 11. Work breakdown once unblocked

1. Spec amendment with the rules of sections 3 to 6.
2. `internal/config`: `budget`, `queues.<q>.paid`, load checks.
3. `internal/store`: reservation table, version bump.
4. `internal/policy`: paid candidate eligibility after `after_s`.
5. `internal/jobs`: reserve in `mintLease`, settle in `CompleteAttempt` and
   `ExpireLeases`, circuit breaker.
6. `internal/remote`: `max_tokens`, `provider.max_price`, `model_mismatch`.
7. `costs` and `status` output.
