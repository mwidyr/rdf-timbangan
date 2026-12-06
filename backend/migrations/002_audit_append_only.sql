-- 002: audit_logs is append-only (docs/07-audit-and-export.md). The application has no update/delete
-- endpoint for it; this trigger makes the database refuse them too, even from a manual query.
CREATE FUNCTION audit_logs_block_change() RETURNS trigger AS $$
BEGIN
    RAISE EXCEPTION 'audit_logs is append-only';
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER audit_logs_no_update_delete
    BEFORE UPDATE OR DELETE ON audit_logs
    FOR EACH ROW EXECUTE FUNCTION audit_logs_block_change();

-- Usernames are compared case-insensitively; the application stores them lowercase.
CREATE UNIQUE INDEX users_username_lower_idx ON users (lower(username));
