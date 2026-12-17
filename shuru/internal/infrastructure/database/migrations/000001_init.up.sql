CREATE TYPE transaction_type AS ENUM ('DEPOSIT', 'WITHDRAW', 'TRANSFER');
CREATE TYPE transaction_status AS ENUM ('PENDING', 'COMPLETED', 'FAILED');
CREATE TYPE ledger_entry_type AS ENUM ('DEBIT', 'CREDIT');

CREATE TABLE users (
    id    BIGSERIAL PRIMARY KEY,
    name  TEXT NOT NULL,
    email TEXT NOT NULL,
    CONSTRAINT users_email_key UNIQUE (email)
);

CREATE TABLE wallets (
    id      BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    balance BIGINT NOT NULL DEFAULT 0,
    CONSTRAINT wallets_user_id_key UNIQUE (user_id),
    CONSTRAINT wallets_user_id_fkey FOREIGN KEY (user_id) REFERENCES users (id),
    CONSTRAINT wallets_balance_non_negative CHECK (balance >= 0)
);

CREATE TABLE transactions (
    id              BIGSERIAL PRIMARY KEY,
    from_wallet_id  BIGINT,
    to_wallet_id    BIGINT,
    created_by      BIGINT NOT NULL,
    type            transaction_type NOT NULL,
    amount          BIGINT NOT NULL,
    idempotency_key UUID NOT NULL,
    status          transaction_status NOT NULL DEFAULT 'PENDING',
    CONSTRAINT transactions_idempotency_key_key UNIQUE (idempotency_key),
    CONSTRAINT transactions_from_wallet_id_fkey FOREIGN KEY (from_wallet_id) REFERENCES wallets (id),
    CONSTRAINT transactions_to_wallet_id_fkey FOREIGN KEY (to_wallet_id) REFERENCES wallets (id),
    CONSTRAINT transactions_created_by_fkey FOREIGN KEY (created_by) REFERENCES users (id),
    CONSTRAINT transactions_amount_positive CHECK (amount > 0),
    CONSTRAINT transactions_wallets_by_type CHECK (
        (type = 'DEPOSIT'  AND from_wallet_id IS NULL     AND to_wallet_id IS NOT NULL) OR
        (type = 'WITHDRAW' AND from_wallet_id IS NOT NULL AND to_wallet_id IS NULL) OR
        (type = 'TRANSFER' AND from_wallet_id IS NOT NULL AND to_wallet_id IS NOT NULL
                           AND from_wallet_id <> to_wallet_id)
    )
);

CREATE TABLE ledger_entries (
    id             BIGSERIAL PRIMARY KEY,
    transaction_id BIGINT NOT NULL,
    wallet_id      BIGINT NOT NULL,
    entry_type     ledger_entry_type NOT NULL,
    amount         BIGINT NOT NULL,
    CONSTRAINT ledger_entries_transaction_id_fkey FOREIGN KEY (transaction_id) REFERENCES transactions (id),
    CONSTRAINT ledger_entries_wallet_id_fkey FOREIGN KEY (wallet_id) REFERENCES wallets (id),
    CONSTRAINT ledger_entries_amount_positive CHECK (amount > 0),
    CONSTRAINT ledger_entries_txn_wallet_type_key UNIQUE (transaction_id, wallet_id, entry_type)
);

CREATE INDEX ledger_entries_wallet_id_id_idx ON ledger_entries (wallet_id, id DESC);
