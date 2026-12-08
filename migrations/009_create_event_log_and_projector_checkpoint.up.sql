-- Migration 009: Create event log and projector checkpoint

CREATE TABLE event_log (
    seq BIGINT NOT NULL,
    event_idx SMALLINT NOT NULL,
    type TEXT NOT NULL,
    order_id BIGINT,
    payload JSONB NOT NULL,
    ts TIMESTAMPTZ NOT NULL,
    CONSTRAINT event_log_pkey
        PRIMARY KEY (seq, event_idx)
);

CREATE INDEX event_log_order_idx
    ON event_log (order_id, seq);

CREATE TABLE projector_checkpoint (
    name TEXT PRIMARY KEY,
    last_seq BIGINT NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
