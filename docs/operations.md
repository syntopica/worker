# Operating worker

The coordinator authenticates clients, schedules jobs and records usage in SQLite. It never runs a model. Each machine that runs jobs needs a node identity. You can run the coordinator and a node on the same machine.

## Run a local model

[Install the Go binary](https://github.com/syntopica/worker#install) on each machine. For a first installation, use one machine with a local Ollama server and a model you have already downloaded.

Set `SYNTOPICA_DATA` to the absolute path of a private data directory outside the checkout. Use the same setting in every shell that runs these examples. Create `worker/config.json` inside that directory. Keep the configuration, machine details, queue definitions, provider permissions, tokens, databases and logs out of the public repository. If you track the private configuration in Git, ignore `worker/state/`.

This example uses the same queue as the [sample translation job](https://github.com/syntopica/worker/blob/main/contract/fixtures/submit_inference.json). Replace `model-a` in the configuration and your copy of the job with your model's exact name. Change the port in `ollama_url` to match your Ollama server and set the memory values for your machine.

```json
{
  "listen": "127.0.0.1:48765",
  "models": {"model-a": {"num_ctx": 32000, "keep_alive": "5m", "cold_gb": 4, "warm_gb": 1}},
  "queues": {"producer-a.translate": {"run_when": "idle"}},
  "producers": {"producer-a": ["producer-a.translate"]},
  "nodes": {
    "node-a": {
      "trust": "owner",
      "memory_budget_gb": 8,
      "ollama_url": "http://127.0.0.1:48766",
      "ollama_launchd_label": "",
      "local_idle_only": true
    }
  }
}
```

- `num_ctx` sets the context window in tokens. The sample asks for at least 32000. `keep_alive` controls how long Ollama keeps the model loaded. Route your scripts through the node so they share the same settings. Other clients can still change them and cause reloads.
- `cold_gb` covers the model, context, buffers and a safety margin. `warm_gb` is the extra memory a job needs when the model is loaded. These are estimates you provide. Keep `memory_budget_gb` within the memory you can spare.
- Use the exact configuration key in requests. When matching a loaded Ollama model, worker ignores case and treats `model-a` as `model-a:latest`.
- On macOS, supply the Ollama service label in `ollama_launchd_label` if you want worker to try restarting a stuck server. A node can unload a model and attempt a restart if an interrupted call will not stop. Use a dedicated server if other clients cannot tolerate that interruption. Leave the label empty on Linux.

Create the following tokens once on the coordinator machine. Skip this step for existing identities. Adding the same name again replaces its token.

```bash
worker token add --kind admin --name admin > /dev/null
worker token add --kind node --name node-a > /dev/null
worker token add --kind producer --name producer-a > /dev/null
```

Each command prints a token once. The examples discard that output because worker saves the token in `worker/state/tokens/<name>.token` with mode `0600`. The client refuses tokens and key files with any group or other permissions. The admin CLI expects the name `admin`.

Start the coordinator in one terminal and the node in another. Both run in the foreground.

```bash
worker serve
```

```bash
worker node --name node-a
```

In a third terminal, save a copy of the sample as `job.json`. Put your model name in the `requirements.models` list, replace the message with a translation request that asks for JSON and choose a new `idempotency_key` for each new request.

```bash
worker run --producer producer-a --wait 1800 job.json > answer.json
```

Leave the machine idle so the node can start. The command writes the answer to `answer.json` and reports the job ID and executor on standard error. It prints JSON when available, otherwise text. It acknowledges the result after printing it. Use `-` in place of the filename to read the job from standard input.

For example, a test node supplied a fixed translation. The command wrote this line to `answer.json`.

```json
{"translation":"Hola"}
```

| Exit | What to do |
| --- | --- |
| 0 | Read the answer. |
| 1 | Check the diagnostic. The job may have ended without output, or submission or collection may have failed. |
| 2 | Check the command, local configuration and credential files. |
| 3 | The runner is waiting for quota. Retry the same request later. |
| 4 | The wait ended with a pending job or no answer from the coordinator. Retry the same request. |

After submission, worker retries unanswered polls until the wait expires. Keep the same producer, queue, key and job body when you retry. While the coordinator retains the job, the same request finds it again. Changing the body under the same key causes `idempotency_conflict`. Once you acknowledge an answer you cannot collect it again through the producer API.

## Check the queue

```bash
worker status
worker nodes
worker costs --days 7
worker jobs --producer producer-a --queue producer-a.translate
```

The first three commands use the admin token. They show queue counts and cooldowns, node reports, and recorded usage by day, provider and queue. The last lists up to 100 unacknowledged results and warns on standard error when there may be more. It can print job content.

The local node waits for 120 seconds of normal memory pressure before it takes work. The default idle threshold is 300 seconds. A blank reason in the API appears as `working/ready` in the CLI. A queue can still be waiting for idle time or a model that fits.

| Node reason | What to check |
| --- | --- |
| `pressure_recovering`, `memory_pressure`, `pressure_backoff` | Allow time for memory pressure to clear. Check the memory budget. |
| `on_battery`, `user_active` | Connect power or wait for idle time. Activity can also appear as a release reason. |
| `host_state_unreadable` | Check whether the node can read its host signals. |
| `backend_down`, `drain_failed` | Check that Ollama answers and the previous call has stopped. |
| `transport_backoff`, `failure_backoff` | Check the connection and recent failures before the next retry. |

On headless Linux, set `max_load` to reset the idle timer when the one-minute load average exceeds your limit. Include the model's own load. The node checks available memory against `min_free_pct` and assumes AC power.

To clear an incorrect runner cooldown, copy its exact key from the status report. A key can name a whole runner or one model. This example clears a model cooldown and makes parked jobs eligible for another check. Other cooldowns still apply.

```bash
worker clear-cooldown codex:model-b
```

To retire a node, stop its processes first. This example immediately invalidates its token and deletes the coordinator's token file.

```bash
worker token revoke --name node-a
```

## Choose where jobs can run

An `inference` job asks for a model call. A `task` job asks for a read-only runner profile and may list input files. For either kind, the privacy class must allow both the executor and the node's trust level. With no eligible executor a job can wait. If an inference request explicitly excludes every otherwise eligible provider, it fails with `no_eligible_executor`.

| Default class | Allowed node trust | Allowed routes |
| --- | --- | --- |
| `public` | `owner`, `server`, `guest` | Local, runner, OpenRouter |
| `internal` | `owner`, `server` | Local, runner |
| `personal`, `mail`, `secret` | `owner` | Local |

A `privacy` override replaces both lists for that class. Specify `executors` and `trust`. For a local-only queue, leave out `runner`, `openrouter` and `shadow` and grant no task profiles. A `shadow` rule can send copies to other allowed models for comparison. Keep `run_when` at `idle` for background work. With `active_ok`, jobs can start while you work. The example node's `local_idle_only` keeps local inference idle-only even on those queues.

### Read-only tasks

Merge these entries into the existing maps in `config.json` and add `producer-a.review` to the producer's queue list. Replace the example model. Enable the `tasks` process on a node with the runner installed and signed in.

```json
{
  "profiles": {"review": {"runner": "codex", "model": "model-b"}},
  "queues": {"producer-a.review": {"run_when": "active_ok", "profiles": ["review"]}},
  "runners": {"codex": {"cooldown_s": 3600}}
}
```

A profile selects `codex`, `agy`, `cursor` (the `cursor-agent` CLI), `claude` or `max-lane`. Use an on-demand profile for `max-lane`. Only `codex` and `cursor` accept an `input_root`. Worker copies approved files under that root to a temporary workspace. It rejects files inside its state directory. Review the files yourself before granting access.

For inference, a queue can set `runner` to a profile and an `after_s` delay. With no OpenRouter route and the default `local_after_s` of zero, a positive runner delay gives the local model a head start. Raising `local_after_s` can instead hold a job for a remote route.

### Free OpenRouter models

Enable the `remote` process. Set `openrouter_key_file` on its node to a private file such as `~/.config/worker/openrouter.key` with mode `0600`. Merge the following queue and grant it to the producer. Replace the model names with your own. The remote model must end in `:free` or be `openrouter/free`.

```json
{
  "queues": {
    "producer-a.bulk": {
      "run_when": "idle",
      "openrouter": {"models": {"model-a": "vendor/model:free"}, "after_s": 600}
    }
  }
}
```

**This queue can send an eligible job to OpenRouter immediately.** The 600-second delay applies only while a runner route could take the job. Without that runner, OpenRouter need not wait for Ollama. The local idle check does not delay a remote request.

By default only `public` permits OpenRouter. For another class, its policy must explicitly include `openrouter` and the node's trust level. For non-public requests worker asks for zero-data-retention endpoints unless you set `zdr` to `false`. It masks recognizable credentials in message text. Schemas and task input files can still contain secrets.

## Connect another machine

The coordinator binds to loopback. On another machine, provide a matching node configuration and securely copy only that node's token into its token directory. Set `coordinator_url` in its node entry. All three node processes send the token there. Use HTTPS through a proxy or HTTP over a loopback forward. Without this setting they use the configured listen address on their own machine. The Ollama URL must also be on loopback.

Worker looks for `SYNTOPICA_DATA` first. Otherwise it looks up the directory tree for `syntopica.config.json`, stopping at the repository boundary. Inside the instance, `worker.path` in `syntopica.local.json` overrides the value in `syntopica.config.json`. The default is `worker`. Adjust the paths in this guide and the LaunchAgent templates if you change it.

Restart the affected processes after changing `listen`, `coordinator_url`, `openrouter_key_file`, `task_slots` or `remote_slots`. Running loops reload policy changes from `config.json`. An invalid reload keeps the last good configuration. Worker rejects unknown configuration fields and unknown privacy classes. The CLI may report only that the command failed. Upgrade every machine before introducing new fields.

## macOS LaunchAgents

The [templates](https://github.com/syntopica/worker/tree/main/launchd) require a logged-in GUI session. Use `serve` and `backup` on the coordinator machine. Include `node` for local inference and add `tasks` or `remote` where configured. Include the runner CLIs in `PATH` before rendering. Set `worker_node` to the configured name.

Run this Bash block from the checkout with `SYNTOPICA_DATA` set. It writes and checks the selected property lists. It overwrites files with the same names, so save any edits first.

```bash
worker_go_bin="$HOME/.local/bin/worker"
worker_node=node-a
worker_agents=(serve node backup)
worker_launch_dir="$HOME/Library/LaunchAgents"

xml_sed_value() {
  printf '%s' "$1" | sed -e 's/&/\&amp;/g' -e 's/</\&lt;/g' -e 's/>/\&gt;/g' -e 's/[\&#\\]/\\&/g'
}

mkdir -p "$worker_launch_dir"
for agent in "${worker_agents[@]}"; do
  plist="com.syntopica.worker.$agent.plist"
  sed -e "s#@WORKER_GO_BIN@#$(xml_sed_value "$worker_go_bin")#" \
      -e "s#@SYNTOPICA_DATA@#$(xml_sed_value "$SYNTOPICA_DATA")#" \
      -e "s#@NODE@#$(xml_sed_value "$worker_node")#" \
      -e "s#@PATH@#$(xml_sed_value "$PATH")#" \
    "launchd/$plist.template" > "$worker_launch_dir/$plist"
  plutil -lint "$worker_launch_dir/$plist"
done
```

Stop any foreground copies first. For an existing installation, use `launchctl bootout` on the service target `gui/<uid>/com.syntopica.worker.<agent>` before loading its replacement. Use `launchctl bootstrap` with the domain `gui/<uid>` and the full path of each rendered plist. Use your numeric user ID for `<uid>` and the selected agent name for `<agent>`.

## Back up and restore

The backup agent schedules the following command at 04:17 local time. If the machine sleeps through that time, launchd runs the job on wake.

```bash
worker backup --daily "$SYNTOPICA_DATA/worker/state/backups"
```

It writes `worker-meta-<date>.sqlite3` once per day and keeps 14 daily files by default. Change the count with `--keep N`. Copy the backups to another disk. They contain metadata, including job keys, without prompts or answers. Keep sensitive text out of identifiers.

On macOS, worker tries to exclude `payloads.sqlite3` and its sidecars from Time Machine. Check for backup exclusion errors. Exclude the state directory from other general backup tools and keep any deliberate copies private.

To restore a backup, follow these steps.

1. Stop `serve`. Preserve the existing `worker/state/meta.sqlite3`, `meta.sqlite3-wal` and `meta.sqlite3-shm` together by moving them out of the directory.
2. Copy the backup to `worker/state/meta.sqlite3`, set mode `0600` and restart `serve`. A live job whose input is missing fails with `payload_lost`. Submit it again with a fresh key.
3. Reset each producer's `after` cursor for `/v1/results` to zero. Sequence numbers can repeat after a restore. Check result IDs before applying an answer twice.
