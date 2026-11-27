# ============================================================================
# Makefile — unefa-lp2-proyecto-semestral
# Automatiza compilacion y ejecucion de los 8 laboratorios del proyecto.
#
# Uso rapido:
#   make help        # lista de objetivos
#   make all         # lab1..lab5, lab7, lab8 (sin dependencias externas)
#   make lab1        # ... make lab8
#   make docker-up   # PostgreSQL 16 + cluster ScyllaDB 5.4
#   make db-init     # aplica los 2 scripts SQL del lab6
#   make scylla-init # aplica el esquema CQL del lab7
#   make clean
#
# Notas:
#   - En Windows con Git Bash: make PYTHON=python RUST_BIN=motor_antifraude.exe ...
#   - En Linux / LAB 04: los valores por defecto funcionan tal cual.
# ============================================================================

SHELL := /bin/bash

CC      ?= gcc
GO      ?= go
RUSTC   ?= rustc
NODE    ?= node
PYTHON  ?= python3
PHP     ?= php
PSQL    ?= psql
DOCKER  ?= docker

PGHOST     ?= localhost
PGUSER     ?= postgres
PGDATABASE ?= unefa_bss

RUST_BIN ?= motor_antifraude

# En Windows con toolchain GNU (rustup --default-host x86_64-pc-windows-gnu) el
# enlazador del sistema puede no traer libgcc_eh.a; rustc la aporta en su
# directorio self-contained. En Linux el flag es inocuo (ya es el valor por defecto).
RUSTFLAGS ?= -C link-self-contained=yes

.DEFAULT_GOAL := help

.PHONY: help all lab1 lab2 lab3 lab4 lab5 lab6 lab7 lab8 lab7-real lab8-real \
        proto docker-up docker-down docker-ps db-init scylla-init clean

help:
	@echo "=============================================================="
	@echo " UNEFA LP2 - Proyecto Semestral (8 laboratorios)"
	@echo "=============================================================="
	@echo "  make all          Ejecuta lab1..lab5, lab7 y lab8 (sin Docker)"
	@echo "  make lab1         C: padding/stack/heap + Go: escape analysis y Big-O"
	@echo "  make lab2         Go: arquitectura hexagonal + go vet"
	@echo "  make lab3         Verifica los artefactos React 19 / Svelte 5"
	@echo "  make lab4         Rust + Go -race + Node + Python + PHP"
	@echo "  make lab5         Go -race: DDD + Circuit Breaker + Saga"
	@echo "  make lab6         psql: BCNF + MVCC + indices GIN/BRIN (requiere Docker)"
	@echo "  make lab7         Go -race: benchmark CDR (simulacion local)"
	@echo "  make lab8         Go -race: outbox poligloto (simulacion local)"
	@echo "  make lab7-real    Benchmark contra ScyllaDB real (go mod tidy)"
	@echo "  make lab8-real    Outbox contra PostgreSQL + ScyllaDB reales"
	@echo "  make proto        Compila billing_bss.proto (requiere protoc)"
	@echo "  make docker-up    Levanta PostgreSQL 16 y ScyllaDB 5.4 (RF=3)"
	@echo "  make db-init      Aplica 01_schema + 02_auditoria en PostgreSQL"
	@echo "  make scylla-init  Aplica esquema_telco_5g.cql en scylla-node1"
	@echo "  make clean        Borra binarios generados"
	@echo "=============================================================="

all: lab1 lab2 lab3 lab4 lab5 lab7 lab8
	@echo ""
	@echo "[OK] Laboratorios sin dependencias externas ejecutados."
	@echo "[INFO] Para el 2do corte completo: make docker-up db-init scylla-init"

# ----------------------------------------------------------------------------
# LAB 1 — Perfilado de memoria, padding, escape analysis y Big-O
# ----------------------------------------------------------------------------
lab1:
	@echo "=== LAB 1: memoria, padding, escape analysis y Big-O ==="
	$(CC) -Wall -Wextra -Werror -O0 lab1_memoria_y_complejidad/cdr_memory_profiler.c -o cdr_profiler
	./cdr_profiler
	@echo ""
	@echo "--- Auditoria del compilador Go (-gcflags=-m) ---"
	$(GO) build -gcflags="-m" lab1_memoria_y_complejidad/escape_analyzer.go
	$(GO) run lab1_memoria_y_complejidad/escape_analyzer.go

# ----------------------------------------------------------------------------
# LAB 2 — Arquitectura hexagonal, SOLID, RFC 7231 y OpenAPI 3.1
# ----------------------------------------------------------------------------
lab2:
	@echo "=== LAB 2: arquitectura hexagonal + idempotencia ==="
	cd lab2_arquitectura_hexagonal && $(GO) vet ./... && $(GO) run ./cmd/api/main.go

# ----------------------------------------------------------------------------
# LAB 3 — React 19 / Next.js 15 vs Svelte 5 Runes
# Los componentes son artefactos fuente para integrar en un scaffold real.
# ----------------------------------------------------------------------------
lab3:
	@echo "=== LAB 3: verificacion de artefactos frontend ==="
	@test -f lab3_frontend_reactivo/nextjs_react19_vdom/TelemetryPanelClient.tsx
	@test -f lab3_frontend_reactivo/svelte5_runes_aot/+page.svelte
	@test -f lab3_frontend_reactivo/comparativa_web_vitals.md
	@echo "[OK] TelemetryPanelClient.tsx, +page.svelte y comparativa_web_vitals.md presentes."
	@echo "[INFO] Integracion y medicion: ver README.md, seccion Laboratorio 3."

# ----------------------------------------------------------------------------
# LAB 4 — Motor poliglota: Rust, Go, Node.js, Python y PHP
# ----------------------------------------------------------------------------
lab4:
	@echo "=== LAB 4: motor backend poliglota ==="
	@echo "--- Rust: ownership, lifetimes y Arc<Mutex<T>> ---"
	$(RUSTC) -O $(RUSTFLAGS) lab4_backend_poliglota/rust_antifraude/motor_antifraude.rs -o $(RUST_BIN)
	./$(RUST_BIN)
	@echo ""
	@echo "--- Go: Worker Pool CSP con el Data Race Detector ---"
	$(GO) run -race lab4_backend_poliglota/go_worker_pool/worker_pool.go
	@echo ""
	@echo "--- Node.js: worker_threads (CPU-bound fuera del Event Loop) ---"
	$(NODE) lab4_backend_poliglota/runtimes_alto_nivel/node_crypto_worker.mjs
	@echo ""
	@echo "--- Python 3.12+: asyncio.gather + dataclass(slots=True) ---"
	$(PYTHON) lab4_backend_poliglota/runtimes_alto_nivel/python_async_validator.py
	@echo ""
	@echo "--- PHP 8.3+: strict_types, Backed Enums, readonly y match ---"
	$(PHP) lab4_backend_poliglota/runtimes_alto_nivel/php_jit_tariff_engine.php

# ----------------------------------------------------------------------------
# LAB 5 — DDD, gRPC, Circuit Breaker, Full Jitter y Saga
# ----------------------------------------------------------------------------
lab5:
	@echo "=== LAB 5: DDD + Circuit Breaker + Full Jitter + Saga ==="
	$(GO) run -race lab5_ddd_grpc_y_resiliencia/cmd/bss_saga_engine.go

proto:
	@echo "=== Compilando contrato gRPC ==="
	@command -v protoc >/dev/null 2>&1 || { \
		echo "[AVISO] protoc no esta instalado. Instale protoc-gen-go y protoc-gen-go-grpc."; \
		exit 0; \
	}
	protoc --go_out=. --go-grpc_out=. lab5_ddd_grpc_y_resiliencia/proto/billing_bss.proto
	@echo "[OK] Codigo Go generado desde billing_bss.proto"

# ----------------------------------------------------------------------------
# LAB 6 — PostgreSQL 16: BCNF, MVCC e indices
# ----------------------------------------------------------------------------
lab6:
	@echo "=== LAB 6: BCNF + MVCC + EXPLAIN (ANALYZE, BUFFERS) ==="
	$(PSQL) -h $(PGHOST) -U $(PGUSER) -d $(PGDATABASE) -v ON_ERROR_STOP=1 \
		-f lab6_postgresql_bcnf_mvcc_indices/01_schema_bcnf_y_outbox.sql
	$(PSQL) -h $(PGHOST) -U $(PGUSER) -d $(PGDATABASE) -v ON_ERROR_STOP=1 \
		-f lab6_postgresql_bcnf_mvcc_indices/02_auditoria_mvcc_e_indices.sql

# ----------------------------------------------------------------------------
# LAB 7 — ScyllaDB: esquema CQL y benchmark P50/P95/P99
# ----------------------------------------------------------------------------
lab7:
	@echo "=== LAB 7: benchmark CDR 5G (simulacion local, sin Docker) ==="
	$(GO) run -race lab7_scylladb_cql_benchmark/cmd/scylla_bench.go

lab7-real:
	@echo "=== LAB 7 REAL: benchmark contra ScyllaDB ==="
	cd lab7_scylladb_cql_benchmark/real && $(GO) mod tidy && $(GO) run . -n 100000 -w 16

# ----------------------------------------------------------------------------
# LAB 8 — Transactional Outbox + CQRS
# ----------------------------------------------------------------------------
lab8:
	@echo "=== LAB 8: outbox poligloto (simulacion local, sin Docker) ==="
	$(GO) run -race lab8_transactional_outbox_cqrs/cmd/polyglot_outbox_worker.go

lab8-real:
	@echo "=== LAB 8 REAL: PostgreSQL 16 -> ScyllaDB 5.4 ==="
	cd lab8_transactional_outbox_cqrs/real && $(GO) mod tidy && $(GO) run . -n 200 -w 4

# ----------------------------------------------------------------------------
# Infraestructura Docker
# ----------------------------------------------------------------------------
docker-up:
	$(DOCKER) compose up -d
	@echo "[INFO] Espere a que 'docker compose ps' muestre los 3 nodos Scylla como healthy."

docker-down:
	$(DOCKER) compose down

docker-ps:
	$(DOCKER) compose ps

db-init:
	$(PSQL) -h $(PGHOST) -U $(PGUSER) -d $(PGDATABASE) -v ON_ERROR_STOP=1 \
		-f lab6_postgresql_bcnf_mvcc_indices/01_schema_bcnf_y_outbox.sql
	$(PSQL) -h $(PGHOST) -U $(PGUSER) -d $(PGDATABASE) -v ON_ERROR_STOP=1 \
		-f lab6_postgresql_bcnf_mvcc_indices/02_auditoria_mvcc_e_indices.sql

scylla-init:
	$(DOCKER) exec -i scylla-node1 cqlsh < lab7_scylladb_cql_benchmark/esquema_telco_5g.cql

clean:
	rm -f cdr_profiler cdr_profiler.exe
	rm -f escape_analyzer escape_analyzer.exe
	rm -f $(RUST_BIN) motor_antifraude.exe
	rm -rf lab2_arquitectura_hexagonal/api
	@echo "[OK] Binarios eliminados."
