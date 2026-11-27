-- ============================================================================
-- lab6_postgresql_bcnf_mvcc_indices/01_schema_bcnf_y_outbox.sql
--
-- Normalizacion rigurosa hasta BCNF del esquema legado de facturacion
-- convergente + tabla Transactional Outbox.
--
-- Ejecucion:
--   psql -h localhost -U postgres -d unefa_bss -f 01_schema_bcnf_y_outbox.sql
--
-- Requisito: PostgreSQL 16+
-- ============================================================================

\set ON_ERROR_STOP on

-- ----------------------------------------------------------------------------
-- 0. ANTIPATRON LEGADO (se deja documentado, NO se crea)
-- ----------------------------------------------------------------------------
-- CREATE TABLE sabana_facturacion_legada (
--     id_suscripcion       UUID,
--     msisdn               VARCHAR(20),
--     codigo_plan          VARCHAR(15),
--     nombre_plan          VARCHAR(60),   -- Viola 3FN: codigo_plan -> nombre_plan
--     renta_plan_centavos  BIGINT,        -- Viola 3FN (dependencia transitiva)
--     bonos_csv            TEXT,          -- Viola 1FN: 'BONO5G,ROAMING,TV'
--     saldo_actual_flotante FLOAT         -- Viola FinTech: IEEE 754 para dinero
-- );
--
-- Anomalias de Codd que erradica la descomposicion:
--   Insercion : no se puede crear un plan sin abonados.
--   Actualizacion: cambiar el precio obliga a tocar 500.000 filas.
--   Borrado   : dar de baja al ultimo abonado borra el plan del catalogo.

BEGIN;

-- ----------------------------------------------------------------------------
-- 1. Catalogo maestro de planes (BCNF)
--    Determinante: codigo_plan (PK). nombre_plan es UNIQUE, por lo que toda
--    dependencia funcional no trivial nace de una superclave.
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS catalogo_planes_bcnf (
    codigo_plan          VARCHAR(20)  PRIMARY KEY,
    nombre_plan          VARCHAR(80)  NOT NULL UNIQUE,
    renta_basica_centavos BIGINT      NOT NULL CHECK (renta_basica_centavos > 0),
    cuota_datos_mb       BIGINT       NOT NULL CHECK (cuota_datos_mb >= 0),
    activo               BOOLEAN      NOT NULL DEFAULT TRUE,
    creado_en            TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- ----------------------------------------------------------------------------
-- 2. Raiz de Agregado Abonado/Suscripcion (BCNF)
--    Invariantes de dominio en la base:
--      * MSISDN ITU-T E.164.
--      * IMSI ITU-T E.212 (15 digitos).
--      * Saldo entero en centavos, nunca negativo.
--      * Estado finito.
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS abonados_bcnf (
    id_abonado            UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    msisdn                VARCHAR(16)  NOT NULL UNIQUE
                          CHECK (msisdn ~ '^\+[1-9][0-9]{6,14}$'),
    imsi                  CHAR(15)     NOT NULL UNIQUE
                          CHECK (imsi ~ '^[0-9]{15}$'),
    codigo_plan           VARCHAR(20)  NOT NULL
                          REFERENCES catalogo_planes_bcnf(codigo_plan)
                          ON UPDATE CASCADE ON DELETE RESTRICT,
    saldo_centavos        BIGINT       NOT NULL DEFAULT 0
                          CHECK (saldo_centavos >= 0),
    estado_linea          VARCHAR(20)  NOT NULL
                          CHECK (estado_linea IN ('ACTIVA', 'SUSPENDIDA', 'CANCELADA')),
    metadata_jsonb        JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    updated_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- ----------------------------------------------------------------------------
-- 3. Bitacora de transacciones BSS (BCNF)
--    metadata_jsonb conserva atributos dinamicos sin romper el nucleo relacional.
--    idempotency_key UNIQUE materializa la idempotencia de RFC 7231 en disco.
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS transacciones_bss (
    id_transaccion        UUID         PRIMARY KEY DEFAULT gen_random_uuid(),
    id_abonado            UUID         NOT NULL
                          REFERENCES abonados_bcnf(id_abonado) ON DELETE RESTRICT,
    idempotency_key       UUID         NOT NULL UNIQUE,
    monto_centavos        BIGINT       NOT NULL CHECK (monto_centavos > 0),
    tipo_transaccion      VARCHAR(24)  NOT NULL
                          CHECK (tipo_transaccion IN ('RECARGA', 'CARGO_CDR', 'AJUSTE', 'REEMBOLSO')),
    metadata_jsonb        JSONB        NOT NULL DEFAULT '{}'::jsonb,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW()
);

-- ----------------------------------------------------------------------------
-- 4. Transactional Outbox (BCNF)
--    El evento se inserta en la MISMA transaccion ACID que muta el agregado.
--    Un worker lo extrae con FOR UPDATE SKIP LOCKED y lo proyecta a ScyllaDB.
-- ----------------------------------------------------------------------------
CREATE TABLE IF NOT EXISTS outbox_events (
    event_id              UUID         PRIMARY KEY,
    aggregate_id          UUID         NOT NULL,
    aggregate_type        VARCHAR(40)  NOT NULL DEFAULT 'Suscripcion5G',
    event_type            VARCHAR(80)  NOT NULL,
    payload_jsonb         JSONB        NOT NULL,
    status                VARCHAR(20)  NOT NULL DEFAULT 'PENDING'
                          CHECK (status IN ('PENDING', 'PROCESSING', 'PROCESSED', 'FAILED')),
    retry_count           INTEGER      NOT NULL DEFAULT 0 CHECK (retry_count >= 0),
    last_error            TEXT,
    created_at            TIMESTAMPTZ  NOT NULL DEFAULT NOW(),
    processed_at          TIMESTAMPTZ
);

-- Indice parcial: el relay solo busca PENDING; no indexa historia ya procesada.
CREATE INDEX IF NOT EXISTS idx_outbox_pending_created
    ON outbox_events (created_at ASC)
    WHERE status = 'PENDING';

-- ----------------------------------------------------------------------------
-- 5. Trigger de updated_at (mantiene la trazabilidad del agregado)
-- ----------------------------------------------------------------------------
CREATE OR REPLACE FUNCTION fn_touch_updated_at()
RETURNS TRIGGER
LANGUAGE plpgsql
AS $$
BEGIN
    NEW.updated_at := NOW();
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS trg_abonados_touch ON abonados_bcnf;
CREATE TRIGGER trg_abonados_touch
    BEFORE UPDATE ON abonados_bcnf
    FOR EACH ROW
    EXECUTE FUNCTION fn_touch_updated_at();

COMMIT;

-- ----------------------------------------------------------------------------
-- 6. Justificacion BCNF (para la defensa oral)
-- ----------------------------------------------------------------------------
-- abonados_bcnf:
--   id_abonado -> todos los atributos (PK).
--   msisdn     -> id_abonado (UNIQUE NOT NULL): determinante es superclave.
--   imsi       -> id_abonado (UNIQUE NOT NULL): determinante es superclave.
--   codigo_plan NO determina ningun atributo no primo dentro de esta tabla
--   (el nombre y la renta viven en el catalogo), por lo que no hay transitivas.
--
-- transacciones_bss:
--   id_transaccion -> todos (PK).
--   idempotency_key -> id_transaccion (UNIQUE NOT NULL).
--   No hay dependencias parciales: la PK es simple.
--
-- outbox_events:
--   event_id -> todos (PK). No se guardan datos del agregado duplicados;
--   solo el payload serializado, que es el contrato del evento.
