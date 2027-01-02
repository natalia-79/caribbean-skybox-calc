-- Private saved quotes and immutable calculation revisions.
-- Each private workspace is identified only by the SHA-256 hash of its access key.
CREATE SCHEMA IF NOT EXISTS saved_quotes;

CREATE TABLE saved_quotes.workspaces (
    owner_hash  text PRIMARY KEY CHECK (owner_hash ~ '^[0-9a-f]{64}$'),
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE saved_quotes.quotes (
    id                uuid PRIMARY KEY,
    owner_hash        text NOT NULL REFERENCES saved_quotes.workspaces (owner_hash) ON DELETE CASCADE,
    name              text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    notes             text NOT NULL DEFAULT '' CHECK (char_length(notes) <= 1000),
    version           integer NOT NULL DEFAULT 1 CHECK (version > 0),
    current_revision  integer NOT NULL DEFAULT 1 CHECK (current_revision BETWEEN 1 AND 50),
    created_at        timestamptz NOT NULL DEFAULT now(),
    updated_at        timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE saved_quotes.revisions (
    quote_id    uuid NOT NULL REFERENCES saved_quotes.quotes (id) ON DELETE CASCADE,
    revision    integer NOT NULL CHECK (revision BETWEEN 1 AND 50),
    snapshot    jsonb NOT NULL CHECK (jsonb_typeof(snapshot) = 'object'),
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (quote_id, revision)
);

CREATE INDEX quotes_owner_updated_idx
    ON saved_quotes.quotes (owner_hash, updated_at DESC, id DESC);
