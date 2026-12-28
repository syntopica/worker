# Worker contract v1

Producers talk to the coordinator over HTTP with JSON bodies and a bearer token. The fixtures in `fixtures/` give canonical examples with placeholder values. Shell scripts can use `worker submit` or `worker run`; other producers can call the routes below from their own HTTP clients.

## Routes

| Method | Path | Caller | Purpose |
| --- | --- | --- | --- |
| POST | `/v1/jobs` | producer | Submit a job. 201 when new, 200 when the idempotency key matched. |
| GET | `/v1/jobs/{id}` | producer | Job state and its latest unacknowledged result. |
| POST | `/v1/jobs/{id}/cancel` | producer | Cancel a job. |
| POST | `/v1/jobs/{id}/ack` | producer | Acknowledge a result, or decline a `split_requested`. May carry `rating`. |
| GET | `/v1/results` | producer | Unacknowledged results of a queue (`queue`, `after`, `limit`, `wait`). |
| POST | `/v1/leases` | node | Ask for work. 200 with a lease, 204 when nothing is eligible. |
| POST | `/v1/attempts/{id}/heartbeat` | node | Extend a lease. |
| POST | `/v1/attempts/{id}/complete` | node | Report the outcome of an attempt. |
| POST | `/v1/nodes/{name}/report` | node | Report host state. |
| POST | `/v1/nodes/{name}/walls` | node | Report spent runner quota: a runner or `runner:model` name to the reset time in epoch seconds, at most 40 days ahead. |
| GET | `/v1/status` | admin | Queue and node status. |
| GET | `/v1/activity` | admin | Finished attempts, wall time and tokens in time buckets (`hours`, 1 to 168). |
| GET | `/v1/costs` | admin | Attempts, tokens, cost and wall time by day, provider and queue (`days`). |
| GET | `/v1/quality` | admin | Outcomes and producer ratings by queue, tier, provider and model (`days`). |
| GET | `/v1/admin/jobs` | admin | Jobs of every producer, newest first (`queue`, `state` - one or a comma-separated list, `producer`, `before`, `limit` up to 100); `{jobs, next}`, metadata with attempt token, cost and wall totals and the newest attempt's model. |
| GET | `/v1/admin/jobs/{id}` | admin | One job's metadata, `attempt_details` (with `wall_s` and `cost_usd`), `results` (control, detail, executor, usage, rating; never the output), `has_input` and `has_output`. |
| GET | `/v1/admin/jobs/{id}/content` | admin | `{input, output}`; a `personal`, `mail` or `secret` job needs `X-Worker-Reveal: <class>`, and the read is audited. |
| POST | `/v1/admin/jobs/{id}/cancel` | admin | Cancel any producer's job; `{id, state}`. |
| POST | `/v1/admin/jobs/{id}/retry` | admin | Admit a copy of a `failed`, `expired` or `cancelled` job as a submit would and acknowledge the original; `{id, state, retry_of}`. |
| POST | `/v1/admin/jobs/{id}/ack` | admin | Acknowledge a job's open control results for its producer; `{id, state}`. |
| POST | `/v1/admin/cooldowns/{runner}/clear` | admin | Remove one cooldown (`runner` or `runner:model`) and release parked jobs; `{cleared}`, 404 when nothing rests under that name. |
| GET | `/v1/admin/audit` | admin | Reveals and admin actions (`days`), never content. |

Errors are `{"error": "<code>"}` with the HTTP status. `error_stale_attempt.json` is an example.

The admin job routes add `400 unknown_queue`, `400 unknown_state`, `400 bad_cursor`, `403 reveal_required` (a sensitive class without the matching `X-Worker-Reveal`), `409 not_retryable`, `409 not_ackable` (nothing open, or an open output the producer has to collect) and `410 content_gone` (the payloads were deleted).

## Quality tier and rating

A submit may carry `tier`: `basic` (the default) or `strong`; anything else is `unknown_tier`. The queue's configuration decides what a strong job runs on (models tried before your own list, or a stronger task profile); a queue that maps no tier runs it as `basic`. The tier never changes the privacy rules. When you ack a result you may add `rating`: `good`, `edited` (used after correction) or `discarded` (unusable); anything else is `unknown_rating`. A later ack of the same result may change it. Ratings are how the owner learns whether a cheap model is good enough for your queue, so rate when you can.

## Excluding providers

An inference job may add `requirements.exclude_providers`, a list of non-empty strings naming executor providers, as a result reports them in `executor.provider`: `ollama`, `openrouter`, or a runner such as `agy`, `codex` or `cursor`. No listed provider ever runs the job, and the exclusion never relaxes privacy or reorders the queue's ladder; it only removes rungs. Absent or empty means today's behaviour exactly. Anything but a list of non-empty strings is `400 bad_requirements`. When the exclusion leaves none of the providers the queue's ladder could have used for the job's privacy class, the job is admitted and fails at once with the `failed` control result `{"error": "no_eligible_executor"}`: no other provider is tried. A ladder that was already empty without the exclusion waits as before. The exclusion is kept with the job, so an admin retry carries it. `submit_inference_excluding.json` is an example.

The field is additive, so the contract stays at version 1. A coordinator that predates it reads only `requirements.models` and ignores the rest, which runs the job on any provider: a producer that needs the guarantee must still check `executor.provider` on the result. Nodes never see `requirements`, so they are unaffected.

A task names its own profile, so a task with a non-empty `exclude_providers` is refused with `400 exclusions_not_supported`.

## Context window

`requirements.min_context` is the smallest context window, in tokens, that fits an inference job. A model configured with less is passed over, the queue's tier models included; when no known model fits, the submit is refused with `400 context_too_small`. It is not checked for a job that OpenRouter or a runner takes from the queue. A prompt the local model cannot hold whole is never cut to fit: the attempt fails with `context_too_small`. `requirements.capability` is a note for people: no routing reads it.

## Lifecycle

1. Submit a job with a stable `idempotency_key`. Resubmitting the same body returns the same job; a different body under the same key is `idempotency_conflict`.
2. A node leases the job, runs it and completes the attempt. A lease that stops heartbeating expires and the job is retried up to `max_attempts`.
3. The outcome appears as a result row in `GET /v1/results`, ordered by `seq`.
4. Record `result_id` transactionally with your own domain writes, then ack. Acknowledging the same result twice is harmless, so a crash between the two steps only repeats the ack.
5. An unacknowledged result expires after its retention window and is reported as `unacked_expired`.
6. A finished job is forgotten once its retention has passed after its ack or last transition; its idempotency key can then be reused for a new job.

## Control results

A result row with a non-null `control` carries no output, executor or usage, and its `detail` depends on the control.

- `split_requested`: the job was preempted repeatedly. `detail` is `{"preemptions": <count>}`. Submit split children, or decline through `ack` with `decline: true` to park the job.
- `failed`: attempts were exhausted, the lease was lost or preemption was exhausted. `detail` is `{"error": "<code>"}`. See `result_failed.json`.
- `expired`: the deadline passed before completion. `detail` is `{"error": "deadline"}`.
- `unacked_expired`: a result was never acknowledged in time. `detail` is `{}`.

The codes a `failed` result can carry come from a fixed vocabulary; none ever contains provider or generated text. A code without a retry of its own ends the job once `max_attempts` are spent.

- Any kind: `lease_lost`, `preemption_exhausted`, `schema_violation` (its `detail` may add `schema_path`, a JSON pointer into the producer's schema naming the first rule the output broke), `executor_error`, `node_error` (the node failed unexpectedly), `privacy_refused` (the node's own policy forbids running the job there), `payload_lost` (the stored input is gone or corrupt; resubmit the job), `timeout`, `no_output` (the model or runner answered with nothing) and `output_too_large` (the answer is larger than the coordinator accepts).
- Inference: `transport_error`, `bad_response`, `context_too_small` (the prompt does not fit the local model's context window), `unknown_model`, `model_not_free` (a route names an OpenRouter model that is not free), `no_eligible_executor` (the job's `exclude_providers` removed every executor its queue could have used; it fails at submit and is never retried elsewhere) and `http_<status>` for a non-200 answer from the backend, where `<status>` is the numeric status only.
- Runners, for tasks and for inference routed to one: `runner_failed` (the runner exited non-zero with no answer, or could not start), `runner_unavailable` (its provider was down or overloaded), `runner_auth` (it is not signed in), `input_missing`, `input_denied` (the entry is inside the worker's own state), `input_too_large`, `inputs_not_allowed` and `unknown_profile`.
- Only after the job has been handed back uncharged more than `max_uncharged_requeues` times: `rate_limited` (a provider's 429) and `node_shutdown` (the node stopped mid-attempt). Before that the job is requeued at once and no attempt is charged.

These codes appear on attempts but never in a result: `quota_wall`, which requeues the job after the runner's cooldown; an `unknown_model` from a task runner, which rests that model and requeues the job for its fallback; and the reasons a node hands work back, `user_active`, `on_battery`, `memory_pressure`, `host_state_unreadable`, `drain_failed` and `cancelled`, which count as preemptions.

A `split_requested` left unanswered longer than the queue's unacknowledged TTL is declined for you: the job is parked. While a queued task's runner is resting, `GET /v1/jobs/{id}` reports the cooldown's end as `cooling_until` (epoch seconds, otherwise null), so a producer can stop waiting and collect the job later by its key.

## Input

An inference `input` carries `messages`, a non-empty list of `{"role": <string>, "content": <string>}`, and optionally `options` (an object), `schema` (an object) and `format` (only `"json"`). Anything else is rejected with `400 bad_input`.

A task `input` carries `profile` and `prompt` (non-empty strings), optionally `runner` (when given it must be the profile's), `inputs` (at most 64 paths relative to the profile's input root, without `..`) and `output_schema` (an object, validated like `schema`). Anything else is `400 bad_input`. The queue must grant the profile (`403 profile_not_granted`), `runner` must be the profile's (`400 runner_mismatch`), the privacy class must be one the profile accepts (`403 privacy_not_allowed`), and inputs need a profile with an input root (`400 inputs_not_allowed`). `submit_task.json` is an example. A task's result has the same `output` shape as inference, `{"text", "json"}`, and its `executor.provider` is the runner.

## Limits and scope

- `kind: "task"` runs read-only tasks only: the product is the final message, never a file.
- `limit` on `GET /v1/results` is capped at 100.
- `wait` on `GET /v1/results` is capped at 30 seconds.
- The `needs_reconciliation` state and its `/reconcile` route are deferred to phase 2.

## Split children

A child of a split uses the idempotency key `<parent key>/<index>/<count>` and carries `parent_id`.
