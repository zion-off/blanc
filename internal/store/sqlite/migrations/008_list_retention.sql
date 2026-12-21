DROP TRIGGER lists_created;
DROP TRIGGER lists_updated;

ALTER TABLE lists ADD COLUMN auto_archive INTEGER NOT NULL DEFAULT 1;
ALTER TABLE lists ADD COLUMN auto_delete INTEGER NOT NULL DEFAULT 1;
ALTER TABLE lists ADD COLUMN archived_at INTEGER;
ALTER TABLE lists ADD COLUMN activity_at INTEGER NOT NULL DEFAULT 0;

-- The delete clock of a list archived before this migration starts now,
-- in microseconds since the epoch like every other time column, so the
-- first sweep does not delete lists archived long ago.
UPDATE lists SET
    archived_at = CASE WHEN archived THEN CAST(unixepoch('subsec') * 1000000 AS INTEGER) END,
    activity_at = MAX(created_at, updated_at, COALESCE((SELECT MAX(updated_at) FROM items WHERE items.list_id = lists.id), 0));

CREATE TRIGGER lists_created AFTER INSERT ON lists BEGIN
    INSERT INTO changes (entity, op, list_id, ref, record) VALUES ('list', 'created', NEW.id, NEW.id,
        json_object('id', NEW.id, 'name', NEW.name, 'assignee', NEW.assignee, 'archived', NEW.archived,
            'auto_archive', NEW.auto_archive, 'auto_delete', NEW.auto_delete,
            'meta', json(NEW.meta), 'created_by', NEW.created_by, 'updated_by', NEW.updated_by,
            'created_at', NEW.created_at, 'updated_at', NEW.updated_at,
            'archived_at', NEW.archived_at, 'activity_at', NEW.activity_at));
END;

-- Every change to a list stamps updated_at. Raising activity_at alone is
-- not a change, so it leaves out activity_at and sends no event.
CREATE TRIGGER lists_updated AFTER UPDATE OF name, assignee, archived, auto_archive, auto_delete, meta, updated_by, updated_at ON lists BEGIN
    INSERT INTO changes (entity, op, list_id, ref, record) VALUES ('list', 'updated', NEW.id, NEW.id,
        json_object('id', NEW.id, 'name', NEW.name, 'assignee', NEW.assignee, 'archived', NEW.archived,
            'auto_archive', NEW.auto_archive, 'auto_delete', NEW.auto_delete,
            'meta', json(NEW.meta), 'created_by', NEW.created_by, 'updated_by', NEW.updated_by,
            'created_at', NEW.created_at, 'updated_at', NEW.updated_at,
            'archived_at', NEW.archived_at, 'activity_at', NEW.activity_at));
END;

CREATE TRIGGER items_created_activity AFTER INSERT ON items BEGIN
    UPDATE lists SET activity_at = MAX(activity_at, NEW.updated_at) WHERE id = NEW.list_id;
END;
CREATE TRIGGER items_updated_activity AFTER UPDATE ON items BEGIN
    UPDATE lists SET activity_at = MAX(activity_at, NEW.updated_at) WHERE id IN (OLD.list_id, NEW.list_id);
END;
-- A delete carries no time, so it counts at the store's clock, in
-- microseconds since the epoch like every other time column.
CREATE TRIGGER items_deleted_activity AFTER DELETE ON items BEGIN
    UPDATE lists SET activity_at = MAX(activity_at, CAST(unixepoch('subsec') * 1000000 AS INTEGER)) WHERE id = OLD.list_id;
END;

CREATE TABLE settings (
    id                 INTEGER PRIMARY KEY CHECK (id = 1),
    archive_after_days INTEGER CHECK (archive_after_days >= 0),
    delete_after_days  INTEGER CHECK (delete_after_days >= 0)
);
