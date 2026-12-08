-- +goose Up
-- This is derived metadata; authoritative diagrams stay in notebook Markdown.
ALTER TABLE objects ADD COLUMN diagram_type text NOT NULL DEFAULT '';
CREATE INDEX objects_diagrams ON objects (owner,scope,modified DESC,key) WHERE diagram_type<>'';

-- +goose Down
DROP INDEX objects_diagrams;
ALTER TABLE objects DROP COLUMN diagram_type;
