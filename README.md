<p align="center"><img src="https://raw.githubusercontent.com/syntopica/worker/main/docs/images/hero.png" width="100%" alt="A white robot sorts a tangle of AI requests into jobs for a laptop, a desktop and an optional cloud provider"></p>

# worker

**Run background AI jobs on your idle machines with Ollama and choose which jobs can use a cloud provider.**

[![Quality](https://github.com/syntopica/worker/actions/workflows/quality.yml/badge.svg?branch=main)](https://github.com/syntopica/worker/actions/workflows/quality.yml)
[![MIT license](https://img.shields.io/badge/license-MIT-blue)](https://github.com/syntopica/worker/blob/main/LICENSE)
[![Go 1.26 or newer](https://img.shields.io/badge/Go-1.26%2B-00ADD8)](https://github.com/syntopica/worker/blob/main/go.mod)

You hit your model quota halfway through a batch of translations. You pay for more calls or wait until tomorrow. Your desktop GPU or your Mac's unified memory could handle the work, yet the machine sits idle all night.

With worker, your script puts the translations in a queue. A node on your machine runs them when the machine is idle. When it detects your return, it hands unfinished work back to the queue. Your script collects the answers through the same API wherever the jobs ran.

You can keep a queue local or give your machine a head start before using spare subscription quota. You can also enable free OpenRouter models. The order depends on the queue settings. A remote provider can get a job first.

<p align="center"><img src="https://raw.githubusercontent.com/syntopica/worker/main/docs/images/how-it-works.png" width="100%" alt="Queue a job, match it to an allowed machine, run it and return the result"></p>

## Install

Start in a [checkout of worker](https://github.com/syntopica/worker) on macOS or Linux. You need Go 1.26 or newer. [go.mod](https://github.com/syntopica/worker/blob/main/go.mod) selects Go 1.27.5. The first build may download the toolchain and dependencies.

```bash
CGO_ENABLED=0 GOBIN="$HOME/.local/bin" go install ./cmd/worker
export PATH="$HOME/.local/bin:$PATH"
```

## Try a queue without a model

If your script loses the reply after submitting a job, it can send the same request again. Try it with a translation.

Run this block in Bash from the checkout with port 48765 free. It starts a coordinator on the loopback interface and sends the [sample job](https://github.com/syntopica/worker/blob/main/contract/fixtures/submit_inference.json) twice. You need no GPU, provider key or other Syntopica software.

```bash
(
set -e
SYNTOPICA_DATA=$(mktemp -d)
export SYNTOPICA_DATA
mkdir -p "$SYNTOPICA_DATA/worker"
cat > "$SYNTOPICA_DATA/worker/config.json" <<'JSON'
{
  "listen": "127.0.0.1:48765",
  "models": {"model-a": {"num_ctx": 32000, "keep_alive": "5m", "cold_gb": 4, "warm_gb": 1}},
  "queues": {"producer-a.translate": {}},
  "producers": {"producer-a": ["producer-a.translate"]},
  "nodes": {}
}
JSON
worker token add --kind admin --name admin > /dev/null
worker token add --kind producer --name producer-a > /dev/null
worker serve &
server=$!
trap 'kill "$server" 2>/dev/null || true; wait "$server" || true' EXIT
for attempt in 1 2 3 4 5; do
  kill -0 "$server"
  worker status >/dev/null 2>&1 && break
  sleep 1
done
kill -0 "$server"
worker submit --producer producer-a contract/fixtures/submit_inference.json
worker submit --producer producer-a contract/fixtures/submit_inference.json
worker status
)
```

Here is the output from one run, shortened. Your job ID will differ.

```text
{"id":"4920ef39baf240749e9db2b2d8ddaeb9","created":true}
{"id":"4920ef39baf240749e9db2b2d8ddaeb9","created":false}
producer-a.translate     {"queued": 1} done_1h=0 ...
```

Both replies have the same ID. The coordinator recognized the same request and key, so only one job is waiting. The example has no node and makes no model call. It stops the coordinator on exit and leaves the database and test tokens in a new temporary directory.

To get a translation, [connect a node to a local Ollama model](https://github.com/syntopica/worker/blob/main/docs/operations.md#run-a-local-model). Choose a model that fits your machine and replace the sample prompt with the text you want to translate.

## What you get

- **Access by queue.** Give each script a producer token and grant it access to specific queues. Submit JSON through the CLI or the [HTTP API](https://github.com/syntopica/worker/blob/main/contract/README.md).
- **Idle hours for batch work.** Local inference checks idle time, power and memory pressure. You can let selected queues run while you work.
- **Retries after a disconnect.** A node has to renew its claim on a job. If it loses that claim, the coordinator can retry the job and rejects a late answer from the old attempt.
- **Control over providers.** Exclude a provider from one inference request, set daily OpenRouter limits or let a runner wait for its quota to reset.
- **Results your script can check.** Supply a JSON schema for the answer. See which model ran the job, how long it took and how many tokens it reported.

## Status and limits

The Go engine runs model calls (`inference`) and read-only agent jobs (`task`) through version 1 of the job API. [Integration tests](https://github.com/syntopica/worker/blob/main/internal/coordinator/server_test.go) cover submission, acknowledgement and the rejection of stale answers.

You configure the nodes and their credentials by hand. There is one SQLite coordinator and no automatic failover. While it is down, nodes cannot take new jobs.

- **macOS** nodes check time since the last input and memory pressure. Local inference needs AC power. The supplied LaunchAgents need a logged-in desktop session.
- **Headless Linux** uses available memory and an optional load limit. It assumes AC power. Without `max_load`, the idle timer counts from startup. There is no Windows host monitor.
- **Costs** depend on the routes you enable. Worker accepts only free OpenRouter routes. [Paid routes with spending limits](https://github.com/syntopica/worker/blob/main/docs/designs/paid-rung-budget-reservations.md) are still a proposal. A runner can use your subscription quota.

For an interactive answer, call your model directly. For work that must start at a fixed time, use a scheduler with dedicated capacity. A job here can wait indefinitely for an eligible machine.

## Privacy and safety

The coordinator reads your configuration and stores job metadata and content in separate SQLite files. Worker backs up metadata only. Keep private text out of job keys. An administrator can read retained prompts and answers. Reads of sensitive content require an explicit request and leave an audit record. Treat the state directory and tokens as private.

A node tells the coordinator when the machine is idle and which configured models are loaded. Job input travels to the node and the answer travels back. By default, `mail`, `personal` and `secret` jobs can run only on local executors on nodes you mark as `owner`. That can be another machine you own.

Cloud routes can send prompts and schemas to a provider. A task runner can also read the files you grant it. Worker copies those files without redacting their contents. [Check the routing rules](https://github.com/syntopica/worker/blob/main/docs/operations.md#choose-where-jobs-can-run) before you enable a remote route.

## Where it fits in Syntopica

Worker runs on its own. [clips](https://github.com/syntopica/clips) can send page synthesis and grading jobs to worker. [Atrium](https://github.com/syntopica/atrium) can submit synthesis jobs and collect the results through the same API.

## Documentation

| Guide | What it covers |
| --- | --- |
| [Operations](https://github.com/syntopica/worker/blob/main/docs/operations.md) | Configure a node, run jobs, read status and restore a backup |
| [HTTP contract v1](https://github.com/syntopica/worker/blob/main/contract/README.md) | Routes, permissions, retries, result collection and errors |
| [Example requests and replies](https://github.com/syntopica/worker/tree/main/contract/fixtures) | JSON you can adapt for your producer |
| [Design and amendments](https://github.com/syntopica/worker/blob/main/docs/superpowers/specs/2026-09-29-worker-design.md) | Scheduling, privacy and the reasons behind the design |

## Contributing

See [CONTRIBUTING.md](https://github.com/syntopica/.github/blob/main/CONTRIBUTING.md) to propose a change. Report bugs in [Issues](https://github.com/syntopica/worker/issues) with a synthetic example. Report vulnerabilities through the [private security form](https://github.com/syntopica/worker/security/advisories/new).

## License

[MIT](https://github.com/syntopica/worker/blob/main/LICENSE)
