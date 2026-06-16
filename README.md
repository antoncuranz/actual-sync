# actual-sync

Internal Go service that syncs selected Actual Budget transactions into a dedicated target account.

## Endpoints

- `GET /healthz`
- `POST /api/v1/sync`

The sync endpoint is intended to stay cluster-internal behind Kubernetes service and network policy controls. Application-level auth is intentionally out of scope for v1.

## Configuration

- `ACTUAL_BASE_URL`
- `ACTUAL_API_KEY`
- `ACTUAL_TIMEOUT`
- `HTTP_PORT`
- `HTTP_READ_TIMEOUT`
- `HTTP_WRITE_TIMEOUT`
- `HTTP_SHUTDOWN_TIMEOUT`
- `LOG_LEVEL`
- `SYNC_LOOKBACK_DAYS`
- `SYNC_RULES_JSON`

Example `SYNC_RULES_JSON`:

```json
[
  {
    "sourceBudgetSyncId": "source-budget-a",
    "sourceBudgetPassword": "",
    "sourceCategoryId": "category-a",
    "targetBudgetSyncId": "target-budget",
    "targetBudgetPassword": "",
    "targetAccountId": "target-account"
  },
  {
    "sourceBudgetSyncId": "source-budget-b",
    "sourceBudgetPassword": "secret",
    "sourceCategoryId": "category-b",
    "targetBudgetSyncId": "target-budget",
    "targetBudgetPassword": "secret",
    "targetAccountId": "target-account"
  }
]
```

## Local run

```bash
cp .env.example .env
export $(cat .env | xargs)
go run ./cmd/app
```

Trigger a sync:

```bash
curl -X POST http://localhost:8080/api/v1/sync
```

## Kubernetes assumptions

- Run the service behind a cluster-internal Service.
- Trigger it from a CronJob or another internal workload.
- Keep the target account dedicated to synchronized transactions.
- Newly created target transactions match or create payees by source payee name when the source payee ID can be resolved.
- Helm/chart work is out of scope.
- Encrypted budgets are supported by setting per-budget passwords in `SYNC_RULES_JSON`.

## Delivery

Build locally:

```bash
make build
make test
make image
```

Example image name:

```bash
docker build -t ghcr.io/<owner>/actual-sync:local .
```
