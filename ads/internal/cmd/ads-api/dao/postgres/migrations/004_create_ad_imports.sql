-- One row per bulk import, keyed by the Idempotency-Key the client sent. It is written in the same transaction as the
-- imported ads: a retry with the same key hits the primary key, and gets the identifiers of the ads created the first time.
CREATE TABLE ad_imports (
    user_id         UUID        NOT NULL,
    idempotency_key TEXT        NOT NULL,
    ad_ids          BIGINT[]    NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, idempotency_key)
);
