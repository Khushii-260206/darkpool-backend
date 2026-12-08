-- Migration 007: Create balances and API keys

CREATE TABLE balances (
    account_id UUID NOT NULL,
    asset_id UUID NOT NULL,
    available BIGINT NOT NULL DEFAULT 0,
    held BIGINT NOT NULL DEFAULT 0,
    CONSTRAINT balances_account_fk
        FOREIGN KEY (account_id)
        REFERENCES accounts(id),
    CONSTRAINT balances_asset_fk
        FOREIGN KEY (asset_id)
        REFERENCES assets(id),
    CONSTRAINT balances_pkey
        PRIMARY KEY (account_id, asset_id),
    CONSTRAINT balances_available_non_negative
        CHECK (available >= 0),
    CONSTRAINT balances_held_non_negative
        CHECK (held >= 0)
);

CREATE TABLE api_keys (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    account_id UUID NOT NULL,
    key_id_hash BYTEA NOT NULL UNIQUE,
    secret_encrypted BYTEA NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    revoked_at TIMESTAMPTZ,
    CONSTRAINT api_keys_account_fk
        FOREIGN KEY (account_id)
        REFERENCES accounts(id)
);
