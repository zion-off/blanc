CREATE TABLE lists (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    name       TEXT    NOT NULL UNIQUE COLLATE NOCASE,
    assignee   TEXT    NOT NULL DEFAULT '',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE TABLE statuses (
    key      TEXT    PRIMARY KEY,
    name     TEXT    NOT NULL,
    category TEXT    NOT NULL CHECK (category IN ('open', 'active', 'closed')),
    builtin  INTEGER NOT NULL DEFAULT 0,
    position INTEGER NOT NULL
);

CREATE TABLE items (
    id         INTEGER PRIMARY KEY AUTOINCREMENT,
    list_id    INTEGER NOT NULL REFERENCES lists (id) ON DELETE CASCADE,
    title      TEXT    NOT NULL,
    notes      TEXT    NOT NULL DEFAULT '',
    status     TEXT    NOT NULL REFERENCES statuses (key) ON DELETE RESTRICT,
    assignee   TEXT    NOT NULL DEFAULT '',
    rank       TEXT    NOT NULL COLLATE BINARY,
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

CREATE INDEX items_list_rank ON items (list_id, rank, id);
CREATE INDEX items_status ON items (status);

CREATE TABLE changes (
    seq     INTEGER PRIMARY KEY AUTOINCREMENT,
    entity  TEXT    NOT NULL,
    op      TEXT    NOT NULL,
    list_id INTEGER NOT NULL DEFAULT 0,
    ref     TEXT    NOT NULL
);

CREATE TRIGGER lists_created AFTER INSERT ON lists BEGIN
    INSERT INTO changes (entity, op, list_id, ref) VALUES ('list', 'created', NEW.id, NEW.id);
END;
CREATE TRIGGER lists_updated AFTER UPDATE ON lists BEGIN
    INSERT INTO changes (entity, op, list_id, ref) VALUES ('list', 'updated', NEW.id, NEW.id);
END;
CREATE TRIGGER lists_deleted AFTER DELETE ON lists BEGIN
    INSERT INTO changes (entity, op, list_id, ref) VALUES ('list', 'deleted', OLD.id, OLD.id);
END;

CREATE TRIGGER items_created AFTER INSERT ON items BEGIN
    INSERT INTO changes (entity, op, list_id, ref) VALUES ('item', 'created', NEW.list_id, NEW.id);
END;
CREATE TRIGGER items_updated AFTER UPDATE ON items BEGIN
    INSERT INTO changes (entity, op, list_id, ref) VALUES ('item', 'updated', NEW.list_id, NEW.id);
END;
CREATE TRIGGER items_deleted AFTER DELETE ON items BEGIN
    INSERT INTO changes (entity, op, list_id, ref) VALUES ('item', 'deleted', OLD.list_id, OLD.id);
END;

CREATE TRIGGER statuses_created AFTER INSERT ON statuses BEGIN
    INSERT INTO changes (entity, op, ref) VALUES ('status', 'created', NEW.key);
END;
CREATE TRIGGER statuses_updated AFTER UPDATE ON statuses BEGIN
    INSERT INTO changes (entity, op, ref) VALUES ('status', 'updated', NEW.key);
END;
CREATE TRIGGER statuses_deleted AFTER DELETE ON statuses BEGIN
    INSERT INTO changes (entity, op, ref) VALUES ('status', 'deleted', OLD.key);
END;
