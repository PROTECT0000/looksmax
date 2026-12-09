#!/bin/sh
# Creates the three database roles used by the app. Runs once on first container start.
#   looksmax_owner     - owns the schema, runs migrations, BYPASSRLS (needed by SECURITY DEFINER functions)
#   looksmax_app       - runtime role used by the API and workers, subject to row level security
#   looksmax_analytics - read-only role used by Grafana, may only read the analytics schema
set -eu
psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname "$POSTGRES_DB" <<SQL
CREATE ROLE looksmax_owner LOGIN PASSWORD '${LOOKSMAX_OWNER_PASSWORD}' NOSUPERUSER BYPASSRLS;
CREATE ROLE looksmax_app LOGIN PASSWORD '${LOOKSMAX_APP_PASSWORD}' NOSUPERUSER NOBYPASSRLS;
CREATE ROLE looksmax_analytics LOGIN PASSWORD '${LOOKSMAX_ANALYTICS_PASSWORD}' NOSUPERUSER NOBYPASSRLS;

ALTER DATABASE ${POSTGRES_DB} OWNER TO looksmax_owner;
ALTER SCHEMA public OWNER TO looksmax_owner;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO looksmax_app;

CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
CREATE EXTENSION IF NOT EXISTS pg_stat_statements;

CREATE DATABASE looksmax_test OWNER looksmax_owner;
SQL

psql -v ON_ERROR_STOP=1 --username "$POSTGRES_USER" --dbname looksmax_test <<SQL
ALTER SCHEMA public OWNER TO looksmax_owner;
REVOKE ALL ON SCHEMA public FROM PUBLIC;
GRANT USAGE ON SCHEMA public TO looksmax_app;
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
SQL
