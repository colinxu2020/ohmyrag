# RAGFlow HTTP Benchmark CLI

Run (from repo root):
```
  PYTHONPATH=./test uv run -m benchmark [global flags] retrieval [command flags]
  Global flags can be placed before or after the command.
```

If you run from another directory:
```
  PYTHONPATH=/Directory_name/ragflow/test uv run -m benchmark [global flags] retrieval [command flags]
```

JSON args:
  For --dataset-payload, --payload
  - Pass inline JSON: '{"key": "value"}'
  - Or use a file: '@/path/to/file.json'

Global flags
```
  --base-url
    Base server URL.
    Env: RAGFLOW_BASE_URL or HOST_ADDRESS
  --api-version
    API version string (default: v1).
    Env: RAGFLOW_API_VERSION
  --api-key
    API key for Authorization: Bearer <token>.
  --connect-timeout
    Connect timeout seconds (default: 5.0).
  --read-timeout
    Read timeout seconds (default: 60.0).
  --no-verify-ssl
    Disable SSL verification.
  --iterations
    Iterations per benchmark (default: 1).
  --concurrency
    Number of concurrent requests (default: 1). Uses multiprocessing.
  --json
    Output JSON report (plain stdout).
  --print-response
    Print response content per iteration (stdout). With --json, responses are included in the JSON output.
  --response-max-chars
    Truncate printed responses to N chars (0 = no limit).
```

Auth and bootstrap flags (used when --api-key is not provided)
```
  --login-email
    Login email.
    Env: RAGFLOW_EMAIL
  --login-nickname
    Nickname for registration. If omitted, defaults to email prefix when registering.
    Env: RAGFLOW_NICKNAME
  --login-password
    Login password (encrypted client-side). Requires pycryptodomex in the test group.
  --allow-register
    Attempt /users before login (best effort).
  --token-name
    Optional API token name for /system/new_token.
  --bootstrap-llm
    Ensure LLM factory API key is configured via /providers + /providers/{name}/instances.
  --llm-factory
    LLM factory name for bootstrap.
    Env: RAGFLOW_LLM_FACTORY
  --llm-api-key
    LLM API key for bootstrap.
    Env: ZHIPU_AI_API_KEY
  --llm-api-base
    Optional LLM API base URL.
    Env: RAGFLOW_LLM_API_BASE
  --set-tenant-info
    Set tenant defaults via /models/default.
  --tenant-llm-id
    Tenant chat model ID.
    Env: RAGFLOW_TENANT_LLM_ID
  --tenant-embd-id
    Tenant embedding model ID.
    Env: RAGFLOW_TENANT_EMBD_ID
  --tenant-img2txt-id
    Tenant image2text model ID.
    Env: RAGFLOW_TENANT_IMG2TXT_ID
  --tenant-asr-id
    Tenant ASR model ID (default empty).
    Env: RAGFLOW_TENANT_ASR_ID
```

Dataset/document flags
```
  --dataset-id
    Existing dataset ID.
  --dataset-ids
    Comma-separated dataset IDs.
  --dataset-name
    Dataset name when creating a new dataset.
    Env: RAGFLOW_DATASET_NAME
  --dataset-payload
    JSON body for dataset creation (see API docs).
  --document-path
    Document path to upload (repeatable).
  --document-paths-file
    File containing document paths, one per line.
  --parse-timeout
    Document parse timeout seconds (default: 120.0).
  --parse-interval
    Document parse poll interval seconds (default: 1.0).
  --teardown
    Delete created resources after run.
```

Retrieval command flags
```
  --question
    Retrieval question (required unless provided in --payload).
  --payload
    JSON body for /api/v1/retrieval (see API docs).
  --profile
    Request server-side timings and report percentiles by retrieval stage.
  --document-ids
    Comma-separated document IDs for retrieval.
```

Model selection guidance
  - Embedding model is tied to the dataset.
    Set during dataset creation using --dataset-payload:
```
      {"name": "...", "embedding_model": "<model_name>@<provider>"}
```
    Or set tenant defaults via --set-tenant-info with --tenant-embd-id.
## Profiling retrieval

```sh
PYTHONPATH=./test uv run -m benchmark retrieval \
  --base-url http://127.0.0.1:9380 --api-key "$RAGFLOW_API_KEY" \
  --dataset-id "$DATASET_ID" --question "What does RAG mean?" \
  --iterations 100 --concurrency 4 --profile --json
```

The JSON report includes `profile_ms.total` and one entry per observed stage,
such as `profile_ms.search.p95`. Each entry gives count, average, minimum, P50,
P90 and P95 in milliseconds. The existing `latency` field measures client time
in seconds. Omit `--json` for a text report.

Each successful request contributes one sample for each stage it ran. The server
combines repeated visits within a request. Check the counts before comparing
optional stages such as reranking. Use the measured total for end-to-end server
percentiles because the slowest stages can occur in different requests.

## Interpreting failures and throughput

Each measured request contributes one success or failure, including when using
`--concurrency`. Connection failures, timeouts, non-2xx HTTP responses, invalid
response payloads, and API errors are recorded as failed samples so the remaining
iterations can run and produce a report. There are no automatic retries: a retry
would hide the original failure and change the measured workload. Authentication
and dataset setup are outside the measured requests; setup failures still
stop the command.

Reports distinguish:

| JSON field | Definition |
| --- | --- |
| `qps` | All measured requests / measured wall-clock duration |
| `success_qps` | Successful requests / measured wall-clock duration |
| `failure_rate` | Failed requests / all measured requests, in the range 0–1 |

For example, if 10 measured requests finish in 5 seconds but only 6 succeed,
`qps` is 2, `success_qps` is 1.2, and `failure_rate` is 0.4. Comparing only QPS
can make a server that quickly rejects requests look faster than a healthy one.
The text report shows the same distinction and renders failure rate as a
percentage. If all requests fail, successful QPS is zero and successful latency
statistics are unavailable (`null` in JSON / `n/a` in text).

The command exits with status 1 if any measured request fails and 0 if all
measured requests succeed. Unexpected programming errors are not converted into
request failures.

### Testing the benchmark client

From the repository root, with the test dependencies installed:

```sh
uv run --group test pytest test/benchmark/tests
```

These tests use response fixtures and a loopback HTTP server. They also invoke
the actual CLI with sequential and multiprocessing workloads. No RAGFlow server,
database, model, or external credentials are required.

Do I need the dataset ID?
  - If the CLI creates a dataset, it uses the returned dataset ID internally.
    You do not need to supply it for that same run.
  - The report prints "Created Dataset ID" so you can reuse it later with
    --dataset-id or --dataset-ids.
  - Dataset name is only used at creation time. Selection is always by ID.

Examples

Example: retrieval benchmark creating dataset + upload + parse
```
  PYTHONPATH=./test uv run -m benchmark retrieval \
    --base-url http://127.0.0.1:9380 \
    --allow-register \
    --login-email "qa@infiniflow.org" \
    --login-password "123" \
    --bootstrap-llm \
    --llm-factory ZHIPU-AI \
    --llm-api-key $ZHIPU_AI_API_KEY \
    --dataset-name "bench_dataset" \
    --dataset-payload '{"name":"bench_dataset","embedding_model":"BAAI/bge-small-en-v1.5@Builtin"}' \
    --document-path test/benchmark/test_docs/Doc1.pdf \
    --document-path test/benchmark/test_docs/Doc2.pdf \
    --document-path test/benchmark/test_docs/Doc3.pdf \
    --question "What does RAG mean?"
```

Example: retrieval benchmark with existing dataset IDs
```
  PYTHONPATH=./test uv run -m benchmark retrieval \
    --base-url http://127.0.0.1:9380 \
    --login-email "qa@infiniflow.org" \
    --login-password "123" \
    --dataset-ids "<dataset_id_1>,<dataset_id_2>" \
    --question "What does RAG mean?"
```

Example: retrieval benchmark with existing dataset IDs and document IDs
```
  PYTHONPATH=./test uv run -m benchmark retrieval \
    --base-url http://127.0.0.1:9380 \
    --login-email "qa@infiniflow.org" \
    --login-password "123" \
    --dataset-id "<dataset_id>" \
    --document-ids "<doc_id_1>,<doc_id_2>" \
    --question "What does RAG mean?"
```
