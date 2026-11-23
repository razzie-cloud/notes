-- +goose Up
-- Preserve the current fallback for existing accounts without an explicit choice.
INSERT INTO notebook_preferences(owner,notebook_id)
SELECT DISTINCT ON (owner) owner,id FROM notebooks ORDER BY owner,name,id
ON CONFLICT(owner) DO NOTHING;

-- +goose StatementBegin
CREATE FUNCTION set_first_notebook_default() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 INSERT INTO notebook_preferences(owner,notebook_id)
 SELECT NEW.owner,NEW.id
 WHERE NOT EXISTS(SELECT 1 FROM notebooks WHERE owner=NEW.owner AND id<>NEW.id)
 ON CONFLICT(owner) DO NOTHING;
 RETURN NEW;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER notebooks_first_default AFTER INSERT ON notebooks
FOR EACH ROW EXECUTE FUNCTION set_first_notebook_default();

-- +goose Down
DROP TRIGGER notebooks_first_default ON notebooks;
DROP FUNCTION set_first_notebook_default();
