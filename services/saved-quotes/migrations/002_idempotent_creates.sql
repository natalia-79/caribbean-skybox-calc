-- Retrying a create request with the same key returns the original quote.
ALTER TABLE saved_quotes.quotes
    ADD COLUMN idempotency_key text,
    ADD COLUMN request_hash text,
    ADD CONSTRAINT quotes_idempotency_pair
        CHECK ((idempotency_key IS NULL) = (request_hash IS NULL)),
    ADD CONSTRAINT quotes_idempotency_key_length
        CHECK (idempotency_key IS NULL OR char_length(idempotency_key) BETWEEN 1 AND 100);

CREATE UNIQUE INDEX quotes_owner_idempotency_idx
    ON saved_quotes.quotes (owner_hash, idempotency_key)
    WHERE idempotency_key IS NOT NULL;
