-- Runs once, when PostgreSQL makes a new database: the application gets a role of its own without
-- SUPERUSER, which owns the database. See "Database role" in docs/deployment.md.
\getenv app_password APP_DB_PASSWORD
CREATE ROLE magellanica LOGIN PASSWORD :'app_password';
ALTER DATABASE :"DBNAME" OWNER TO magellanica;
-- Only a superuser may create it.
CREATE EXTENSION vector;
