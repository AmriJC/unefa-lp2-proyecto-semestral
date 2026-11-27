-- ============================================================================
-- lab6_postgresql_bcnf_mvcc_indices/02_auditoria_mvcc_e_indices.sql
--
-- 1. Pobla 50.000 abonados y 100.000 transacciones con generate_series().
-- 2. Demuestra MVCC inspeccionando ctid, xmin y xmax antes/despues de UPDATE.
-- 3. Compara EXPLAIN (ANALYZE, BUFFERS) antes y despues de indices GIN/BRIN
--    y de un B-Tree covering con INCLUDE.
--
-- Ejecucion:
--   psql -h localhost -U postgres -d unefa_bss -f 02_auditoria_mvcc_e_indices.sql
--
-- NOTA: VACUUM no puede ejecutarse dentro de un bloque de transaccion.
-- ============================================================================

\set ON_ERROR_STOP on
\timing on

-- ----------------------------------------------------------------------------
-- 1. Catalogos de prueba
-- ----------------------------------------------------------------------------
INSERT INTO catalogo_planes_bcnf
    (codigo_plan, nombre_plan, renta_basica_centavos, cuota_datos_mb)
VALUES
    ('PLAN_5G_PRO',     'Plan Corporativo 5G 100 GB', 2500, 102400),
    ('PLAN_4G_BASICO',  'Plan Basico 4G 10 GB',        900,  10240),
    ('PLAN_FIBRA',      'Plan Fibra Hogar 300 Mbps',  1800, 307200)
ON CONFLICT (codigo_plan) DO NOTHING;

-- ----------------------------------------------------------------------------
-- 2. Poblado masivo (50.000 abonados)
--    MSISDN: +58414 + 7 digitos  -> cumple E.164
--    IMSI  : 73402 + 10 digitos  -> 15 digitos (E.212)
-- ----------------------------------------------------------------------------
INSERT INTO abonados_bcnf
    (id_abonado, msisdn, imsi, codigo_plan, saldo_centavos, estado_linea,
     metadata_jsonb, created_at)
SELECT
    gen_random_uuid(),
    '+58414' || lpad(g::text, 7, '0'),
    '73402' || lpad(g::text, 10, '0'),
    (ARRAY['PLAN_5G_PRO', 'PLAN_4G_BASICO', 'PLAN_FIBRA'])[1 + (g % 3)::int],
    1000 + (g % 100000),
    CASE WHEN g % 17 = 0 THEN 'SUSPENDIDA' ELSE 'ACTIVA' END,
    jsonb_build_object(
        'antena_5g',   'CCS-NORTE-' || lpad(((g % 10) + 1)::text, 2, '0'),
        'roaming',     (g % 5 = 0),
        'fabricante',  CASE WHEN g % 2 = 0 THEN 'Samsung' ELSE 'Xiaomi' END,
        'banda_5g',    CASE WHEN g % 4 = 0 THEN 'n78' ELSE 'n41' END
    ),
    NOW() - (g || ' minutes')::interval
FROM generate_series(1, 50000) AS g
ON CONFLICT (msisdn) DO NOTHING;

-- ----------------------------------------------------------------------------
-- 3. Poblado de 100.000 transacciones (para el indice BRIN temporal)
-- ----------------------------------------------------------------------------
WITH abonados_numerados AS (
    SELECT id_abonado, row_number() OVER (ORDER BY msisdn) AS rn
    FROM abonados_bcnf
)
INSERT INTO transacciones_bss
    (id_transaccion, id_abonado, idempotency_key, monto_centavos,
     tipo_transaccion, metadata_jsonb, created_at)
SELECT
    gen_random_uuid(),
    a.id_abonado,
    gen_random_uuid(),
    100 + (g % 50000),
    'CARGO_CDR',
    jsonb_build_object(
        'antena_5g', 'CCS-NORTE-' || lpad(((g % 10) + 1)::text, 2, '0'),
        'roaming',   (g % 5 = 0),
        'celda_5g',  'RAD-GUA-' || lpad((g % 64)::text, 2, '0')
    ),
    NOW() - (g || ' seconds')::interval
FROM generate_series(1, 100000) AS g
JOIN abonados_numerados a ON a.rn = 1 + (g % 50000)
ON CONFLICT (idempotency_key) DO NOTHING;

ANALYZE catalogo_planes_bcnf;
ANALYZE abonados_bcnf;
ANALYZE transacciones_bss;

\echo ''
\echo '=============================================================='
\echo ' 1. AUDITORIA MVCC: ctid, xmin, xmax ANTES del UPDATE'
\echo '=============================================================='

-- Se elige un abonado con saldo 6000 (g=5000) para que el debito de 1500
-- no viole el CHECK (saldo_centavos >= 0).
SELECT ctid, xmin, xmax, msisdn, saldo_centavos, metadata_jsonb
FROM abonados_bcnf
WHERE msisdn = '+584140005000';

\echo ''
\echo '--> UPDATE de -1500 centavos con bloqueo pesimista FOR UPDATE'
BEGIN;
SELECT saldo_centavos
FROM abonados_bcnf
WHERE msisdn = '+584140005000'
FOR UPDATE;

UPDATE abonados_bcnf
SET saldo_centavos = saldo_centavos - 1500
WHERE msisdn = '+584140005000';
COMMIT;

\echo ''
\echo '--> La tupla NO se sobrescribio: PostgreSQL creo una nueva version.'
\echo '--> Observe el nuevo ctid y el nuevo xmin; la version vieja queda con xmax.'
SELECT ctid, xmin, xmax, msisdn, saldo_centavos
FROM abonados_bcnf
WHERE msisdn = '+584140005000';

\echo ''
\echo '=============================================================='
\echo ' 2. EXPLAIN ANTES DEL INDICE GIN (Seq Scan + parseo de JSONB)'
\echo '=============================================================='

EXPLAIN (ANALYZE, BUFFERS)
SELECT id_abonado, msisdn, saldo_centavos
FROM abonados_bcnf
WHERE metadata_jsonb @> '{"antena_5g": "CCS-NORTE-01", "roaming": true}'::jsonb;

\echo ''
\echo '=============================================================='
\echo ' 3. CREACION DE INDICES ESPECIALIZADOS'
\echo '=============================================================='

-- A) GIN invertido sobre JSONB (clase de operadores compacta jsonb_path_ops).
CREATE INDEX IF NOT EXISTS idx_abonados_metadata_gin
    ON abonados_bcnf USING gin (metadata_jsonb jsonb_path_ops);

-- B) GIN sobre la bitacora de transacciones (metadatos dinamicos).
CREATE INDEX IF NOT EXISTS idx_tx_metadata_gin
    ON transacciones_bss USING gin (metadata_jsonb jsonb_path_ops);

-- C) B-Tree covering: permite Index-Only Scan sin tocar el Heap.
CREATE INDEX IF NOT EXISTS idx_abonados_plan_estado_covering
    ON abonados_bcnf (codigo_plan, estado_linea)
    INCLUDE (msisdn, saldo_centavos);

-- D) BRIN sobre la serie temporal: resume Min/Max por rango de paginas.
CREATE INDEX IF NOT EXISTS idx_tx_created_brin
    ON transacciones_bss USING brin (created_at)
    WITH (pages_per_range = 64);

VACUUM ANALYZE abonados_bcnf;
VACUUM ANALYZE transacciones_bss;

\echo ''
\echo '=============================================================='
\echo ' 4. EXPLAIN DESPUES DEL INDICE GIN (Bitmap Index Scan)'
\echo '=============================================================='

EXPLAIN (ANALYZE, BUFFERS)
SELECT id_abonado, msisdn, saldo_centavos
FROM abonados_bcnf
WHERE metadata_jsonb @> '{"antena_5g": "CCS-NORTE-01", "roaming": true}'::jsonb;

\echo ''
\echo '=============================================================='
\echo ' 5. EXPLAIN DEL B-TREE COVERING (Index-Only Scan, Heap Fetches: 0)'
\echo '=============================================================='

EXPLAIN (ANALYZE, BUFFERS)
SELECT msisdn, saldo_centavos
FROM abonados_bcnf
WHERE codigo_plan = 'PLAN_5G_PRO'
  AND estado_linea = 'ACTIVA';

\echo ''
\echo '=============================================================='
\echo ' 6. EXPLAIN DEL BRIN EN LA BITACORA TEMPORAL'
\echo '=============================================================='

EXPLAIN (ANALYZE, BUFFERS)
SELECT id_transaccion, monto_centavos, created_at
FROM transacciones_bss
WHERE created_at >= NOW() - INTERVAL '1 hour'
ORDER BY created_at DESC;

\echo ''
\echo '=============================================================='
\echo ' 7. TAMANO FISICO DE LOS INDICES'
\echo '=============================================================='

SELECT
    indexrelname AS indice,
    pg_size_pretty(pg_relation_size(indexrelid)) AS tamano
FROM pg_stat_user_indexes
WHERE relname IN ('abonados_bcnf', 'transacciones_bss')
ORDER BY pg_relation_size(indexrelid) DESC;

\echo ''
\echo '=============================================================='
\echo ' 8. CONSULTA DEL OUTBOX (patron SKIP LOCKED)'
\echo '=============================================================='

-- Simula la extraccion concurrente sin bloquear a otros workers.
SELECT event_id, event_type, status, created_at
FROM outbox_events
WHERE status = 'PENDING'
ORDER BY created_at ASC
LIMIT 25
FOR UPDATE SKIP LOCKED;
