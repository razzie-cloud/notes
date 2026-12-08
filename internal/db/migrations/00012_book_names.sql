-- +goose Up
-- Version 11 may already have run before the per-kind name constraint was
-- introduced. Apply that change in its own version rather than editing history.
ALTER TABLE notebooks DROP CONSTRAINT IF EXISTS notebooks_owner_name_key;
-- +goose StatementBegin
DO $$ BEGIN
 IF NOT EXISTS (SELECT 1 FROM pg_constraint WHERE conrelid='notebooks'::regclass AND conname='notebooks_owner_kind_name_key') THEN
  ALTER TABLE notebooks ADD CONSTRAINT notebooks_owner_kind_name_key UNIQUE(owner,kind,name);
 END IF;
END $$;
-- +goose StatementEnd

-- +goose Down
-- Refuse the downgrade if names now legitimately repeat across book types.
ALTER TABLE notebooks DROP CONSTRAINT notebooks_owner_kind_name_key;
ALTER TABLE notebooks ADD CONSTRAINT notebooks_owner_name_key UNIQUE(owner,name);
