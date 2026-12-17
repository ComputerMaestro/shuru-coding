# Manual testing

These steps run in a bash shell (on Windows, Git Bash) from the repository root.

## 1. Setup

```bash
cp .env.example .env     # skip if .env exists
make infra-up            # start Postgres
make run                 # start the API in a separate terminal; it applies the migrations
make db-seed             # insert demo users 1 (Alice), 2 (Bob) and 3 (Carol)
```

Optional: run this to start from empty wallets. It keeps the users.

```bash
docker compose exec -T postgres psql -U shuru -d shuru \
  -c "TRUNCATE ledger_entries, transactions, wallets RESTART IDENTITY CASCADE"
```

## 2. Shell helpers

```bash
BASE=http://localhost:8080/api/v1
key() { uuidgen 2>/dev/null || powershell -NoProfile -Command "[guid]::NewGuid().ToString()" | tr -d '\r'; }
show() { curl -s -w "  [HTTP %{http_code}]\n" "$@"; }
```

Authentication is mocked: the `X-User-ID` header is the caller's user id.
Each money movement needs an `Idempotency-Key` header that is a UUID.

## 3. Requests

### Create wallets

```bash
show -X POST $BASE/wallets -H "X-User-ID: 1"     # 202, user 1's wallet
show -X POST $BASE/wallets -H "X-User-ID: 1"     # 400, the user already has a wallet
show -X POST $BASE/wallets -H "X-User-ID: 2"     # 202, user 2's wallet
```

Copy the `id` values from these responses. They are not always 1 and 2, because a rejected insert still uses up a sequence number.

```bash
W1=<wallet id of user 1>
W2=<wallet id of user 2>
```

### Deposit

```bash
K=$(key)
show -X POST $BASE/wallets/$W1/deposit -H "X-User-ID: 1" -H "Idempotency-Key: $K" -d '{"amount":500}'   # 200, balance 500
show -X POST $BASE/wallets/$W1/deposit -H "X-User-ID: 1" -H "Idempotency-Key: $K" -d '{"amount":500}'   # 200, replay: balance still 500
show -X POST $BASE/wallets/$W1/deposit -H "X-User-ID: 1" -H "Idempotency-Key: $K" -d '{"amount":700}'   # 409, same key with a different request
show -X POST $BASE/wallets/$W1/deposit -H "X-User-ID: 1" -H "Idempotency-Key: $(key)" -d '{"amount":0}'       # 400, below the minimum
show -X POST $BASE/wallets/$W1/deposit -H "X-User-ID: 1" -H "Idempotency-Key: $(key)" -d '{"amount":100001}'  # 400, above the maximum
```

### Withdraw

```bash
show -X POST $BASE/wallets/$W1/withdraw -H "X-User-ID: 1" -H "Idempotency-Key: $(key)" -d '{"amount":100}'     # 200, balance 400
show -X POST $BASE/wallets/$W1/withdraw -H "X-User-ID: 1" -H "Idempotency-Key: $(key)" -d '{"amount":100000}'  # 400, insufficient balance (transaction is marked FAILED)
```

### Transfer

```bash
show -X POST $BASE/wallets/$W1/transfer -H "X-User-ID: 1" -H "Idempotency-Key: $(key)" -d "{\"receiver_wallet_id\":$W2,\"amount\":50}"  # 200, sender balance 350
show -X POST $BASE/wallets/$W1/transfer -H "X-User-ID: 1" -H "Idempotency-Key: $(key)" -d "{\"receiver_wallet_id\":$W1,\"amount\":50}"  # 400, same wallet
show -X POST $BASE/wallets/$W1/transfer -H "X-User-ID: 1" -H "Idempotency-Key: $(key)" -d '{"receiver_wallet_id":999999,"amount":50}' # 404, receiver not found
show -X POST $BASE/wallets/$W1/transfer -H "X-User-ID: 1" -H "Idempotency-Key: $(key)" -d '{"amount":50}'                             # 422, receiver_wallet_id is missing
```

### Balance

```bash
show $BASE/wallets/$W1/balance -H "X-User-ID: 1"   # 200, 350
show $BASE/wallets/$W2/balance -H "X-User-ID: 2"   # 200, 50
show $BASE/wallets/$W2/balance -H "X-User-ID: 1"   # 404, not your wallet
show $BASE/wallets/999999/balance -H "X-User-ID: 1"  # 404, no such wallet
```

### History (cursor-based, 10 entries per page, newest first)

```bash
show $BASE/wallets/$W1/history -H "X-User-ID: 1"   # 200; next_cursor is null when there are no more pages

# Make more than 10 entries, then follow next_cursor:
for i in $(seq 1 12); do curl -s -o /dev/null -X POST $BASE/wallets/$W1/deposit -H "X-User-ID: 1" -H "Idempotency-Key: $(key)" -d '{"amount":1}'; done
show $BASE/wallets/$W1/history -H "X-User-ID: 1"                 # 10 entries and a next_cursor value
show "$BASE/wallets/$W1/history?cursor=<next_cursor>" -H "X-User-ID: 1"   # the following page
```

### Request validation

```bash
show $BASE/wallets/$W1/balance                                                    # 401, X-User-ID is missing
show -X POST $BASE/wallets/$W1/deposit -H "X-User-ID: 1" -d '{"amount":5}'        # 400, Idempotency-Key is missing
show -X POST $BASE/wallets/$W1/deposit -H "X-User-ID: 1" -H "Idempotency-Key: abc" -d '{"amount":5}'  # 400, Idempotency-Key is not a UUID
show $BASE/wallets/abc/balance -H "X-User-ID: 1"                                   # 400, invalid wallet id
```

## 4. Inspect the database (optional)

```bash
docker compose exec -T postgres psql -U shuru -d shuru -c "SELECT * FROM wallets ORDER BY id"
docker compose exec -T postgres psql -U shuru -d shuru -c "SELECT id, type, status, amount, from_wallet_id, to_wallet_id FROM transactions ORDER BY id"
docker compose exec -T postgres psql -U shuru -d shuru -c "SELECT * FROM ledger_entries ORDER BY id"
```

## 5. Automated tests

```bash
make test               # unit tests; the Postgres integration tests are skipped
make test-integration   # integration tests against a separate <db>_test database
make generate           # regenerate the mockgen mocks after changing an interface
```

## 6. Teardown

Stop the API with Ctrl+C, then run:

```bash
make infra-down
```
