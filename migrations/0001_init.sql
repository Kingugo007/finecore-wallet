BEGIN;

CREATE TABLE wallets (
    id                 TEXT        PRIMARY KEY,
    merchant_reference TEXT        NOT NULL,
    currency           CHAR(3)     NOT NULL,
    balance            BIGINT      NOT NULL DEFAULT 0,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT wallets_balance_non_negative CHECK (balance >= 0)
);

CREATE TABLE ledger_entries (
    id             BIGINT      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    transaction_id TEXT        NOT NULL,
    account_id     TEXT        NOT NULL,
    direction      TEXT        NOT NULL,
    amount         BIGINT      NOT NULL,
    currency       CHAR(3)     NOT NULL,
    operation      TEXT        NOT NULL,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT ledger_direction_valid CHECK (direction IN ('debit','credit')),
    CONSTRAINT ledger_amount_positive CHECK (amount > 0),
    CONSTRAINT ledger_operation_valid CHECK (operation IN ('fund','payout'))
);

CREATE INDEX idx_ledger_account ON ledger_entries (account_id, created_at);
CREATE INDEX idx_ledger_txn     ON ledger_entries (transaction_id);

CREATE TABLE disbursements (
    id               TEXT        PRIMARY KEY,
    wallet_id        TEXT        NOT NULL REFERENCES wallets(id),
    amount           BIGINT      NOT NULL,
    currency         CHAR(3)     NOT NULL,
    destination_bank TEXT        NOT NULL,
    account_number   TEXT        NOT NULL,
    status           TEXT        NOT NULL DEFAULT 'pending',
    description      TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT disbursements_amount_positive CHECK (amount > 0),
    CONSTRAINT disbursements_status_valid
        CHECK (status IN ('pending','processing','completed','failed'))
);

CREATE INDEX idx_disbursements_status ON disbursements (status, created_at);

CREATE TABLE idempotency_keys (
    operation           TEXT        NOT NULL,
    idempotency_key     TEXT        NOT NULL,
    wallet_id           TEXT        NOT NULL,
    request_hash        TEXT        NOT NULL,
    payload_fingerprint TEXT        NOT NULL,
    response_status     INT         NOT NULL,
    response_body       JSONB       NOT NULL,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (operation, idempotency_key),
    CONSTRAINT idempotency_operation_valid CHECK (operation IN ('fund','payout'))
);

CREATE INDEX idx_idem_fingerprint
    ON idempotency_keys (wallet_id, operation, payload_fingerprint, created_at);

INSERT INTO wallets (id, merchant_reference, currency, balance)
VALUES ('wlt_demo', 'merchant_demo', 'NGN', 0);

COMMIT;