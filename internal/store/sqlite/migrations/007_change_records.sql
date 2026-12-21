ALTER TABLE changes ADD COLUMN previous_list_id INTEGER NOT NULL DEFAULT 0;
ALTER TABLE changes ADD COLUMN record TEXT;

DROP TRIGGER lists_created;
DROP TRIGGER lists_updated;
DROP TRIGGER items_created;
DROP TRIGGER items_updated;
DROP TRIGGER statuses_created;
DROP TRIGGER statuses_updated;

CREATE TRIGGER lists_created AFTER INSERT ON lists BEGIN
    INSERT INTO changes (entity, op, list_id, ref, record) VALUES ('list', 'created', NEW.id, NEW.id,
        json_object('id', NEW.id, 'name', NEW.name, 'assignee', NEW.assignee, 'archived', NEW.archived,
            'meta', json(NEW.meta), 'created_by', NEW.created_by, 'updated_by', NEW.updated_by,
            'created_at', NEW.created_at, 'updated_at', NEW.updated_at));
END;
CREATE TRIGGER lists_updated AFTER UPDATE ON lists BEGIN
    INSERT INTO changes (entity, op, list_id, ref, record) VALUES ('list', 'updated', NEW.id, NEW.id,
        json_object('id', NEW.id, 'name', NEW.name, 'assignee', NEW.assignee, 'archived', NEW.archived,
            'meta', json(NEW.meta), 'created_by', NEW.created_by, 'updated_by', NEW.updated_by,
            'created_at', NEW.created_at, 'updated_at', NEW.updated_at));
END;

CREATE TRIGGER items_created AFTER INSERT ON items BEGIN
    INSERT INTO changes (entity, op, list_id, ref, record) VALUES ('item', 'created', NEW.list_id, NEW.id,
        json_object('id', NEW.id, 'list_id', NEW.list_id, 'title', NEW.title, 'notes', NEW.notes,
            'status', NEW.status, 'assignee', NEW.assignee, 'rank', NEW.rank, 'meta', json(NEW.meta),
            'created_by', NEW.created_by, 'updated_by', NEW.updated_by,
            'created_at', NEW.created_at, 'updated_at', NEW.updated_at));
END;
CREATE TRIGGER items_updated AFTER UPDATE ON items BEGIN
    INSERT INTO changes (entity, op, list_id, ref, previous_list_id, record) VALUES ('item', 'updated', NEW.list_id, NEW.id,
        CASE WHEN OLD.list_id <> NEW.list_id THEN OLD.list_id ELSE 0 END,
        json_object('id', NEW.id, 'list_id', NEW.list_id, 'title', NEW.title, 'notes', NEW.notes,
            'status', NEW.status, 'assignee', NEW.assignee, 'rank', NEW.rank, 'meta', json(NEW.meta),
            'created_by', NEW.created_by, 'updated_by', NEW.updated_by,
            'created_at', NEW.created_at, 'updated_at', NEW.updated_at));
END;

CREATE TRIGGER statuses_created AFTER INSERT ON statuses BEGIN
    INSERT INTO changes (entity, op, ref, record) VALUES ('status', 'created', NEW.key,
        json_object('key', NEW.key, 'name', NEW.name, 'category', NEW.category, 'builtin', NEW.builtin, 'position', NEW.position));
END;
CREATE TRIGGER statuses_updated AFTER UPDATE ON statuses BEGIN
    INSERT INTO changes (entity, op, ref, record) VALUES ('status', 'updated', NEW.key,
        json_object('key', NEW.key, 'name', NEW.name, 'category', NEW.category, 'builtin', NEW.builtin, 'position', NEW.position));
END;
