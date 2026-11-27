# Proyecto Semestral — Lenguaje de Programación II

**BSS Convergente TelCo/FinTech: de la memoria física al Outbox poligloto**

| Dato | Valor |
|---|---|
| Universidad | UNEFA — Vicerrectorado Académico |
| Carrera | Ingeniería de Sistemas |
| Asignatura | Lenguaje de Programación II |
| Sección | 05S-2629-D1 (Turno Diurno) |
| Semestre / Período | 5.º semestre — Período 2-2026 |
| Docente | Ing. Alonzo de Jesús Centeno Sánchez |
| Modalidad | Desarrollo Práctico en Computador — LAB 04 / Aula 34 |
| Evaluación | 1.er corte 5 % + 2.º corte 5 % (defensa oral presencial) |

---

## 1. Integrantes

> El docente exige que la auditoría de Git muestre **commits reales de ambos**
> integrantes. Cada persona debe commitear con su propia identidad configurada
> (`git config user.name` / `user.email`); no se deben inventar autores.

| # | Nombre y apellido | Cédula | Usuario GitHub |
|---|---|---|---|
| 1 | Mariangel Peña | `V-32125414` | `@Mpena-32125414` |
| 2 | Amri Cuello | `V-31932800` | `@ACuello-31932800` |

Repositorio oficial: `https://github.com/ACuello-31932800/unefa-lp2-proyecto-semestral`

---

## 2. Resumen ejecutivo

El repositorio implementa, de forma integrada, los **8 laboratorios** del semestre.
No son ejercicios aislados: todos convergen en un **BSS (Business Support System)
convergente** para un operador TelCo/FinTech, con montos siempre en centavos
enteros (`int64`), numeración ITU-T E.164 y trazabilidad por eventos.

| Fase | Laboratorios | Resultado integrado |
|---|---|---|
| 1.er corte | 1 → 4 | Perfilado de memoria, pasarela hexagonal idempotente, panel NOC React/Svelte y motor antifraude poligloto |
| 2.º corte | 5 → 8 | Agregado DDD + gRPC + Circuit Breaker/Saga, PostgreSQL 16 en BCNF con MVCC e índices, ScyllaDB con Time-Bucketing y Outbox transaccional CQRS |

**Mapa de tecnologías**

| Capa | Tecnología | Laboratorio |
|---|---|---|
| Memoria y bajo nivel | C11/C17, Go (Escape Analysis) | 1 |
| Arquitectura de dominio | Go 1.22, Hexagonal, SOLID, OpenAPI 3.1 | 2 |
| Presentación reactiva | React 19 / Next.js 15, Svelte 5 Runes | 3 |
| Concurrencia poliglota | Rust, Go, Node.js, Python 3.12, PHP 8.3 | 4 |
| Dominio distribuido | DDD, gRPC/Protobuf v3, Circuit Breaker, Saga | 5 |
| Persistencia relacional | PostgreSQL 16, BCNF, MVCC, GIN/BRIN | 6 |
| Persistencia NoSQL | ScyllaDB 5.4, CQL, TWCS, quórum | 7 |
| Integración | Transactional Outbox, CQRS, `SKIP LOCKED` | 8 |

---

## 3. Estructura del repositorio

```text
unefa-lp2-proyecto-semestral/
├── README.md
├── Makefile
├── docker-compose.yml                     # PostgreSQL 16 + cluster ScyllaDB 5.4 (RF=3)
├── .gitignore
├── docs/
│   └── defensa_oral.md                    # banco de preguntas y respuestas
├── lab1_memoria_y_complejidad/
│   ├── cdr_memory_profiler.c
│   ├── escape_analyzer.go
│   └── fta_buffer_overflow.md
├── lab2_arquitectura_hexagonal/
│   ├── go.mod
│   ├── contracts/openapi_topup.yaml
│   ├── internal/
│   │   ├── domain/transaccion.go
│   │   ├── ports/interfaces.go
│   │   ├── application/servicio_recarga.go
│   │   └── adapters/memory_adapter.go
│   └── cmd/api/main.go
├── lab3_frontend_reactivo/
│   ├── nextjs_react19_vdom/TelemetryPanelClient.tsx
│   ├── svelte5_runes_aot/+page.svelte
│   └── comparativa_web_vitals.md
├── lab4_backend_poliglota/
│   ├── rust_antifraude/motor_antifraude.rs
│   ├── go_worker_pool/worker_pool.go
│   └── runtimes_alto_nivel/
│       ├── node_crypto_worker.mjs
│       ├── python_async_validator.py
│       └── php_jit_tariff_engine.php
├── lab5_ddd_grpc_y_resiliencia/
│   ├── proto/billing_bss.proto
│   └── cmd/bss_saga_engine.go
├── lab6_postgresql_bcnf_mvcc_indices/
│   ├── 01_schema_bcnf_y_outbox.sql
│   ├── 02_auditoria_mvcc_e_indices.sql
│   └── reporte_explain_buffers.md
├── lab7_scylladb_cql_benchmark/
│   ├── esquema_telco_5g.cql
│   ├── cmd/scylla_bench.go                # simulación local (comando exigido)
│   └── real/                              # anexo: gocql contra el cluster
│       ├── go.mod
│       └── main.go
└── lab8_transactional_outbox_cqrs/
    ├── cmd/polyglot_outbox_worker.go      # simulación local (comando exigido)
    └── real/                              # anexo: pgx/v5 + gocql reales
        ├── go.mod
        └── main.go
```

> Las carpetas `real/` son **anexos de producción**: no sustituyen a los archivos
> exigidos por la guía, que se ejecutan sin Docker. Se incluyen para demostrar
> que el mismo diseño funciona contra PostgreSQL 16 y ScyllaDB 5.4 reales.

---

## 4. Arquitectura C4

### 4.1 Nivel 1 — Contexto

```mermaid
flowchart LR
    abonado(["Abonado 5G<br/>[Persona]"])
    operador(["Operador NOC<br/>[Persona]"])
    banco(["Pasarela Bancaria<br/>[Sistema externo]"])
    ocs(["OCS 3GPP<br/>[Sistema externo]"])

    subgraph bss["BSS Convergente [Software System]"]
        direccion["Recargas, facturación,<br/>antifraude y proyección CQRS"]
    end

    abonado -->|"Recarga saldo<br/>HTTPS / JSON"| bss
    operador -->|"Consulta telemetría<br/>HTTPS"| bss
    bss -->|"Cobra con Idempotency-Key<br/>HTTPS"| banco
    bss -->|"Aprovisiona QoS 5G<br/>gRPC / HTTP2"| ocs

    classDef persona fill:#dbeafe,stroke:#1d4ed8,color:#0f172a
    classDef externo fill:#fee2e2,stroke:#b91c1c,color:#0f172a
    classDef sistema fill:#dcfce7,stroke:#15803d,color:#0f172a
    class abonado,operador persona
    class banco,ocs externo
    class bss,direccion sistema
```

### 4.2 Nivel 2 — Contenedores

```mermaid
flowchart TB
    subgraph clientes["Clientes"]
        panel["Panel NOC<br/>[Contenedor: React 19 / Svelte 5]"]
        api["Cliente API<br/>[Contenedor: HTTPS]"]
    end

    subgraph nucleo["Núcleo del BSS"]
        gw["TopUp Gateway<br/>[Go · Hexagonal]"]
        saga["Saga Engine<br/>[Go · gRPC]"]
        worker["Outbox Worker<br/>[Go · Worker Pool]"]
    end

    subgraph datos["Persistencia poliglota"]
        pg[("PostgreSQL 16<br/>[BCNF · ACID · outbox]")]
        scylla[("ScyllaDB 5.4<br/>[CQL · RF=3 · TWCS]")]
    end

    api -->|"PUT/POST /v1/topups"| gw
    gw -->|"INSERT transacción + outbox<br/>misma transacción ACID"| pg
    gw -->|"AuthorizeAndChargeDataSession"| saga
    saga -->|"Debita saldo / compensa"| pg
    worker -->|"SELECT ... FOR UPDATE SKIP LOCKED"| pg
    worker -->|"Upsert CDR · LOCAL_QUORUM"| scylla
    panel -->|"Telemetría 20 Hz"| scylla

    classDef contenedor fill:#e0f2fe,stroke:#0369a1,color:#0f172a
    classDef almacen fill:#fef9c3,stroke:#a16207,color:#0f172a
    class gw,saga,worker,panel,api contenedor
    class pg,scylla almacen
```

**Regla de dependencia:** el dominio (`internal/domain`) no importa HTTP, SQL ni
frameworks. Su inestabilidad es `I = Ce / (Ca + Ce) = 0 / (Ca + 0) = 0`.

---

## 5. Requisitos y toolchain

| Herramienta | Versión mínima | Uso |
|---|---|---|
| GCC | C11 / C17 | Lab 1 |
| Go | 1.22+ | Labs 1, 2, 4, 5, 7, 8 |
| Rust | 1.78+ | Lab 4 |
| Node.js | 20+ | Lab 3 (scaffolds) y Lab 4 |
| Python | 3.12+ | Lab 4 |
| PHP | 8.3+ | Lab 4 |
| PostgreSQL | 16 | Lab 6 |
| ScyllaDB | 5.4+ | Labs 7 y 8 |
| Docker + Compose v2 | 24+ | Infraestructura del 2.º corte |
| `protoc` + plugins Go | 3.20+ | Lab 5 (opcional) |

---

## 6. Guía de ejecución

### 6.1 Comandos oficiales (Linux / LAB 04)

```bash
# ---------- 1er corte ----------
gcc -Wall -Wextra -Werror -O0 lab1_memoria_y_complejidad/cdr_memory_profiler.c -o cdr_profiler && ./cdr_profiler
go build -gcflags="-m" lab1_memoria_y_complejidad/escape_analyzer.go
go run lab1_memoria_y_complejidad/escape_analyzer.go

cd lab2_arquitectura_hexagonal && go vet ./... && go run ./cmd/api/main.go && cd ..

rustc -O lab4_backend_poliglota/rust_antifraude/motor_antifraude.rs -o motor_antifraude && ./motor_antifraude
go run -race lab4_backend_poliglota/go_worker_pool/worker_pool.go
node lab4_backend_poliglota/runtimes_alto_nivel/node_crypto_worker.mjs
python3 lab4_backend_poliglota/runtimes_alto_nivel/python_async_validator.py
php lab4_backend_poliglota/runtimes_alto_nivel/php_jit_tariff_engine.php

# ---------- 2.º corte ----------
docker compose up -d
psql -h localhost -U postgres -d unefa_bss -f lab6_postgresql_bcnf_mvcc_indices/01_schema_bcnf_y_outbox.sql
psql -h localhost -U postgres -d unefa_bss -f lab6_postgresql_bcnf_mvcc_indices/02_auditoria_mvcc_e_indices.sql

docker exec -i scylla-node1 cqlsh < lab7_scylladb_cql_benchmark/esquema_telco_5g.cql
go run -race lab7_scylladb_cql_benchmark/cmd/scylla_bench.go
go run -race lab8_transactional_outbox_cqrs/cmd/polyglot_outbox_worker.go

# ---------- Todo automatizado ----------
make all
```

### 6.2 Windows (PowerShell)

```powershell
gcc -Wall -Wextra -Werror -O0 lab1_memoria_y_complejidad/cdr_memory_profiler.c -o cdr_profiler.exe
.\cdr_profiler.exe
go run lab1_memoria_y_complejidad/escape_analyzer.go

Push-Location lab2_arquitectura_hexagonal; go vet ./...; go run ./cmd/api/main.go; Pop-Location

rustc -O lab4_backend_poliglota/rust_antifraude/motor_antifraude.rs -o motor_antifraude.exe
.\motor_antifraude.exe
go run -race lab4_backend_poliglota/go_worker_pool/worker_pool.go
node lab4_backend_poliglota/runtimes_alto_nivel/node_crypto_worker.mjs
python lab4_backend_poliglota/runtimes_alto_nivel/python_async_validator.py
php lab4_backend_poliglota/runtimes_alto_nivel/php_jit_tariff_engine.php

go run -race lab5_ddd_grpc_y_resiliencia/cmd/bss_saga_engine.go
go run -race lab7_scylladb_cql_benchmark/cmd/scylla_bench.go
go run -race lab8_transactional_outbox_cqrs/cmd/polyglot_outbox_worker.go
```

> En Windows, `make` requiere Git Bash/WSL. Si se usa, ajustar:
> `make lab4 PYTHON=python RUST_BIN=motor_antifraude.exe`

### 6.3 Contraseña y conexión por defecto

| Servicio | Host | Puerto | Credenciales |
|---|---|---|---|
| PostgreSQL 16 | `localhost` | `5432` | `postgres` / `postgres`, base `unefa_bss` |
| ScyllaDB 5.4 | `localhost` | `9042` | sin autenticación (laboratorio) |

---

## 7. Laboratorios

### Laboratorio 1 — Memoria física, padding, Escape Analysis y Big-O

**Archivos:** `cdr_memory_profiler.c`, `escape_analyzer.go`, `fta_buffer_overflow.md`.

#### 7.1.1 Resultado determinista del perfilado en C

El programa imprime direcciones de `.text`, `.data`, `.bss`, Stack y Heap, y el
mapa de offsets. Los valores de `sizeof` son **calculables y verificables** con
el binario (no dependen de una medición empírica):

| Estructura | `sizeof` | Registros por línea L1 (64 B) | RAM para 10.000.000 |
|---|---:|---:|---:|
| `CDR_Desalineado` | 32 B | 2 | 320.000.000 B ≈ 305,18 MiB |
| `CDR_Optimizado` | 24 B | 2 | 240.000.000 B ≈ 228,88 MiB |
| **Ahorro** | **8 B (25 %)** | — | **80.000.000 B ≈ 76,29 MiB** |

Mapa de offsets (x86-64 / ARM64):

```text
CDR_Desalineado                     CDR_Optimizado
0  tipo_red        (1 B)            0  imsi_abonado    (8 B)
8  imsi_abonado    (8 B, 7 de pad)  8  celda_id        (4 B)
16 bandera_roaming (1 B)           12  puerto_origen   (2 B)
20 celda_id        (4 B, 3 de pad) 14  tipo_red        (1 B)
24 codigo_estado   (1 B)           15  bandera_roaming (1 B)
26 puerto_origen   (2 B, 1 de pad) 16  codigo_estado   (1 B)
32 sizeof (4 de cola)              24 sizeof (7 de cola)
```

**Lectura honesta:** ambos tamaños permiten 2 registros por línea de 64 B
(`64/32 = 2`, `64/24 = 2`). La ganancia real está en la **RAM y el ancho de banda
de memoria**: 25 % menos bytes por registro, 80 MB menos en el lote de 10 M.
No se debe afirmar que la estructura optimizada duplica la caché: no lo hace.

#### 7.1.2 Escape Analysis en Go

```bash
go build -gcflags="-m" lab1_memoria_y_complejidad/escape_analyzer.go
```

Salida esperada (la línea exacta puede variar según la versión):

```text
./escape_analyzer.go:NN: moved to heap: s      # CrearConEscapeAlHeap
./escape_analyzer.go:NN: s does not escape     # CrearEnStackPorValor
```

- `CrearEnStackPorValor` devuelve una **copia por valor**: no hay referencia que
  sobreviva al frame, por lo que el compilador mantiene `s` en el Stack.
- `CrearConEscapeAlHeap` devuelve `&s`: en C sería un *dangling pointer*; en Go el
  compilador demuestra que la referencia escapa y **mueve `s` al Heap**.

#### 7.1.3 Benchmark Big-O

1.000 búsquedas sobre 100.000 abonados:

| Algoritmo | Complejidad | Coste esperado |
|---|---|---|
| Búsqueda lineal sobre `[]Sesion5G` | `O(n)` | ~`n/2` comparaciones por búsqueda |
| Índice `map[uint64]Sesion5G` | `O(1)` promedio | 1 *hash* + 1 comparación |

El programa reporta `us/op`, factor de mejora y un *checksum* que impide que el
compilador elimine los bucles. La mejora observada depende del equipo; lo que es
demostrable es la **forma**: al duplicar `N`, la lineal duplica su tiempo y el
mapa se mantiene prácticamente constante.

#### 7.1.4 FTA / Ishikawa

`fta_buffer_overflow.md` modela la corrupción de `RIP` con compuertas `OR`,
causas básicas (buffer fijo, `strcpy`, ausencia de canarios/NX/ASLR) y
mitigaciones de defensa en profundidad (`-fstack-protector-strong`,
`-D_FORTIFY_SOURCE=2`, `-fPIE -pie`, RELRO, ASan/libFuzzer).

---

### Laboratorio 2 — Pasarela hexagonal, SOLID, RFC 7231 y OpenAPI 3.1

**Archivos:** `contracts/openapi_topup.yaml`, `internal/domain/transaccion.go`,
`internal/ports/interfaces.go`, `internal/application/servicio_recarga.go`,
`internal/adapters/memory_adapter.go`, `cmd/api/main.go`.

#### 7.2.1 Decisiones de diseño

| Principio | Implementación |
|---|---|
| SRP | Dominio valida invariantes; aplicación orquesta; adaptadores persisten |
| OCP | Cambiar memoria por PostgreSQL no toca dominio ni caso de uso |
| LSP | Cualquier `RepositorioTransacciones` es sustituible |
| ISP | Puertos pequeños: repositorio, pasarela, auditoría, reloj |
| DIP | `ServicioRecarga` depende de interfaces, nunca de `adapters` |
| I = 0 | `domain` solo importa `errors`, `fmt`, `regexp`, `strings`, `time` |

#### 7.2.2 Invariantes del agregado

1. `MSISDN` cumple ITU-T E.164: `^\+[1-9]\d{6,14}$`.
2. `MontoCentavos` es `int64` estrictamente positivo (prohibido `float64`).
3. `IdempotencyKey` es UUID v4 (RFC 4122).
4. Estados: `PENDIENTE → APROBADA` o `PENDIENTE → RECHAZADA`, sin retorno.
5. Moneda limitada a `USD` / `VES` (ISO 4217).

#### 7.2.3 Matriz de pruebas ejecutada por `cmd/api/main.go`

| Caso | Entrada | Resultado esperado | Regla |
|---|---|---|---|
| A | Recarga válida nueva (USD) | `201 Created` | Alta correcta |
| B | 3 reintentos con la **misma** `Idempotency-Key` | `200 OK` × 3 y **1 solo cobro** | RFC 7231 §4.2.2 |
| C | MSISDN inválido | `422 Unprocessable Entity` | Invariante E.164 |
| D | Monto `0` | `422 Unprocessable Entity` | Invariante FinTech |
| E | Mismo `id` con otra llave | `409 Conflict` | Colisión de identidad |
| F | Recarga válida con `currency: VES` | `201 Created` y moneda preservada | Campo `currency` del contrato |
| G | `GET` existente / inexistente | `200 OK` / `404 Not Found` | RFC 7231 §4.2.1 (GET seguro) |

Solo A y F llegan al banco: la ejecución termina con **2 cobros efectivos**.
El programa termina con código `1` si algún caso falla, lo que permite usarlo en
CI. La pasarela simulada cuenta los cobros efectivos con `atomic.Int64`.

#### 7.2.4 Contrato OpenAPI 3.1

- `PUT /v1/topups/{transaction_id}`: idempotente por definición del método.
- `POST /v1/topups`: exige cabecera `Idempotency-Key` (UUID v4).
- `GET /v1/topups/{transaction_id}`: consulta de estado.
- `amount_cents`: `integer`, `format: int64`, `minimum: 100`.
- Respuestas documentadas: `200`, `201`, `400`, `404`, `409`, `422`, `503`.

---

### Laboratorio 3 — React 19 (VDOM) vs Svelte 5 (Runes AOT)

**Archivos:** `TelemetryPanelClient.tsx`, `+page.svelte`,
`comparativa_web_vitals.md`.

#### 7.3.1 Presupuesto de cuadro

```text
60 Hz  → 1000/60  = 16,67 ms
120 Hz → 1000/120 =  8,33 ms
T_JS + T_Style + T_Layout + T_Paint + T_Composite ≤ 12 ms (60 Hz)
```

#### 7.3.2 Modelo de actualización

| Aspecto | React 19 / Next.js 15 | Svelte 5 / SvelteKit |
|---|---|---|
| Unidad reactiva | Componente + hook (`useState`, `useMemo`) | Signal compilado (`$state`, `$derived`) |
| Actualización | Nuevo árbol de elementos + *diffing* Fiber | Escritura directa al nodo DOM afectado |
| Complejidad | `O(k)` sobre el subárbol re-renderizado | `O(1)` por signal mutado (`O(m)` si se mutan `m`) |
| Memoria | Dos árboles Fiber (`current` + `workInProgress`) | DOM + signals, sin VDOM |
| Ventaja | Ecosistema, RSC, React Compiler | Bundle mínimo, INP bajo, mutación quirúrgica |

#### 7.3.3 Tabla comparativa

> **Ninguna cifra de esta tabla es una medición propia.** El bundle es un orden de
> magnitud esperado del runtime; el resto queda marcado como *a medir* y se completa
> en el LAB 04 con el protocolo de `comparativa_web_vitals.md`. Presentar cifras
> inventadas como medidas es un error grave en la defensa.

| Métrica | Umbral | React 19 | Svelte 5 |
|---|---|---:|---:|
| Bundle JS (gzip) | presupuesto < 80 KB | ≈ 45–55 KB | ≈ 3–8 KB |
| Hidratación (200 nodos) | < 50 ms | a medir | a medir |
| LCP | ≤ 2,50 s | a medir | a medir |
| INP | ≤ 200 ms | a medir | a medir |
| CLS | ≤ 0,10 | ~0 (sin cambios de layout) | ~0 (sin cambios de layout) |

Ambos componentes usan `transform: scaleX()` y `will-change: transform` para
delegar la animación al compositor GPU (0 Layout / 0 Paint).

#### 7.3.4 Integración

```bash
# React 19 / Next.js 15
npx create-next-app@latest telemetry-react --ts --app --eslint
# copiar TelemetryPanelClient.tsx en app/telemetry/ y renderizarlo desde un Server Component

# Svelte 5 / SvelteKit
npx sv create telemetry-svelte --template minimal --types ts
# copiar +page.svelte en src/routes/telemetry/
```

Los archivos son **artefactos fuente**: no incluyen `package.json` ni scaffold
completo para no inflar el repositorio con `node_modules`.

---

### Laboratorio 4 — Motor backend poliglota

**Archivos:** `motor_antifraude.rs`, `worker_pool.go`,
`node_crypto_worker.mjs`, `python_async_validator.py`,
`php_jit_tariff_engine.php`.

| Runtime | Modelo de memoria | Concurrencia | Qué demuestra |
|---|---|---|---|
| Rust | Ownership + Borrow Checker | `std::thread` + `Arc<Mutex<T>>` | *Zero-copy* con `<'a>`; data races imposibles en compilación |
| Go | Stack/Heap + GC | Goroutines + canales CSP | Canales direccionales, `WaitGroup`, `atomic.Int64`; `-race` = 0 |
| Node.js | V8 aislado por worker | `worker_threads` | Tarea CPU-bound (PBKDF2) fuera del Event Loop de libuv |
| Python | Objetos + GIL | `asyncio.gather` | I/O concurrente cooperativo; el GIL limita CPU puro |
| PHP | Zend + OPcache/JIT | Proceso por petición | `strict_types`, `enum`, `readonly class`, `match` exhaustivo |

**Rust — por qué `AlertaFraude<'a>` no clona:**

```rust
struct AlertaFraude<'a> {
    id_tx: &'a str,
    msisdn: &'a str,
    motivo: &'a str,
    monto_centavos: u64,
}
```

El *lifetime* `'a` garantiza que ninguna alerta sobreviva al lote que la origina.
El `Borrow Checker` rechaza en compilación cualquier uso después del `drop`.

**Go — contrato de canales:**

```go
func lanzarWorkers(
    jobs <-chan Transaccion,             // solo lectura
    results chan<- ResultadoAuditoria,   // solo escritura
    ...
)
```

**Node.js — evidencia:** el programa cuenta *ticks* del Event Loop cada 10 ms
mientras el worker calcula PBKDF2-SHA256 con 150.000 iteraciones. Si los ticks
son > 0, el hilo principal siguió respondiendo.

---

### Laboratorio 5 — DDD, gRPC, Circuit Breaker, Full Jitter y Saga

**Archivos:** `proto/billing_bss.proto`, `cmd/bss_saga_engine.go`.

#### 7.5.1 Agregado y Value Objects

| Elemento | Invariante |
|---|---|
| `MSISDN` (VO) | ITU-T E.164, inmutable, se compara por valor |
| `Dinero` (VO) | `int64` centavos, moneda ISO 4217; `Restar` prohíbe saldo negativo |
| `Suscripcion5G` (raíz) | Toda mutación pasa por métodos; emite eventos inmutables |
| `CargoAplicadoEvent` | Evento de dominio en participio pasado, con timestamp UTC |

Estados del agregado: `PROVISIONED → ACTIVE → BILLED` y `→ COMPENSATED` por saga.

#### 7.5.2 Circuit Breaker

| Estado | Comportamiento | Transición |
|---|---|---|
| `CLOSED` | Ejecuta la acción; cuenta fallos | Al alcanzar el umbral → `OPEN` |
| `OPEN` | Falla rápido con `ErrCircuitOpen` (`O(1)`) | Al expirar el *cooldown* → `HALF-OPEN` |
| `HALF-OPEN` | Permite 1 sonda | Éxito → `CLOSED`; fallo → `OPEN` |

Protegido con `sync.Mutex`; el estado y los contadores nunca se leen sin bloqueo.

#### 7.5.3 Full Jitter

```text
T_cap(k)   = min(T_max, T_base · 2^k)
T_sleep(k) = Uniform(0, T_cap(k))
```

Con `T_base = 100 ms` y `T_max = 10 s`. El jitter completo evita el
*thundering herd*: N clientes que fallan a la vez no reintentan sincronizados.

#### 7.5.4 Saga de 3 pasos

| Paso | Acción | Compensación |
|---|---|---|
| `T1` | Debitar billetera | `C1`: reembolsar |
| `T2` | Aprovisionar QoS 5G (remoto, con breaker) | `C2`: revertir cuota |
| `T3` | Emitir factura | — (si falla, se compensa `C2` y luego `C1`) |

**Orden inverso obligatorio:** si falla `T3`, primero se revierte `T2` y después
`T1`. Compensar en orden directo dejaría estados intermedios inconsistentes.

Escenarios ejecutados por `main()`:

1. Camino feliz: `T1 + T2 + T3` → `BILLED`.
2. Fallo en `T2`: breaker se abre, se compensa `C1` → `COMPENSATED`.
3. Fallo en `T3`: se compensa `C2` y luego `C1` → `COMPENSATED`.

#### 7.5.5 Contrato gRPC

- `AuthorizeAndChargeDataSession` (Unary).
- `StreamCellTelemetryEvents` (Server-Side Streaming).
- Importes `int64` en centavos; `idempotency_key` en todas las peticiones.
- Tags `1..15` para los campos calientes (Varint de 1 byte).

Compilación opcional: `make proto` (requiere `protoc`, `protoc-gen-go` y
`protoc-gen-go-grpc`).

---

### Laboratorio 6 — PostgreSQL 16: BCNF, MVCC e índices

**Archivos:** `01_schema_bcnf_y_outbox.sql`, `02_auditoria_mvcc_e_indices.sql`,
`reporte_explain_buffers.md`.

#### 7.6.1 Descomposición BCNF

| Relación | Dependencias funcionales | ¿BCNF? |
|---|---|---|
| `catalogo_planes_bcnf` | `codigo_plan → {nombre, renta, cuota, activo}`; `nombre_plan` es `UNIQUE` | Sí: todo determinante es superclave |
| `abonados_bcnf` | `id_abonado → …`; `msisdn → id_abonado`; `imsi → id_abonado` | Sí: `msisdn` e `imsi` son `UNIQUE NOT NULL` |
| `transacciones_bss` | `id_transaccion → …`; `idempotency_key → id_transaccion` | Sí: PK simple + `UNIQUE` |
| `outbox_events` | `event_id → …` | Sí: no se duplican atributos del agregado |

La tabla legada (`nombre_plan`, `renta_plan_centavos`, `bonos_csv`,
`saldo_float`) viola 1FN, 2FN/3FN y la regla FinTech de no usar IEEE 754 para
dinero. Las anomalías de Codd (inserción, actualización, borrado) quedan
documentadas en el script.

#### 7.6.2 MVCC

`UPDATE` no sobrescribe bytes: crea una **nueva versión** de la tupla. En
`SELECT ctid, xmin, xmax` se observa:

- `ctid` cambia (nueva posición física).
- `xmin` cambia (nueva transacción creadora).
- La versión anterior queda con `xmax` distinto de 0 y será limpiada por
  `AUTOVACUUM`.

#### 7.6.3 Índices y planes

| Consulta | Sin índice | Con índice | Índice |
|---|---|---|---|
| `metadata_jsonb @> '{...}'` | `Seq Scan` | `Bitmap Index Scan` | GIN `jsonb_path_ops` |
| `codigo_plan = ? AND estado_linea = ?` | `Seq Scan` | `Index Only Scan`, `Heap Fetches: 0` | B-Tree `INCLUDE` |
| `created_at >= NOW() - 1h` | `Seq Scan` | `Bitmap Index Scan` | BRIN (`pages_per_range=64`) |

> Las cifras de milisegundos del `reporte_explain_buffers.md` son **referencias
> de la guía**. Al ejecutar `02_auditoria...sql` se obtiene la salida real y se
> sustituyen en el reporte. La forma del plan sí es verificable.

---

### Laboratorio 7 — ScyllaDB 5.4: CQL Query-First y benchmark

**Archivos:** `esquema_telco_5g.cql`, `cmd/scylla_bench.go`, `real/main.go`.

#### 7.7.1 Modelo Query-First

Consulta principal: *«CDR de un abonado en un día, del más reciente al más antiguo»*.

```text
PRIMARY KEY ((msisdn, bucket_fecha), timestamp_evento, id_cdr)
CLUSTERING ORDER BY (timestamp_evento DESC, id_cdr ASC)
```

| Decisión | Motivo |
|---|---|
| `bucket_fecha` en la partition key | Evita *hot partitions* y limita la partición a 24 h (< 10 MB) |
| `timestamp_evento` como clustering key | Permite *range scans* eficientes dentro de la partición |
| `id_cdr` como segunda clustering key | Garantiza unicidad y *upsert* idempotente |
| `TWCS` con ventana de 1 día | Compacta solo *SSTables* de la misma ventana temporal |
| `default_time_to_live = 90 días` | Expiración automática sin borrados manuales |

#### 7.7.2 Quórum

```text
N = 3 (RF=3), W = 2, R = 2  →  W + R = 4 > 3 = N
```

Por el principio del palomar, todo conjunto de lectura y de escritura comparte
al menos una réplica, que tiene el valor con el *timestamp* más reciente. De ahí
la consistencia fuerte configurable con `LOCAL_QUORUM`.

#### 7.7.3 Benchmark

`cmd/scylla_bench.go` (comando exigido) simula el anillo Murmur3 y 16 *shards*
*thread-per-core*: no requiere Docker, mide 10.000 inserciones con 16 goroutines
y reporta throughput + P50/P95/P99. `real/main.go` ejecuta el mismo protocolo
contra el cluster con `gocql` (`LOCAL_QUORUM` + `TokenAwareHostPolicy`).

> Los valores absolutos de latencia deben medirse en el LAB 04. El SLA TelCo
> objetivo es **P99 < 2 ms** en el cluster real; la simulación no es una prueba
> de ese SLA.

---

### Laboratorio 8 — Transactional Outbox + CQRS

**Archivos:** `cmd/polyglot_outbox_worker.go`, `real/main.go`,
`docker-compose.yml`.

#### 7.8.1 El problema del Dual-Write

Escribir en PostgreSQL y ScyllaDB por separado no es atómico:

```text
UPDATE saldo (PostgreSQL)  ✔
INSERT CDR  (ScyllaDB)     ✘  → saldo debitado sin CDR proyectado
```

Un `COMMIT` distribuido (2PC) entre motores heterogéneos es costoso y frágil.
El patrón Outbox elimina el Dual-Write:

```text
BEGIN
  UPDATE abonados_bcnf SET saldo = saldo - :monto;
  INSERT INTO transacciones_bss (...);
  INSERT INTO outbox_events (payload, status='PENDING');
COMMIT   -- las 3 mutaciones son indivisibles
```

#### 7.8.2 Secuencia del worker

1. `SELECT ... WHERE status='PENDING' ORDER BY created_at LIMIT 50 FOR UPDATE SKIP LOCKED`.
2. Marcar las filas como `PROCESSING` y hacer `COMMIT`.
3. *Upsert* en `cdr_por_abonado_dia` con `LOCAL_QUORUM`.
4. Solo tras el acuse de ScyllaDB: `UPDATE ... SET status='PROCESSED', processed_at=NOW()`.
5. Si falla la proyección: `status='PENDING'`, `retry_count++`, `last_error`.

**`SKIP LOCKED`** permite que N workers reclamen lotes distintos sin bloquearse
entre sí. Sin él, todos competirían por las mismas filas y el throughput no
escalaría.

#### 7.8.3 Garantías

| Garantía | Mecanismo |
|---|---|
| Atomicidad local | Una sola transacción ACID en PostgreSQL |
| Entrega | *At-least-once* (reintentos) |
| Idempotencia | PK determinista `(msisdn, bucket_fecha, timestamp_evento, id_cdr)` |
| Sin duplicados lógicos | El *upsert* sobrescribe la misma fila |
| Consistencia | `LOCAL_QUORUM` en ScyllaDB (`R+W>N`) |

El programa simulado demuestra además:

- 500 eventos: `PENDING` → `PROCESSED` y 500 CDR únicos.
- Reintento del mismo `event_id`: el conteo no cambia.
- Cargo con saldo insuficiente: falla y **no deja evento fantasma**.

---

## 8. Matriz de cumplimiento

| Corte | Ejercicio | Artefacto exigido | Comando de validación | Estado |
|---|---|---|---|---|
| 1 | 1 | `cdr_memory_profiler.c` | `gcc -Wall -Wextra -Werror -O0 ...` | Implementado — validar en LAB 04 |
| 1 | 1 | `escape_analyzer.go` | `go build -gcflags="-m"` + `go run` | Implementado — validar en LAB 04 |
| 1 | 1 | `fta_buffer_overflow.md` | revisión documental | Completo |
| 1 | 2 | Hexágono + OpenAPI 3.1 | `go vet ./... && go run ./cmd/api/main.go` | Implementado — validar en LAB 04 |
| 1 | 3 | React 19 / Svelte 5 / Web Vitals | scaffold + DevTools | Implementado — medir en LAB 04 |
| 1 | 4 | Rust / Go / Node / Python / PHP | comandos de la guía | Implementado — validar en LAB 04 |
| 2 | 1 | `billing_bss.proto` + `bss_saga_engine.go` | `go run -race ...` | Implementado — validar en LAB 04 |
| 2 | 2 | 2 scripts SQL + reporte | `psql -f ...` | Implementado — validar con Docker |
| 2 | 3 | `esquema_telco_5g.cql` + `scylla_bench.go` | `cqlsh` + `go run -race` | Implementado — validar con Docker |
| 2 | 4 | `polyglot_outbox_worker.go` | `go run -race ...` | Implementado — validar en LAB 04 |

---

## 9. Resumen de resultados

| Métrica | Valor | Tipo |
|---|---|---|
| Ahorro de RAM por padding (10 M CDR) | 80.000.000 B (25 %) | **Calculado** con `sizeof` |
| Registros por línea L1 | 2 en ambas estructuras | **Calculado** |
| Cobros con 3 reintentos idempotentes | 1 | **Garantizado por diseño** y verificado por `main()` |
| Data races en Go (`-race`) | 0 esperados | **Requisito**; verificar en LAB 04 |
| Frame budget 60 Hz / 120 Hz | 16,67 ms / 8,33 ms | **Cálculo matemático** |
| Bundle React vs Svelte | ~44–52 KB vs ~6–9 KB | Referencia de la guía — medir |
| GIN vs `Seq Scan` | ~375× menos tiempo | Referencia — medir |
| BRIN vs `Seq Scan` temporal | ~94× menos tiempo | Referencia — medir |
| Quórum ScyllaDB | `2 + 2 > 3` | **Cálculo matemático** |
| Outbox: eventos sin duplicar | 500/500 | **Verificado por la simulación** |

---

## 10. Limitaciones y honestidad académica

Este repositorio se construyó en un equipo sin `gcc`, `go`, `rustc`, `php`,
`docker` ni `protoc` instalados y sin acceso a red para descargarlos. Por eso:

1. **No se inventaron mediciones.** Las cifras marcadas como *referencia*
   provienen de la guía de la asignatura y deben sustituirse por la salida real
   del LAB 04.
2. Los valores marcados como *calculado* son deterministas y se verifican al
   ejecutar el binario o al aplicar la fórmula (p. ej. `sizeof`, `R+W>N`,
   presupuesto de cuadro).
3. Las validaciones de sintaxis ejecutadas en este equipo fueron:
   `node --check` para el worker de Node y `python -m py_compile` para el
   validador asíncrono. El resto de compiladores no estaba disponible.
4. Las carpetas `real/` requieren `go mod tidy` con red para descargar `gocql`
   y `pgx/v5`; no se versiona `go.sum` porque no se pudo resolver localmente.
5. El laboratorio 3 entrega componentes fuente, no un scaffold completo de
   Next.js/SvelteKit, para no versionar `node_modules` ni artefactos de build.

**Checklist antes de la defensa:**

- [ ] Ejecutar `make all` en el LAB 04 y guardar la salida.
- [ ] Ejecutar `docker compose up -d`, `make db-init` y `make scylla-init`.
- [ ] Pegar la salida real de `EXPLAIN (ANALYZE, BUFFERS)` en el reporte del lab 6.
- [ ] Medir bundle, hidratación e INP reales en el lab 3.
- [ ] Ejecutar los benchmarks reales del lab 7 y anotar P50/P95/P99.
- [ ] Completar nombres, cédulas y usuarios de GitHub de la sección 1.

---

## 11. Git y auditoría de commits

La guía oficial exige **commits reales de ambos integrantes** y penaliza el
«único commit gigante». Sugerencia de historial (cada integrante debe firmar
con su propia identidad):

```bash
cd unefa-lp2-proyecto-semestral
git init -b main
git config user.name  "Nombre Integrante 1"
git config user.email "correo1@ejemplo.com"

git add README.md Makefile .gitignore docker-compose.yml docs/
git commit -m "chore: estructura del proyecto, Makefile y documentacion base"

git add lab1_memoria_y_complejidad/
git commit -m "feat(lab1): perfilador de memoria en C, escape analysis y FTA"

git add lab2_arquitectura_hexagonal/
git commit -m "feat(lab2): pasarela hexagonal con idempotencia RFC 7231 y OpenAPI 3.1"

git add lab3_frontend_reactivo/
git commit -m "feat(lab3): panel de telemetria React 19 vs Svelte 5 y Web Vitals"

git add lab4_backend_poliglota/
git commit -m "feat(lab4): motor antifraude poliglota Rust/Go/Node/Python/PHP"

git add lab5_ddd_grpc_y_resiliencia/
git commit -m "feat(lab5): agregado DDD, contrato gRPC, breaker, jitter y saga"

git add lab6_postgresql_bcnf_mvcc_indices/
git commit -m "feat(lab6): esquema BCNF, auditoria MVCC e indices GIN/BRIN"

git add lab7_scylladb_cql_benchmark/
git commit -m "feat(lab7): modelado CQL con TWCS y benchmark de ingesta CDR"

git add lab8_transactional_outbox_cqrs/
git commit -m "feat(lab8): worker transactional outbox con SKIP LOCKED y CQRS"

git remote add origin https://github.com/<usuario>/unefa-lp2-proyecto-semestral.git
git push -u origin main
```

**Buenas prácticas:**

- Un commit por unidad lógica; mensajes en imperativo (`feat`, `fix`, `docs`,
  `test`, `refactor`).
- No versionar binarios (`cdr_profiler`, `motor_antifraude.exe`): ya están en
  `.gitignore`.
- Verificar con `git shortlog -sne` que aparecen **los dos** integrantes.
- Etiquetar la entrega: `git tag -a v1.0-corte2 -m "Entrega 2do corte"`.

---

## 12. Defensa oral

El banco completo de preguntas y respuestas está en
[`docs/defensa_oral.md`](docs/defensa_oral.md). Preguntas de mayor probabilidad:

**1.er corte**

1. ¿Por qué `CDR_Desalineado` ocupa 32 bytes si sus campos suman 17?
2. ¿Qué diferencia hay entre un `struct` con padding y un *buffer overflow*?
3. ¿Qué demuestra `moved to heap: s` en la salida de `-gcflags="-m"`?
4. ¿Por qué `PUT` es idempotente y `POST` no? ¿Cómo se corrige `POST`?
5. ¿Por qué `useMemo` no elimina el coste de reconciliación de React?
6. ¿Qué garantiza el `Borrow Checker` que `Arc<Mutex<T>>` no garantiza por sí solo?

**2.º corte**

7. Demuestre que `abonados_bcnf` está en BCNF.
8. ¿Qué son `ctid`, `xmin` y `xmax`? ¿Por qué `UPDATE` no modifica en sitio?
9. ¿Cuándo conviene GIN y cuándo BRIN? ¿Por qué BRIN exige correlación física?
10. ¿Por qué `W + R > N` garantiza consistencia fuerte?
11. ¿Por qué `bucket_fecha` va en la *partition key* y no en la *clustering key*?
12. ¿Qué problema resuelve el Outbox frente al Dual-Write?
13. ¿Por qué `SKIP LOCKED` escala y un `SELECT ... FOR UPDATE` normal no?
14. ¿La entrega es *at-least-once* o *exactly-once*? ¿Cómo se evita el duplicado?
15. Si falla `T3` en la saga, ¿en qué orden se compensa y por qué?

---

## 13. Estándares y referencias

- **RFC 7231 / RFC 9110** — Semántica de métodos HTTP e idempotencia.
- **RFC 4122** — UUID v4 para `Idempotency-Key`.
- **ITU-T E.164** — Numeración internacional (MSISDN).
- **ITU-T E.212** — Identidad internacional de abonado móvil (IMSI).
- **ISO 4217** — Códigos de moneda (`USD`, `VES`).
- **3GPP TS 23.203 / TS 32.240** — Políticas de QoS y registros CDR.
- **IEC 61025** — Análisis de árbol de fallos (FTA).
- **AWS Architecture Blog** — *Exponential Backoff and Jitter* (Full Jitter).
- **PostgreSQL 16 Documentation** — MVCC, `EXPLAIN`, GIN, BRIN, `SKIP LOCKED`.
- **ScyllaDB Documentation** — CQL, TWCS, *token-aware* driver, quórum.
- **React 19 / Next.js 15** y **Svelte 5 Runes** — documentación oficial.
- **C4 Model** — Simon Brown, arquitectura de contexto y contenedores.
- **Domain-Driven Design** — Eric Evans; *Implementing DDD* — Vaughn Vernon.

---

**Licencia académica.** Trabajo desarrollado para la evaluación práctica de
Lenguaje de Programación II (UNEFA, período 2-2026). Uso educativo.
