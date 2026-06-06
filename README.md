# Finecore Wallet Service

A small Go service for moving money through merchant wallets. It has two
endpoints: one that credits a wallet when a payment settles (fund), and one that
debits a wallet and queues a withdrawal (payout). Every movement is written to a
double-entry ledger in PostgreSQL.

The HTTP layer is the Go standard library, storage is PostgreSQL, and database
access uses `database/sql` with the `pgx` driver. The SQL is written by hand;
there is no ORM.

## Running it

Everything comes up with Docker Compose. From the project root:

```bash
docker compose up --build
```

This starts PostgreSQL (the schema is applied automatically the first time) and
the service together. The API is then on http://localhost:8080.

If you have run it before and the schema changed, clear the old volume so the
migration re-applies:

```bash
docker compose down -v
docker compose up --build
```

A wallet `wlt_demo` (NGN, balance 0) is seeded at startup so the endpoints can be
called immediately. There is no wallet-creation endpoint in this exercise.

Health check:

```bash
curl http://localhost:8080/healthz
```

### Running outside Docker

To run the Go process directly (handy for debugging), start only the database
with Compose and run the app locally:

```bash
docker compose up -d postgres
go run .
```

## Configuration

Configuration is read from environment variables. In development they are loaded
from a `.env` file. Copy the template to begin:

```bash
cp .env.example .env
```

| Variable       | Purpose                       | Example                                                                |
| -------------- | ----------------------------- | ---------------------------------------------------------------------- |
| `DATABASE_URL` | Postgres connection string    | `postgres://finecore:finecore@localhost:5433/finecore?sslmode=disable` |
| `HTTP_ADDR`    | Address the server listens on | `:8080`                                                                |

Values already set in the environment take precedence over the `.env` file. That
is how the same build talks to `localhost:5433` on a developer machine and to the
`postgres` service inside Compose, with no code change.

## API

Interactive documentation is served at http://localhost:8080/docs.

### Fund a wallet

`POST /v1/wallets/{wallet_id}/fund`

```json
{
  "idempotency_key": "evt_abc",
  "amount": 50000,
  "currency": "NGN",
  "description": "Order #4821"
}
```

Credits the wallet and records the matching ledger entries (debit the settlement
account, credit the wallet). Returns the new balance.

### Initiate a payout

`POST /v1/wallets/{wallet_id}/payout`

```json
{
  "idempotency_key": "merch_xyz",
  "amount": 25000,
  "currency": "NGN",
  "destination_bank": "044",
  "account_number": "0123456789",
  "description": "Weekly settlement"
}
```

Checks the balance, debits the wallet, records the ledger entries, and writes a
disbursement row with status `pending` for a downstream worker. Returns the
disbursement id and updated balance.

### Errors

Errors are returned as JSON with a code, a message, and an appropriate status. A
business-rule failure never returns a 500.

| Situation                          | code                   | status |
| ---------------------------------- | ---------------------- | ------ |
| Missing or malformed fields        | `invalid_request`      | 400    |
| Wallet does not exist              | `wallet_not_found`     | 404    |
| Currency does not match the wallet | `currency_mismatch`    | 422    |
| Payout larger than the balance     | `insufficient_funds`   | 422    |
| Same key, different body           | `idempotency_conflict` | 409    |
| Looks like an accidental duplicate | `duplicate_suspected`  | 409    |

```json
{
  "error": "insufficient_funds",
  "message": "wallet balance 15000 kobo is less than requested 25000 kobo",
  "wallet_id": "wlt_demo",
  "balance": 15000
}
```

## How it works

Amounts are whole numbers in the smallest currency unit (kobo), stored as
`BIGINT` and handled as `int64`. Nothing in the money path uses floating point.

The ledger is the source of truth. Each fund or payout writes two ledger rows, a
debit and an equal credit that share one transaction id, and the wallet's balance
column is updated in the same transaction. The balance is effectively a running
total of the ledger and cannot drift away from it. The full operation (balance
update, ledger rows, and for payouts the disbursement) runs in one transaction
that either commits completely or rolls back.

A wallet cannot go negative. The balance is checked before a payout, and the
`wallets` table also carries a `CHECK (balance >= 0)` constraint as a final
safeguard.

For correctness under concurrent traffic, each operation locks the wallet row
with `SELECT ... FOR UPDATE`. Two requests on the same wallet queue behind that
lock instead of racing each other.

Idempotency is enforced in the database. The idempotency table's primary key is
`(operation, idempotency_key)`, which keeps fund and payout keys independent and
makes a key impossible to use twice. The original response is stored and replayed
exactly on a repeat, so a retried request never moves money a second time.

There is also a duplicate-suppression window. If a request arrives with a
different key but the same wallet, amount, and currency within 60 seconds, it is
held back as `duplicate_suspected`. This catches an accidental re-submission, for
example a user retrying from a different app. Because a genuine repeat is
sometimes legitimate, it asks rather than refuses: resend with
`"confirm_duplicate": true` to proceed.

## Tests

The tests run against a real database:

```bash
# PowerShell
$env:TEST_DATABASE_URL="postgres://finecore:finecore@localhost:5433/finecore?sslmode=disable"
go test ./...
```

They are skipped (not failed) when `TEST_DATABASE_URL` is not set, so the suite
is safe to run without a database available.

## Project layout

```
main.go            entrypoint, configuration, routing, Swagger
internal/wallet/   the wallet domain
  model.go         request and response types
  handler.go       HTTP layer (the route table lives here)
  service.go       business logic and transactions
  repository.go    SQL
  idempotency.go   replay and duplicate-window logic
  errors.go        structured errors
migrations/        schema, applied on first database start
openapi.yaml       API specification (served at /docs)
Dockerfile
docker-compose.yml
```

## Trade-offs and assumptions

The schema is applied through Postgres's init-script mount. That keeps setup to a
single command, but it only runs when the database volume is first created. A
longer-lived service would use a migration tool with versioned up and down files.

The settlement and payable accounts are recorded as ledger account identifiers
rather than as rows with their own balances. The exercise only requires enforcing
the wallet's balance; in a fuller system these internal accounts would be tracked
and reconciled against the bank.

The duplicate window suits user-initiated payouts best. For funding, which is
webhook-driven, a key derived from the bank's event id is a stronger guard, since
two genuine payments of the same amount are common.

Authentication and the disbursement worker are out of scope. A payout stops at a
`pending` disbursement row, which is the queue a worker would read from.
