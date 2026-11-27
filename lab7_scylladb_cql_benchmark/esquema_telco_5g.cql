-- ============================================================================
-- lab7_scylladb_cql_benchmark/esquema_telco_5g.cql
--
-- Modelado Query-First en ScyllaDB 5.4+:
--   * Keyspace con NetworkTopologyStrategy y RF=3.
--   * Time-Bucketing en la Partition Key para evitar Hot Partitions.
--   * Clustering Keys para rangos temporales eficientes.
--   * TWCS + TTL para series temporales inmutables.
--
-- Ejecucion:
--   docker exec -i scylla-node1 cqlsh < esquema_telco_5g.cql
-- ============================================================================

-- ----------------------------------------------------------------------------
-- 1. Keyspace distribuido
--    dc_guacara debe coincidir con el datacenter configurado en docker-compose
--    (--dc=dc_guacara). RF=3 permite LOCAL_QUORUM (2 nodos) y tolera 1 caida.
-- ----------------------------------------------------------------------------
CREATE KEYSPACE IF NOT EXISTS unefa_telco_5g
WITH replication = {
    'class': 'NetworkTopologyStrategy',
    'dc_guacara': 3
} AND durable_writes = true;

USE unefa_telco_5g;

-- ----------------------------------------------------------------------------
-- 2. Tabla de ingesta masiva de CDRs 5G (Query-First)
--
--    Consulta principal:
--      "Dame los CDR de un abonado en un dia, del mas reciente al mas antiguo"
--
--    Partition Key = (msisdn, bucket_fecha)
--      -> Murmur3(msisdn || bucket_fecha) decide nodo y shard.
--      -> El bucket diario acota la particion a 24 h de trafico (< 10 MB).
--
--    Clustering Keys = (timestamp_evento DESC, id_cdr ASC)
--      -> Orden fisico dentro de la particion; permite rangos por tiempo.
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS cdr_por_abonado_dia (
    msisdn              TEXT,       -- ITU-T E.164
    bucket_fecha        TEXT,       -- 'YYYY-MM-DD' (Time-Bucketing)
    timestamp_evento    TIMESTAMP,  -- 1ra Clustering Key (DESC)
    id_cdr              UUID,       -- 2da Clustering Key (unicidad)
    celda_5g_id         TEXT,
    consumo_kilobytes   BIGINT,
    costo_centavos      BIGINT,     -- int64, prohibido float IEEE 754
    tipo_red            TEXT,
    roaming             BOOLEAN,
    PRIMARY KEY ((msisdn, bucket_fecha), timestamp_evento, id_cdr)
)
WITH CLUSTERING ORDER BY (timestamp_evento DESC, id_cdr ASC)
AND compaction = {
    'class': 'TimeWindowCompactionStrategy',
    'compaction_window_unit': 'DAYS',
    'compaction_window_size': 1
}
AND default_time_to_live = 7776000   -- 90 dias
AND comment = 'CDR 5G particionado por abonado y ventana diaria; TWCS';

-- ----------------------------------------------------------------------------
-- 3. Guardia de idempotencia distribuida (RFC 7231 / Saga)
--    TTL de 24 h: la llave expira automaticamente como Tombstone.
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS registro_llaves_idempotencia (
    idempotency_key     UUID PRIMARY KEY,
    estado_http         INT,
    payload_respuesta   TEXT,
    creado_en           TIMESTAMP
)
WITH default_time_to_live = 86400;

-- ----------------------------------------------------------------------------
-- 4. Tabla de agregados por celda (consulta operativa del NOC)
--    Partition Key = (celda_5g_id, bucket_hora) para evitar hot partitions
--    cuando una radiobase recibe trafico masivo.
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS metricas_por_celda_hora (
    celda_5g_id         TEXT,
    bucket_hora         TEXT,       -- 'YYYY-MM-DD-HH'
    timestamp_evento    TIMESTAMP,
    abonados_activos    INT,
    latencia_p99_ms     INT,
    throughput_mbps     INT,
    PRIMARY KEY ((celda_5g_id, bucket_hora), timestamp_evento)
)
WITH CLUSTERING ORDER BY (timestamp_evento DESC)
AND compaction = {
    'class': 'TimeWindowCompactionStrategy',
    'compaction_window_unit': 'HOURS',
    'compaction_window_size': 1
}
AND default_time_to_live = 604800; -- 7 dias

-- ----------------------------------------------------------------------------
-- 5. Auditoria del anillo Murmur3 y consulta de rango
-- ----------------------------------------------------------------------------
CONSISTENCY LOCAL_QUORUM;

INSERT INTO cdr_por_abonado_dia (
    msisdn, bucket_fecha, timestamp_evento, id_cdr,
    celda_5g_id, consumo_kilobytes, costo_centavos, tipo_red, roaming
) VALUES (
    '+584144150522', '2026-11-15', '2026-11-15 14:30:00.000+0000', uuid(),
    'RAD-GUA-01', 51200, 150, '5G', false
);

-- token(...) muestra el hash Murmur3 de 64 bits de la Partition Key compuesta.
SELECT token(msisdn, bucket_fecha) AS token_murmur3,
       msisdn,
       bucket_fecha,
       timestamp_evento,
       costo_centavos
FROM cdr_por_abonado_dia
WHERE msisdn = '+584144150522'
  AND bucket_fecha = '2026-11-15'
LIMIT 10;

-- Rango temporal dentro de una misma particion (una sola lectura secuencial).
SELECT timestamp_evento, consumo_kilobytes, costo_centavos
FROM cdr_por_abonado_dia
WHERE msisdn = '+584144150522'
  AND bucket_fecha = '2026-11-15'
  AND timestamp_evento >= '2026-11-15 12:00:00.000+0000'
  AND timestamp_evento <= '2026-11-15 15:00:00.000+0000';

-- Verificacion de TWCS y TTL en el catalogo del sistema.
SELECT table_name, compaction, default_time_to_live
FROM system_schema.tables
WHERE keyspace_name = 'unefa_telco_5g';
