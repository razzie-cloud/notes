-- +goose Up
ALTER TABLE notebooks ADD COLUMN kind text NOT NULL DEFAULT 'notes' CHECK(kind IN ('notes','diagrams'));
ALTER TABLE objects DROP CONSTRAINT objects_kind_check;
ALTER TABLE objects ADD CONSTRAINT objects_kind_check CHECK(kind IN ('notes','attachments','diagrams'));
-- Book types cannot be changed underneath existing storage mappings/editors.
-- +goose StatementBegin
CREATE FUNCTION check_book_kind() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.kind<>OLD.kind THEN
  RAISE EXCEPTION 'book kind is immutable' USING ERRCODE='23514';
 END IF;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER notebooks_kind_immutable BEFORE UPDATE OF kind ON notebooks FOR EACH ROW EXECUTE FUNCTION check_book_kind();

-- +goose Down
-- Refuse to discard durable diagram-book settings during a downgrade.
-- +goose StatementBegin
DO $$ BEGIN
 IF EXISTS(SELECT 1 FROM notebooks WHERE kind='diagrams') THEN
  RAISE EXCEPTION 'remove diagram-book mappings before downgrading';
 END IF;
END $$;
-- +goose StatementEnd
DROP TRIGGER notebooks_kind_immutable ON notebooks;
DROP FUNCTION check_book_kind();
DELETE FROM objects WHERE kind='diagrams';
ALTER TABLE objects DROP CONSTRAINT objects_kind_check;
ALTER TABLE objects ADD CONSTRAINT objects_kind_check CHECK(kind IN ('notes','attachments'));
ALTER TABLE notebooks DROP COLUMN kind;
