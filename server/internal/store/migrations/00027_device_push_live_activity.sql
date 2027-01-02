-- +goose Up
-- The push relay's handle for an iPhone's push-to-start token for approval Live Activities. It is a relay handle like
-- handle, so the server never holds the token itself, and only an iPhone that has a handle has one.
ALTER TABLE device_push
    ADD COLUMN live_activity_handle text CHECK (length(live_activity_handle) <= 8192),
    ADD CONSTRAINT device_push_live_activity_with_handle CHECK (live_activity_handle IS NULL OR handle IS NOT NULL);

-- +goose Down
ALTER TABLE device_push
    DROP CONSTRAINT device_push_live_activity_with_handle,
    DROP COLUMN live_activity_handle;
