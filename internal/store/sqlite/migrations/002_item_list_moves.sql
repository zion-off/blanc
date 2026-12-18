DROP TRIGGER items_updated;

CREATE TRIGGER items_updated AFTER UPDATE ON items BEGIN
    INSERT INTO changes (entity, op, list_id, ref) VALUES ('item', 'updated', NEW.list_id, NEW.id);
    INSERT INTO changes (entity, op, list_id, ref)
        SELECT 'item', 'updated', OLD.list_id, OLD.id WHERE OLD.list_id <> NEW.list_id;
END;
