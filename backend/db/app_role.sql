-- Gives the application a database role without SUPERUSER and hands it the database and what the
-- superuser running this owns in it. Run it as that superuser, on the application's database; it
-- may run again at any time, as after restoring a dump made before the role existed. It creates the
-- role without a password: set one with \password.
-- PostgreSQL refuses REASSIGN OWNED for the superuser the database cluster was made with, so the
-- objects move one at a time. Those of extensions stay with the superuser.
DO $do$
DECLARE
    app CONSTANT text := 'magellanica';
    me oid := (SELECT oid FROM pg_roles WHERE rolname = current_user);
    item record;
BEGIN
    IF current_user = app THEN
        RAISE EXCEPTION 'run this as the superuser, not as %', app;
    END IF;
    IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = app) THEN
        EXECUTE format('CREATE ROLE %I LOGIN', app);
    END IF;
    EXECUTE format('ALTER ROLE %I LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS', app);
    -- Only a superuser may create it, so a migration of the role finds it there.
    CREATE EXTENSION IF NOT EXISTS vector;
    EXECUTE format('ALTER DATABASE %I OWNER TO %I', current_database(), app);

    FOR item IN
        SELECT nspname FROM pg_namespace
        WHERE nspowner = me AND nspname !~ '^pg_' AND nspname <> 'information_schema'
    LOOP
        EXECUTE format('ALTER SCHEMA %I OWNER TO %I', item.nspname, app);
    END LOOP;

    -- Tables take their indexes and the sequences of their columns with them.
    FOR item IN
        SELECT c.oid::regclass AS name,
            CASE c.relkind WHEN 'v' THEN 'VIEW' WHEN 'm' THEN 'MATERIALIZED VIEW' WHEN 'S' THEN 'SEQUENCE'
                WHEN 'f' THEN 'FOREIGN TABLE' ELSE 'TABLE' END AS kind
        FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
        WHERE c.relowner = me AND c.relkind IN ('r', 'p', 'v', 'm', 'S', 'f')
            AND n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
            AND NOT EXISTS (SELECT FROM pg_depend d WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid
                AND (d.deptype = 'e' OR c.relkind = 'S' AND d.deptype IN ('a', 'i') AND d.refclassid = 'pg_class'::regclass))
    LOOP
        EXECUTE format('ALTER %s %s OWNER TO %I', item.kind, item.name, app);
    END LOOP;

    -- Types of their own: not the row types of tables, nor the array types that follow.
    FOR item IN
        SELECT t.oid::regtype AS name
        FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace
        WHERE t.typowner = me AND n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
            AND (t.typtype IN ('e', 'd', 'r')
                OR t.typtype = 'c' AND (SELECT relkind FROM pg_class WHERE oid = t.typrelid) = 'c')
            AND NOT EXISTS (SELECT FROM pg_depend d WHERE d.classid = 'pg_type'::regclass AND d.objid = t.oid AND d.deptype = 'e')
    LOOP
        EXECUTE format('ALTER TYPE %s OWNER TO %I', item.name, app);
    END LOOP;

    FOR item IN
        SELECT p.oid::regprocedure AS name
        FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
        WHERE p.proowner = me AND n.nspname !~ '^pg_' AND n.nspname <> 'information_schema'
            AND NOT EXISTS (SELECT FROM pg_depend d WHERE d.classid = 'pg_proc'::regclass AND d.objid = p.oid AND d.deptype IN ('e', 'i'))
    LOOP
        EXECUTE format('ALTER ROUTINE %s OWNER TO %I', item.name, app);
    END LOOP;
END
$do$;
