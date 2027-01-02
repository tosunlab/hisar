-- +goose Up
-- Attachments (docs/docs/security/items.md#attachments): the server keeps each file as chunks sealed with a key only the item's sealed details hold. size is
-- the plaintext size the uploading app declared; it fixes the number of chunks and the exact size of each sealed chunk.
-- An attachment belongs to one item and goes with it: a tombstone deletes it, and a move takes it to the new vault. The
-- reference to the item is checked at commit, so a move can take the attachments along before it writes the item.
CREATE TABLE attachments (
    id           uuid PRIMARY KEY,
    vault_id     uuid NOT NULL,
    item_id      uuid NOT NULL,
    size         bigint NOT NULL CHECK (size >= 0),
    chunk_count  integer NOT NULL CHECK (chunk_count >= 1),
    created_at   timestamptz NOT NULL DEFAULT now(),
    completed_at timestamptz,
    FOREIGN KEY (vault_id, item_id) REFERENCES items (vault_id, id) ON DELETE CASCADE DEFERRABLE INITIALLY DEFERRED
);
CREATE INDEX attachments_item ON attachments (vault_id, item_id);
CREATE INDEX attachments_incomplete ON attachments (created_at) WHERE completed_at IS NULL;

CREATE TABLE attachment_chunks (
    attachment_id uuid NOT NULL REFERENCES attachments (id) ON DELETE CASCADE,
    n             integer NOT NULL CHECK (n >= 0),
    ciphertext    bytea NOT NULL,
    PRIMARY KEY (attachment_id, n)
);

-- +goose Down
DROP TABLE attachment_chunks;
DROP TABLE attachments;
