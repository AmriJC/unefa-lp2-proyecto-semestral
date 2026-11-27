// ============================================================================
// lab8_transactional_outbox_cqrs/cmd/polyglot_outbox_worker.go
//
// Integracion poliglota PostgreSQL 16 (ACID) + ScyllaDB 5.4 (CQL) mediante
// Transactional Outbox + CQRS, sin Dual-Write y sin 2PC.
//
// MODO POR DEFECTO: simulacion local fiel del flujo:
//   1. BEGIN -> debitar saldo -> insertar evento PENDING -> COMMIT (atomico).
//   2. Worker Pool reclama lotes con semantica FOR UPDATE SKIP LOCKED.
//   3. Upsert idempotente en ScyllaDB.
//   4. UPDATE status='PROCESSED' solo tras confirmar la proyeccion.
//
// Comando exigido (funciona sin Docker):
//   go run -race lab8_transactional_outbox_cqrs/cmd/polyglot_outbox_worker.go
//
// Implementacion real con pgx + gocql: lab8_transactional_outbox_cqrs/real/.
// ============================================================================

package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

// CdrChargedEventPayload es el evento inmutable de dominio (DDD Semana 5).
// Viaja serializado en JSONB dentro de la misma transaccion ACID.
type CdrChargedEventPayload struct {
	EventID          string `json:"event_id"`
	SubscriptionID   string `json:"subscription_id"`
	MSISDN           string `json:"msisdn"`
	BucketFecha      string `json:"bucket_fecha"`
	Celda5GID        string `json:"celda_5g_id"`
	ConsumoKilobytes int64  `json:"consumo_kilobytes"`
	CostoCentavos    int64  `json:"costo_centavos"`
}

// OutboxEvent representa una fila de la tabla outbox_events.
type OutboxEvent struct {
	EventID     string
	AggregateID string
	EventType   string
	Payload     []byte
	Status      string
	RetryCount  int
	CreatedAt   time.Time
	ProcessedAt *time.Time
}

// ----------------------------------------------------------------------------
// PASO 1: PostgreSQL simulado con garantia de atomicidad local
// ----------------------------------------------------------------------------
type PostgresSimulado struct {
	mu     sync.Mutex
	saldos map[string]int64
	outbox []*OutboxEvent
}

func NuevoPostgresSimulado() *PostgresSimulado {
	return &PostgresSimulado{
		saldos: make(map[string]int64),
		outbox: make([]*OutboxEvent, 0, 512),
	}
}

// CrearAbonado siembra el agregado con saldo inicial.
func (pg *PostgresSimulado) CrearAbonado(subscriptionID string, saldoCentavos int64) {
	pg.mu.Lock()
	defer pg.mu.Unlock()
	pg.saldos[subscriptionID] = saldoCentavos
}

// Saldo devuelve el saldo actual (solo para verificacion en main).
func (pg *PostgresSimulado) Saldo(subscriptionID string) int64 {
	pg.mu.Lock()
	defer pg.mu.Unlock()
	return pg.saldos[subscriptionID]
}

// EjecutarCargoConOutboxACID replica el bloque BEGIN ... COMMIT:
//   - verifica saldo con bloqueo pesimista (FOR UPDATE),
//   - debita el saldo (nueva version MVCC),
//   - inserta el evento PENDING en outbox_events,
//   - confirma ambas mutaciones de forma indivisible.
func (pg *PostgresSimulado) EjecutarCargoConOutboxACID(ev CdrChargedEventPayload) error {
	pg.mu.Lock()
	defer pg.mu.Unlock()

	saldo, existe := pg.saldos[ev.SubscriptionID]
	if !existe {
		return fmt.Errorf("abonado %s no existe", ev.SubscriptionID)
	}
	if saldo < ev.CostoCentavos {
		return fmt.Errorf(
			"invariante de dominio violada: saldo insuficiente (%d < %d)",
			saldo, ev.CostoCentavos,
		)
	}
	if ev.CostoCentavos <= 0 {
		return errors.New("el costo en centavos debe ser positivo")
	}

	payload, err := json.Marshal(ev)
	if err != nil {
		return fmt.Errorf("serializando evento: %w", err)
	}

	// Mutacion 1: saldo.
	pg.saldos[ev.SubscriptionID] = saldo - ev.CostoCentavos

	// Mutacion 2: outbox, en la MISMA seccion critica (mismo "WAL").
	pg.outbox = append(pg.outbox, &OutboxEvent{
		EventID:     ev.EventID,
		AggregateID: ev.SubscriptionID,
		EventType:   "CdrChargedEvent",
		Payload:     payload,
		Status:      "PENDING",
		CreatedAt:   time.Now().UTC(),
	})

	return nil
}

// ReclamarLote simula:
//
//	SELECT ... WHERE status='PENDING' ORDER BY created_at LIMIT n
//	FOR UPDATE SKIP LOCKED;
//
// Las filas reclamadas pasan a PROCESSING para que otro worker las ignore
// (equivalente a que otro worker no pueda bloquearlas).
func (pg *PostgresSimulado) ReclamarLote(limite int) []*OutboxEvent {
	pg.mu.Lock()
	defer pg.mu.Unlock()

	lote := make([]*OutboxEvent, 0, limite)
	for _, evento := range pg.outbox {
		if evento.Status != "PENDING" {
			continue
		}
		evento.Status = "PROCESSING"
		lote = append(lote, evento)
		if len(lote) >= limite {
			break
		}
	}
	return lote
}

// MarcarProcesado confirma la proyeccion en PostgreSQL.
func (pg *PostgresSimulado) MarcarProcesado(eventID string) {
	pg.mu.Lock()
	defer pg.mu.Unlock()

	for _, evento := range pg.outbox {
		if evento.EventID == eventID {
			ahora := time.Now().UTC()
			evento.Status = "PROCESSED"
			evento.ProcessedAt = &ahora
			return
		}
	}
}

// MarcarFallo devuelve el evento a PENDING para reintento (At-Least-Once).
func (pg *PostgresSimulado) MarcarFallo(eventID string, causa error) {
	pg.mu.Lock()
	defer pg.mu.Unlock()

	for _, evento := range pg.outbox {
		if evento.EventID == eventID {
			evento.Status = "PENDING"
			evento.RetryCount++
			_ = causa // en produccion se persiste en last_error
			return
		}
	}
}

// ContarPorEstado agrega el estado del outbox.
func (pg *PostgresSimulado) ContarPorEstado(estado string) int {
	pg.mu.Lock()
	defer pg.mu.Unlock()

	total := 0
	for _, evento := range pg.outbox {
		if evento.Status == estado {
			total++
		}
	}
	return total
}

// ----------------------------------------------------------------------------
// PASO 2: ScyllaDB simulado con Upsert idempotente en arbol LSM
// ----------------------------------------------------------------------------
type ScyllaSimulada struct {
	mu         sync.Mutex
	cdrs       map[string]struct{}
	escrituras int64
	upserts    int64
}

func NuevaScyllaSimulada() *ScyllaSimulada {
	return &ScyllaSimulada{cdrs: make(map[string]struct{}, 1024)}
}

// UpsertCDR usa la PK determinista ((msisdn, bucket), timestamp, id_cdr).
// Reinsertar el mismo event_id es idempotente: no crea un duplicado logico.
func (s *ScyllaSimulada) UpsertCDR(ev CdrChargedEventPayload) error {
	if ev.EventID == "" {
		return errors.New("event_id vacio: no se puede proyectar")
	}
	clave := ev.MSISDN + "|" + ev.BucketFecha + "|" + ev.EventID

	s.mu.Lock()
	defer s.mu.Unlock()

	s.upserts++
	if _, existe := s.cdrs[clave]; !existe {
		s.cdrs[clave] = struct{}{}
		s.escrituras++
	}
	return nil
}

func (s *ScyllaSimulada) EscriturasUnicas() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.escrituras
}

func (s *ScyllaSimulada) TotalUpserts() int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.upserts
}

// ----------------------------------------------------------------------------
// PASO 3: Worker Pool (SKIP LOCKED + proyeccion + confirmacion)
// ----------------------------------------------------------------------------
func ejecutarWorkerPool(
	pg *PostgresSimulado,
	scylla *ScyllaSimulada,
	workers int,
	tamanoLote int,
) int64 {
	var wg sync.WaitGroup
	var procesados atomic.Int64

	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()

			for {
				lote := pg.ReclamarLote(tamanoLote)
				if len(lote) == 0 {
					return
				}

				for _, evento := range lote {
					var ev CdrChargedEventPayload
					if err := json.Unmarshal(evento.Payload, &ev); err != nil {
						pg.MarcarFallo(evento.EventID, err)
						continue
					}

					// Fase de proyeccion: solo se confirma si ScyllaDB responde.
					if err := scylla.UpsertCDR(ev); err != nil {
						pg.MarcarFallo(evento.EventID, err)
						continue
					}

					// Confirmacion en PostgreSQL DESPUES del acuse de ScyllaDB.
					pg.MarcarProcesado(evento.EventID)
					procesados.Add(1)
				}
			}
		}(w)
	}

	wg.Wait()
	return procesados.Load()
}

func main() {
	fmt.Println("=== OUTBOX POLIGLOTO: POSTGRESQL ACID -> SCYLLADB CQL ===")
	fmt.Println("  Patron    : Transactional Outbox + CQRS (sin Dual-Write, sin 2PC)")
	fmt.Println("  Bloqueo   : FOR UPDATE SKIP LOCKED (simulado)")
	fmt.Print("  Consist.  : LOCAL_QUORUM en ScyllaDB (R+W>N)\n\n")

	const subscriptionID = "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"
	const totalEventos = 500

	pg := NuevoPostgresSimulado()
	pg.CrearAbonado(subscriptionID, 10_000_000) // 100.000,00 USD en centavos

	scylla := NuevaScyllaSimulada()

	// ------------------------------------------------------------------
	// Fase de comandos: 500 cargos ACID + eventos en el outbox
	// ------------------------------------------------------------------
	inicioComandos := time.Now()
	for i := 0; i < totalEventos; i++ {
		ev := CdrChargedEventPayload{
			EventID:          fmt.Sprintf("7c9e6679-7425-40de-944b-%012d", i+1),
			SubscriptionID:   subscriptionID,
			MSISDN:           fmt.Sprintf("+58414%07d", i%500),
			BucketFecha:      "2026-11-15",
			Celda5GID:        fmt.Sprintf("RAD-GUA-%02d", i%64),
			ConsumoKilobytes: int64(1024 + i),
			CostoCentavos:    1500,
		}
		if err := pg.EjecutarCargoConOutboxACID(ev); err != nil {
			fmt.Printf("  [ERROR ACID] %v\n", err)
		}
	}
	duracionComandos := time.Since(inicioComandos)

	fmt.Println("--- FASE DE COMANDOS (PostgreSQL) ---")
	fmt.Printf("  Eventos insertados       : %d\n", totalEventos)
	fmt.Printf("  Outbox PENDING           : %d\n", pg.ContarPorEstado("PENDING"))
	fmt.Printf("  Saldo restante           : %d centavos\n", pg.Saldo(subscriptionID))
	fmt.Printf("  Duracion                 : %v\n", duracionComandos)

	// ------------------------------------------------------------------
	// Fase de proyeccion: 4 workers concurrentes
	// ------------------------------------------------------------------
	inicioProyeccion := time.Now()
	procesados := ejecutarWorkerPool(pg, scylla, 4, 25)
	duracionProyeccion := time.Since(inicioProyeccion)

	fmt.Println("\n--- FASE DE PROYECCION (Worker Pool -> ScyllaDB) ---")
	fmt.Printf("  Procesados por workers   : %d\n", procesados)
	fmt.Printf("  Outbox PROCESSED         : %d\n", pg.ContarPorEstado("PROCESSED"))
	fmt.Printf("  Outbox PENDING restantes : %d\n", pg.ContarPorEstado("PENDING"))
	fmt.Printf("  CDR unicos en Scylla     : %d\n", scylla.EscriturasUnicas())
	fmt.Printf("  Upserts totales          : %d\n", scylla.TotalUpserts())
	fmt.Printf("  Duracion                 : %v\n", duracionProyeccion)

	// ------------------------------------------------------------------
	// Prueba de idempotencia: reinyectar el mismo evento no duplica el CDR
	// ------------------------------------------------------------------
	antes := scylla.EscriturasUnicas()
	reintento := CdrChargedEventPayload{
		EventID:          "7c9e6679-7425-40de-944b-000000000001",
		SubscriptionID:   subscriptionID,
		MSISDN:           "+584140000000",
		BucketFecha:      "2026-11-15",
		Celda5GID:        "RAD-GUA-00",
		ConsumoKilobytes: 1024,
		CostoCentavos:    1500,
	}
	_ = scylla.UpsertCDR(reintento)
	despues := scylla.EscriturasUnicas()

	fmt.Println("\n--- PRUEBA DE IDEMPOTENCIA (At-Least-Once) ---")
	fmt.Printf("  CDR unicos antes         : %d\n", antes)
	fmt.Printf("  CDR unicos despues       : %d\n", despues)
	if antes == despues {
		fmt.Println("  [OK] El reintento fue un upsert idempotente: no se duplico el CDR.")
	} else {
		fmt.Println("  [FALLO] El reintento creo un duplicado.")
	}

	// ------------------------------------------------------------------
	// Prueba de rollback: saldo insuficiente no debe crear evento
	// ------------------------------------------------------------------
	pendingAntes := pg.ContarPorEstado("PENDING")
	err := pg.EjecutarCargoConOutboxACID(CdrChargedEventPayload{
		EventID:          "7c9e6679-7425-40de-944b-ffffffffffff",
		SubscriptionID:   subscriptionID,
		MSISDN:           "+584140000000",
		BucketFecha:      "2026-11-15",
		Celda5GID:        "RAD-GUA-00",
		ConsumoKilobytes: 1,
		CostoCentavos:    999_999_999,
	})
	pendingDespues := pg.ContarPorEstado("PENDING")

	fmt.Println("\n--- PRUEBA DE ATOMICIDAD (rollback) ---")
	fmt.Printf("  Error esperado           : %v\n", err)
	if err != nil && pendingAntes == pendingDespues {
		fmt.Println("  [OK] El cargo fallo y NO dejo un evento fantasma en el outbox.")
	} else {
		fmt.Println("  [FALLO] Se creo un evento sin debito: se rompio la atomicidad.")
	}

	fmt.Println("\n=== FIN: consistencia eventual entre PostgreSQL y ScyllaDB ===")
}
