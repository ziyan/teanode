CREATE INDEX "agent_fact_lesson" ON "agent_fact" ("agent_id", "id") INCLUDE ("superseded_by")
    WHERE "kind" = 'lesson' AND NOT "dormant";

-- The old model slug and its replacement digest sometimes indexed the same vectors.
DO $$
DECLARE
    duplicate_index regclass;
BEGIN
    FOR duplicate_index IN
        WITH candidates AS (
            SELECT idx.indexrelid, idx.indrelid, names.reltablespace,
                   substring(pg_get_indexdef(idx.indexrelid) FROM ' ON .*') AS definition,
                   names.relname ~ ('^' || left(tables.relname || '_v_', 30) || '[0-9a-f]{32}$') AS hashed,
                   names.relname ~ ('^' || tables.relname || '_v_[a-z0-9_]+$') AS legacy
            FROM pg_index idx
            JOIN pg_class names ON names.oid = idx.indexrelid
            JOIN pg_class tables ON tables.oid = idx.indrelid
            JOIN pg_am method ON method.oid = names.relam
            WHERE method.amname = 'hnsw' AND idx.indisvalid AND idx.indisready AND idx.indislive
              AND idx.indrelid IN ('agent_node_vector'::regclass, 'agent_fact_vector'::regclass,
                                   'agent_chunk_vector'::regclass, 'agent_overview_section_vector'::regclass,
                                   'mail_embedding'::regclass, 'photo_vector'::regclass)
        )
        SELECT old.indexrelid::regclass FROM candidates old
        WHERE old.legacy AND NOT old.hashed AND EXISTS (
            SELECT 1 FROM candidates kept
            WHERE kept.hashed AND kept.indrelid = old.indrelid
              AND kept.reltablespace = old.reltablespace AND kept.definition = old.definition
        )
    LOOP
        EXECUTE format('DROP INDEX %s', duplicate_index);
    END LOOP;
END $$;
