-- +goose Up
-- Recently deleted items. A delete stays the tombstone every released app understands; a row here only remembers which
-- earlier revision in item_history held the item's content, so the item can be restored with the same ID. The row goes
-- with that history row (a key rotation replaces a vault's history, and deleting the item or the vault deletes both)
-- and with any later write of the item. PruneHistory keeps the revision for 30 days after deleted_at, whatever the
-- history retention.
CREATE TABLE item_trash (
    vault_id         uuid NOT NULL,
    id               uuid NOT NULL,
    revision         uuid NOT NULL,
    restore_revision uuid NOT NULL,
    deleted_at       timestamptz NOT NULL,
    deleted_by       text NOT NULL,
    PRIMARY KEY (vault_id, id),
    FOREIGN KEY (vault_id, id, restore_revision) REFERENCES item_history (vault_id, id, revision) ON DELETE CASCADE
);

CREATE INDEX item_trash_deleted_at_idx ON item_trash (deleted_at);

-- +goose Down
DROP TABLE item_trash;
