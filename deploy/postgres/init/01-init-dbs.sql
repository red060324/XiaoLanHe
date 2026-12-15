-- Initialize dedicated LightRAG database alongside the primary XiaoLanHe database.
SELECT 'CREATE DATABASE lightrag'
WHERE NOT EXISTS (SELECT FROM pg_database WHERE datname = 'lightrag')\gexec

\c lightrag

CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS age;
LOAD 'age';
SET search_path = ag_catalog, "$user", public;
