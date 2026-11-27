# Reporte de auditoría — `EXPLAIN (ANALYZE, BUFFERS)` en PostgreSQL 16

**Laboratorio 6 — Normalización BCNF, MVCC e índices especializados**

**Dataset del script:** 50.000 abonados + 100.000 transacciones (`generate_series`).
**Motor medido:** PostgreSQL 16.6 (build Visual C++ 1942, 64 bits), `block_size = 8 kB`,
`shared_buffers = 128 MB`, `max_parallel_workers_per_gather = 2`.

> **Origen de las cifras:** todas las cifras de este reporte son **mediciones propias**
> obtenidas al ejecutar `01_schema_bcnf_y_outbox.sql` y
> `02_auditoria_mvcc_e_indices.sql`, no valores copiados de la guía. Comandos exactos:
>
> ```bash
> psql -h 127.0.0.1 -p 5433 -U postgres -d unefa_bss -f lab6_postgresql_bcnf_mvcc_indices/01_schema_bcnf_y_outbox.sql
> psql -h 127.0.0.1 -p 5433 -U postgres -d unefa_bss -f lab6_postgresql_bcnf_mvcc_indices/02_auditoria_mvcc_e_indices.sql
> ```
>
> Tiempos de poblado medidos por `\timing`: 50.000 abonados en **1.526 ms** y
> 100.000 transacciones en **3.109 ms**. Los tiempos absolutos dependen del equipo;
> lo reproducible es la **forma del plan** y el orden de magnitud de la mejora.

---

## 1. Fundamento: por qué el optimizador elige cada plan

PostgreSQL usa un **optimizador basado en costos (CBO)**. El costo total se estima con:

```text
Cost_Total = (N_seq_pages × seq_page_cost)
           + (N_rand_pages × random_page_cost)
           + (N_tuples × cpu_tuple_cost)
           + (N_index_evals × cpu_index_tuple_cost)
```

Valores por defecto:

| Parámetro | Valor | Significado |
|---|---:|---|
| `seq_page_cost` | 1.0 | Lectura secuencial de una página de 8 KB. |
| `random_page_cost` | 4.0 | Lectura aleatoria (bajar a ~1.1 en NVMe). |
| `cpu_tuple_cost` | 0.01 | Procesar una tupla. |
| `cpu_index_tuple_cost` | 0.005 | Procesar una entrada de índice. |

En `EXPLAIN (ANALYZE, BUFFERS)`:

- `cost=0.00..1977.00` → costo de arranque y costo total **estimados** (en unidades de `seq_page_cost`).
- `actual time=0.009..11.002` → tiempo real **medido** (primera fila y todas las filas).
- `shared hit=1352` → páginas servidas desde `shared_buffers` (RAM).
- `read=132` → páginas que sufrieron *cache miss* y fueron al SO/disco.
- `Heap Fetches: 11` → visitas a la tabla que el *Index Only Scan* no pudo evitar.

---

## 2. MVCC: lo que se observó en la consola

Fila auditada: abonado `+584140005000` (saldo inicial 6000 centavos), elegido para que el
débito de 1500 no viole `CHECK (saldo_centavos >= 0)`.

**Antes del `UPDATE`:**

```text
  ctid   | xmin | xmax |    msisdn     | saldo_centavos |                 metadata_jsonb
---------+------+------+---------------+----------------+-----------------------------------------------
 (135,5) |  760 |  761 | +584140005000 |           6000 | {"roaming": true, "banda_5g": "n78",
                                                          "antena_5g": "CCS-NORTE-01", "fabricante": "Samsung"}
Time: 0.483 ms
```

**Después de `BEGIN; SELECT ... FOR UPDATE; UPDATE ... - 1500; COMMIT;`:**

```text
   ctid    | xmin | xmax |    msisdn     | saldo_centavos
-----------+------+------+---------------+----------------
 (1351,14) |  766 |  766 | +584140005000 |           4500
Time: 0.214 ms
```

**Lectura correcta de estos números:**

1. El `ctid` salta de la página **135** a la página **1351**: la tupla vieja **no se
   sobrescribió**, se escribió una versión nueva en otra página (el *fillfactor* por
   defecto deja poco espacio libre en la página original).
2. El `xmin` cambia de **760** a **766**: la versión nueva la creó la transacción 766.
3. El `UPDATE` reportó `UPDATE 1` y tardó **1.562 ms**; el `SELECT ... FOR UPDATE` previo
   tomó el bloqueo pesimista en **0.230 ms**.
4. El campo `xmax` de la tupla **viva** muestra un valor no nulo (766) aunque la tupla
   está viva. No es un error de la demostración: el campo quedó con residuo del bloqueo
   y su `t_infomask` lo marca como inválido. Se verificó en la página física:

```text
 lp | t_xmin | t_xmax |  t_ctid   | infomask | infomask2
----+--------+--------+-----------+----------+-----------
 12 |    760 |    761 | (1351,12) |      992 |         9   <- versión vieja (muerta)
 13 |    760 |    761 | (1351,13) |      992 |         9   <- versión vieja (muerta)
 14 |    766 |    766 | (1351,14) |     2992 |         9   <- versión viva (HEAP_XMAX_INVALID)
```

La comprobación usó `pageinspect` (extensión opcional de contrib):

```sql
CREATE EXTENSION IF NOT EXISTS pageinspect;
SELECT lp, t_xmin, t_xmax, t_ctid, to_hex(t_infomask)
FROM heap_page_items(get_raw_page('abonados_bcnf', 1351)) WHERE lp BETWEEN 12 AND 16;
```

**Conclusión defendible:** PostgreSQL no modifica bytes en sitio. Inserta una versión
nueva, cambia `ctid` y `xmin`, y deja la versión anterior marcada con `t_xmax`
(761 en las tuplas 12 y 13). `VACUUM` marcará esas versiones como espacio reutilizable y
congelará los XID antiguos para evitar *wraparound*. `n_dead_tup` quedó en **0** tras el
`VACUUM` del script, con **50.000** tuplas vivas.

---

## 3. Comparativa de planes (mediciones reales)

| # | Consulta | Sin índice | Con índice | Mejora |
|---|---|---|---:|---:|
| 1 | `metadata_jsonb @> '{"antena_5g":"CCS-NORTE-01","roaming":true}'` | `Seq Scan`: **11.131 ms**, `shared hit=1352`, 50.000 filas descartadas | `Bitmap Index Scan` + `Bitmap Heap Scan` (GIN): **3.145 ms**, `shared hit=1360` | **3,54×** |
| 2 | `codigo_plan='PLAN_5G_PRO' AND estado_linea='ACTIVA'` | `Seq Scan`: **9.899 ms**, `shared hit=1352`, 34.314 filas descartadas | `Index Only Scan` (B-Tree covering): **3.459 ms**, `shared hit=2 read=132`, `Heap Fetches: 11` | **2,86×** |
| 3 | `created_at >= NOW() - INTERVAL '1 hour' ORDER BY created_at DESC` | `Seq Scan` + `Sort`: **15.210 ms**, `shared hit=2223` | `Bitmap Index Scan` (BRIN) + `Sort`: **1.816 ms**, `shared hit=197`, `lossy=192` | **8,38×** |

Los planes "sin índice" de las filas 2 y 3 se forzaron con
`SET enable_indexscan=off; SET enable_bitmapscan=off; SET enable_indexonlyscan=off;`
para medir el mismo dataset con el mismo hardware, en lugar de estimar la cifra.

### 3.1 Por qué la mejora del GIN es solo 3,54× y no cientos de veces

La consulta devuelve **5.000 de 50.000** filas (10 %). El *Bitmap Heap Scan* debe visitar
**los mismos 1352 bloques** que el `Seq Scan`, así que la ganancia viene de procesar menos
tuplas y de resolver la contención en el índice (`0.518 ms`), no de leer menos páginas.
Con un filtro más selectivo (por ejemplo una antena concreta de un solo día) la brecha
crece. Es la respuesta correcta a "¿por qué no siempre el índice gana por 100×?".

---

## 4. Salida real de `EXPLAIN (ANALYZE, BUFFERS)`

### 4.1 Antes del GIN — `Seq Scan` (11.131 ms)

```text
 Seq Scan on abonados_bcnf  (cost=0.00..1977.00 rows=4992 width=38) (actual time=0.009..11.002 rows=5000 loops=1)
   Filter: (metadata_jsonb @> '{"roaming": true, "antena_5g": "CCS-NORTE-01"}'::jsonb)
   Rows Removed by Filter: 45000
   Buffers: shared hit=1352
 Planning:
   Buffers: shared hit=5
 Planning Time: 0.050 ms
 Execution Time: 11.131 ms
```

### 4.2 Después del GIN — `Bitmap Heap Scan` (3.145 ms)

```text
 Bitmap Heap Scan on abonados_bcnf  (cost=55.76..1470.47 rows=5017 width=38) (actual time=0.630..2.978 rows=5000 loops=1)
   Recheck Cond: (metadata_jsonb @> '{"roaming": true, "antena_5g": "CCS-NORTE-01"}'::jsonb)
   Heap Blocks: exact=1352
   Buffers: shared hit=1360
   ->  Bitmap Index Scan on idx_abonados_metadata_gin  (cost=0.00..54.50 rows=5017 width=0) (actual time=0.518..0.518 rows=5000 loops=1)
         Index Cond: (metadata_jsonb @> '{"roaming": true, "antena_5g": "CCS-NORTE-01"}'::jsonb)
         Buffers: shared hit=8
 Planning:
   Buffers: shared hit=36
 Planning Time: 1.247 ms
 Execution Time: 3.145 ms
```

El índice se creó en **38.963 ms** (`CREATE INDEX` de la sección 3 del script).

### 4.3 B-Tree covering — `Index Only Scan` (3.459 ms)

```text
 Index Only Scan using idx_abonados_plan_estado_covering on abonados_bcnf
   (cost=0.41..824.82 rows=15633 width=22) (actual time=0.038..3.075 rows=15686 loops=1)
   Index Cond: ((codigo_plan = 'PLAN_5G_PRO'::text) AND (estado_linea = 'ACTIVA'::text))
   Heap Fetches: 11
   Buffers: shared hit=2 read=132
 Planning Time: 0.089 ms
 Execution Time: 3.459 ms
```

`Heap Fetches: 11` (no 0) porque el *Visibility Map* todavía no marcaba todas las páginas
como totalmente visibles después del poblado. Ese contador baja a 0 tras un `VACUUM` con
el mapa al día; es el indicador honesto de cuánto está aprovechando el motor el índice.

### 4.4 BRIN temporal — `Bitmap Index Scan` (1.816 ms)

```text
 Sort  (cost=2642.44..2651.00 rows=3426 width=32) (actual time=1.567..1.660 rows=3595 loops=1)
   Sort Key: created_at DESC
   Sort Method: quicksort  Memory: 293kB
   Buffers: shared hit=197
   ->  Bitmap Heap Scan on transacciones_bss  (cost=12.93..2441.29 rows=3426 width=32) (actual time=0.026..1.245 rows=3595 loops=1)
         Recheck Cond: (created_at >= (now() - '01:00:00'::interval))
         Rows Removed by Index Recheck: 5045
         Heap Blocks: lossy=192
         Buffers: shared hit=197
         ->  Bitmap Index Scan on idx_tx_created_brin  (cost=0.00..12.07 rows=11735 width=0) (actual time=0.021..0.021 rows=1920 loops=1)
               Index Cond: (created_at >= (now() - '01:00:00'::interval))
Execution Time: 1.816 ms
```

`lossy=192` y `Rows Removed by Index Recheck: 5045` son el efecto esperado del BRIN: cada
rango resume 64 páginas, así que devuelve bloques candidatos y el motor re-verifica la
condición. Aun así usa **197 buffers** frente a **2223** del `Seq Scan`.

---

## 5. Tamaño físico de los índices (medido)

| Índice | Tipo | Tamaño |
|---|---|---:|
| `idx_abonados_plan_estado_covering` | B-Tree `INCLUDE` | 3200 kB |
| `idx_tx_metadata_gin` | GIN `jsonb_path_ops` | 896 kB |
| `idx_abonados_metadata_gin` | GIN `jsonb_path_ops` | 328 kB |
| `idx_tx_created_brin` | BRIN (`pages_per_range=64`) | **24 kB** |

Tamaño total de las tablas: `transacciones_bss` **27 MB**, `abonados_bcnf` **19 MB**,
`catalogo_planes_bcnf` 40 kB, `outbox_events` 24 kB.

El BRIN ocupa **24 kB** para 100.000 transacciones: dos órdenes de magnitud menos que el
B-Tree de la clave primaria (4248 kB). Ese es el argumento de la defensa: el BRIN no es
más rápido por ser más pequeño, sino porque resume rangos correlacionados.

---

## 6. Por qué cada índice gana en su escenario

### 6.1 GIN (`jsonb_path_ops`)

- El índice invierte el documento: cada ruta/valor apunta a los `ctid` que lo contienen.
- `@>` (contención) se responde intersectando *posting lists*.
- `jsonb_path_ops` es más compacto que `jsonb_ops` porque indexa hashes de rutas.
- **No conviene** cuando la consulta devuelve una fracción grande de la tabla: el
  *Bitmap Heap Scan* termina leyendo los mismos bloques que el `Seq Scan` (caso medido).

### 6.2 B-Tree covering con `INCLUDE`

- Ordena por `(codigo_plan, estado_linea)`.
- `INCLUDE (msisdn, saldo_centavos)` agrega columnas al nivel hoja sin participar del orden.
- Si el *Visibility Map* está al día, responde con `Index Only Scan`; si no, paga
  `Heap Fetches` (11 en esta medición).

### 6.3 BRIN

- Guarda `MIN`/`MAX` de `created_at` cada 64 páginas.
- Sirve **solo con correlación física alta** entre el orden de inserción y la columna
  (series temporales, logs, CDR): aquí el poblado inserta con `NOW() - g seconds`.
- Puede producir falsos positivos (*lossy blocks*): 192 bloques y 5.045 filas
  re-verificadas en esta medición.

---

## 7. Cálculo de quórum y consistencia (enlace con el 2.º corte)

Para ScyllaDB con `RF = 3`:

```text
R + W > N
LOCAL_QUORUM: W = 2, R = 2  ->  2 + 2 = 4 > 3
```

Por el principio del palomar, todo conjunto de lectura y de escritura comparte al menos
una réplica, que tiene el valor con el timestamp más reciente. Ese es el fundamento de la
consistencia fuerte configurable que se usa en el Laboratorio 7.

---

## 8. Checklist de la defensa

- [x] Explicar la diferencia entre `ctid`, `xmin` y `xmax`.
- [x] Justificar por qué `UPDATE` no modifica la tupla en sitio.
- [x] Explicar `Seq Scan` vs. `Bitmap Index Scan` vs. `Index Only Scan`.
- [x] Justificar `jsonb_path_ops` vs. `jsonb_ops`.
- [x] Explicar por qué BRIN exige correlación física.
- [x] Leer un plan `EXPLAIN` e identificar el nodo más costoso.
- [ ] Explicar `FOR UPDATE SKIP LOCKED` y su relación con el outbox (se demuestra en el lab 8).

**Pregunta probable del docente:** *"¿Por qué el GIN solo mejora 3,5 veces?"* →
Porque la consulta devuelve el 10 % de la tabla y el *Bitmap Heap Scan* visita los mismos
1352 bloques que el `Seq Scan`; la ganancia está en el filtrado, no en la E/S. Con un
filtro más selectivo la diferencia crece.
