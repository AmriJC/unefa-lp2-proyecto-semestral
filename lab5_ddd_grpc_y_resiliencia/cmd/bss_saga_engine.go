// ============================================================================
// lab5_ddd_grpc_y_resiliencia/cmd/bss_saga_engine.go
//
// Motor distribuido del BSS convergente:
//   1. DDD tactico: Value Objects inmutables, Raiz de Agregado y Eventos.
//   2. Circuit Breaker thread-safe (CLOSED / OPEN / HALF-OPEN).
//   3. Exponential Backoff + Full Jitter (formula AWS).
//   4. Saga orquestada de 3 pasos con compensaciones en orden inverso.
//
// Ejecucion:
//   go run -race lab5_ddd_grpc_y_resiliencia/cmd/bss_saga_engine.go
// ============================================================================

package main

import (
	"errors"
	"fmt"
	"math"
	"math/rand"
	"regexp"
	"sync"
	"time"
)

// ============================================================================
// 1. DDD TACTICO
// ============================================================================

var (
	ErrMSISDNInvalido    = errors.New("VO MSISDN: viola ITU-T E.164")
	ErrMonedaInvalida    = errors.New("VO Dinero: moneda ISO 4217 no soportada")
	ErrMontoNegativo     = errors.New("VO Dinero: el monto no puede ser negativo")
	ErrSaldoInsuficiente = errors.New("invariante de agregado: saldo insuficiente")
	ErrTransicion        = errors.New("invariante de agregado: transicion de estado invalida")
	ErrCircuitOpen       = errors.New("circuit breaker OPEN: fallo rapido O(1)")
)

var e164Pattern = regexp.MustCompile(`^\+[1-9]\d{6,14}$`)

// MSISDN es un Value Object inmutable: se compara por valor y se valida al nacer.
type MSISDN struct {
	valor string
}

// NuevoMSISDN es un Smart Constructor.
func NuevoMSISDN(raw string) (MSISDN, error) {
	if !e164Pattern.MatchString(raw) {
		return MSISDN{}, fmt.Errorf("%w: %q", ErrMSISDNInvalido, raw)
	}
	return MSISDN{valor: raw}, nil
}

// String implementa fmt.Stringer.
func (m MSISDN) String() string { return m.valor }

// Dinero es un Value Object inmutable. Sus operaciones retornan una NUEVA
// instancia; nunca mutan el receptor. Prohibido float64 para dinero.
type Dinero struct {
	MontoCentavos int64
	Moneda        string
}

// NuevoDinero valida las invariantes del Value Object.
func NuevoDinero(montoCentavos int64, moneda string) (Dinero, error) {
	if montoCentavos < 0 {
		return Dinero{}, fmt.Errorf("%w: %d", ErrMontoNegativo, montoCentavos)
	}
	if moneda != "USD" && moneda != "VES" {
		return Dinero{}, fmt.Errorf("%w: %q", ErrMonedaInvalida, moneda)
	}
	return Dinero{MontoCentavos: montoCentavos, Moneda: moneda}, nil
}

// Sumar retorna un nuevo Dinero con la suma.
func (d Dinero) Sumar(otro Dinero) (Dinero, error) {
	if d.Moneda != otro.Moneda {
		return Dinero{}, fmt.Errorf("%w: %s != %s", ErrMonedaInvalida, d.Moneda, otro.Moneda)
	}
	return NuevoDinero(d.MontoCentavos+otro.MontoCentavos, d.Moneda)
}

// Restar retorna un nuevo Dinero; impide saldos negativos.
func (d Dinero) Restar(otro Dinero) (Dinero, error) {
	if d.Moneda != otro.Moneda {
		return Dinero{}, fmt.Errorf("%w: %s != %s", ErrMonedaInvalida, d.Moneda, otro.Moneda)
	}
	if d.MontoCentavos < otro.MontoCentavos {
		return Dinero{}, ErrSaldoInsuficiente
	}
	return NuevoDinero(d.MontoCentavos-otro.MontoCentavos, d.Moneda)
}

// CargoAplicadoEvent es un Evento de Dominio inmutable (participio pasado).
type CargoAplicadoEvent struct {
	EventID        string
	SubscriptionID string
	MontoCentavos  int64
	Moneda         string
	Descripcion    string
	OcurridoEn     time.Time
}

// Suscripcion5G es la Raiz de Agregado. Toda mutacion pasa por sus metodos.
type Suscripcion5G struct {
	ID      string
	MSISDN  MSISDN
	Saldo   Dinero
	CuotaMB uint64
	Estado  string
	eventos []CargoAplicadoEvent
}

// NuevaSuscripcion5G es el Factory Method del agregado.
func NuevaSuscripcion5G(id string, msisdn MSISDN, saldoInicial Dinero) (*Suscripcion5G, error) {
	if id == "" {
		return nil, errors.New("el ID de la suscripcion es obligatorio")
	}
	s := &Suscripcion5G{
		ID:     id,
		MSISDN: msisdn,
		Saldo:  saldoInicial,
		Estado: "PROVISIONED",
	}
	s.registrarEvento("SuscripcionAprovisionadaEvent", 0, "Alta de la suscripcion 5G")
	return s, nil
}

// Debitar ejecuta T1 de la saga: debita la billetera del agregado.
func (s *Suscripcion5G) Debitar(monto Dinero) error {
	if s.Estado == "COMPENSATED" || s.Estado == "BILLED" {
		return fmt.Errorf("%w: estado %s no admite debito", ErrTransicion, s.Estado)
	}
	nuevoSaldo, err := s.Saldo.Restar(monto)
	if err != nil {
		return err
	}
	s.Saldo = nuevoSaldo
	s.registrarEvento("BilleteraDebitadaEvent", monto.MontoCentavos, "Debito T1 de la saga")
	return nil
}

// AprovisionarQoS ejecuta T2: reserva la cuota 5G en el OCS.
func (s *Suscripcion5G) AprovisionarQoS(megabytes uint64) error {
	if s.Estado != "PROVISIONED" {
		return fmt.Errorf("%w: estado %s no admite aprovisionamiento", ErrTransicion, s.Estado)
	}
	if megabytes == 0 {
		return errors.New("la cuota 5G debe ser mayor a cero")
	}
	s.CuotaMB = megabytes
	s.Estado = "ACTIVE"
	s.registrarEvento("QoS5GAprovisionadoEvent", 0, fmt.Sprintf("Cuota=%d MB", megabytes))
	return nil
}

// EmitirFactura ejecuta T3: cierra la transaccion y emite la factura.
func (s *Suscripcion5G) EmitirFactura(monto Dinero) (string, error) {
	if s.Estado != "ACTIVE" {
		return "", fmt.Errorf("%w: estado %s no admite facturacion", ErrTransicion, s.Estado)
	}
	s.Estado = "BILLED"
	factura := fmt.Sprintf("INV-%s-%d", s.ID, time.Now().UTC().UnixNano())
	s.registrarEvento("FacturaEmitidaEvent", monto.MontoCentavos, "Factura "+factura)
	return factura, nil
}

// RevertirQoS es la compensacion C2: deshace el aprovisionamiento de T2.
func (s *Suscripcion5G) RevertirQoS(motivo string) {
	s.CuotaMB = 0
	s.Estado = "PROVISIONED"
	s.registrarEvento("QoS5GReversoCompensadoEvent", 0, "C2: "+motivo)
}

// CompensarDebito es la compensacion C1: reembolsa el debito de T1.
func (s *Suscripcion5G) CompensarDebito(monto Dinero, motivo string) error {
	nuevoSaldo, err := s.Saldo.Sumar(monto)
	if err != nil {
		return err
	}
	s.Saldo = nuevoSaldo
	s.Estado = "COMPENSATED"
	s.registrarEvento("BilleteraReembolsadaEvent", monto.MontoCentavos, "C1: "+motivo)
	return nil
}

func (s *Suscripcion5G) registrarEvento(nombre string, monto int64, descripcion string) {
	s.eventos = append(s.eventos, CargoAplicadoEvent{
		EventID:        fmt.Sprintf("EVT-%d", len(s.eventos)+1),
		SubscriptionID: s.ID,
		MontoCentavos:  monto,
		Moneda:         s.Saldo.Moneda,
		Descripcion:    nombre + " | " + descripcion,
		OcurridoEn:     time.Now().UTC(),
	})
}

// Eventos retorna una copia inmutable del historial.
func (s *Suscripcion5G) Eventos() []CargoAplicadoEvent {
	copia := make([]CargoAplicadoEvent, len(s.eventos))
	copy(copia, s.eventos)
	return copia
}

// ============================================================================
// 2. CIRCUIT BREAKER + FULL JITTER
// ============================================================================

// CircuitState es el automata finito del breaker.
type CircuitState int

const (
	StateClosed CircuitState = iota
	StateOpen
	StateHalfOpen
)

func (e CircuitState) String() string {
	switch e {
	case StateClosed:
		return "CLOSED"
	case StateOpen:
		return "OPEN"
	case StateHalfOpen:
		return "HALF-OPEN"
	default:
		return "UNKNOWN"
	}
}

// CircuitBreaker es thread-safe: el Mutex protege el estado y los contadores.
type CircuitBreaker struct {
	mu                sync.Mutex
	state             CircuitState
	failureCount      int
	failureThreshold  int
	cooldown          time.Duration
	lastFailure       time.Time
	halfOpenProbes    int
	maxHalfOpenProbes int
}

// NuevoCircuitBreaker construye el automata en estado CLOSED.
func NuevoCircuitBreaker(threshold int, cooldown time.Duration) *CircuitBreaker {
	if threshold < 1 {
		threshold = 1
	}
	return &CircuitBreaker{
		state:             StateClosed,
		failureThreshold:  threshold,
		cooldown:          cooldown,
		maxHalfOpenProbes: 1,
	}
}

// Execute ejecuta la accion protegida y aplica la transicion de estados.
func (cb *CircuitBreaker) Execute(action func() error) error {
	cb.mu.Lock()

	if cb.state == StateOpen {
		if time.Since(cb.lastFailure) <= cb.cooldown {
			cb.mu.Unlock()
			return ErrCircuitOpen
		}
		cb.state = StateHalfOpen
		cb.halfOpenProbes = 0
		fmt.Println("    [CircuitBreaker] Cooldown expirado -> HALF-OPEN (sondeo)")
	}

	if cb.state == StateHalfOpen {
		if cb.halfOpenProbes >= cb.maxHalfOpenProbes {
			cb.mu.Unlock()
			return ErrCircuitOpen
		}
		cb.halfOpenProbes++
	}

	cb.mu.Unlock()

	err := action()

	cb.mu.Lock()
	defer cb.mu.Unlock()

	if err != nil {
		cb.failureCount++
		cb.lastFailure = time.Now()
		if cb.state == StateHalfOpen || cb.failureCount >= cb.failureThreshold {
			cb.state = StateOpen
			fmt.Printf("    [CircuitBreaker] Fallo (%d/%d) -> estado OPEN\n",
				cb.failureCount, cb.failureThreshold)
		}
		return err
	}

	cb.failureCount = 0
	cb.halfOpenProbes = 0
	if cb.state != StateClosed {
		fmt.Println("    [CircuitBreaker] Sondeo exitoso -> CLOSED")
	}
	cb.state = StateClosed
	return nil
}

// BackoffFullJitter implementa la ecuacion de AWS:
//
//	T_cap(k) = min(T_max, T_base * 2^k)
//	T_sleep(k) = Uniform(0, T_cap(k))
func BackoffFullJitter(attempt int) time.Duration {
	const baseMs = 100.0
	const maxMs = 10_000.0

	expCap := math.Min(maxMs, baseMs*math.Pow(2, float64(attempt)))
	sleepMs := rand.Float64() * expCap
	return time.Duration(sleepMs) * time.Millisecond
}

// ============================================================================
// 3. ORQUESTADOR SAGA
// ============================================================================

// SagaOrchestrator coordina T1 -> T2 -> T3 y compensa en orden inverso.
type SagaOrchestrator struct {
	Sub      *Suscripcion5G
	Breaker  *CircuitBreaker
	FallarT2 bool
	FallarT3 bool
	Intentos int
}

// Ejecutar corre la saga y retorna el error final (nil si hubo commit).
func (s *SagaOrchestrator) Ejecutar(monto Dinero, quotaMB uint64) error {
	fmt.Printf("\n--- SAGA: suscripcion=%s | saldo inicial=%d centavos | monto=%d ---\n",
		s.Sub.ID, s.Sub.Saldo.MontoCentavos, monto.MontoCentavos)

	// ------------------------------------------------------------------
	// T1: debitar la billetera (transaccion local en el contexto FinTech)
	// ------------------------------------------------------------------
	if err := s.Sub.Debitar(monto); err != nil {
		fmt.Printf("  [T1 FALLO] %v\n", err)
		return err
	}
	fmt.Printf("  [T1 OK] Billetera debitada. Saldo=%d centavos\n", s.Sub.Saldo.MontoCentavos)

	// ------------------------------------------------------------------
	// T2: aprovisionar QoS 5G (servicio remoto protegido por breaker)
	// ------------------------------------------------------------------
	var errT2 error
	for attempt := 0; attempt < s.Intentos; attempt++ {
		errT2 = s.Breaker.Execute(func() error {
			if s.FallarT2 {
				return errors.New("timeout gRPC DEADLINE_EXCEEDED en el OCS 3GPP")
			}
			return s.Sub.AprovisionarQoS(quotaMB)
		})

		if errT2 == nil {
			break
		}

		espera := BackoffFullJitter(attempt)
		fmt.Printf("  [T2 intento %d FALLO] %v | Full Jitter=%v\n",
			attempt+1, errT2, espera)

		if errors.Is(errT2, ErrCircuitOpen) {
			// El breaker ya esta abierto: no tiene sentido seguir golpeando la red.
			break
		}
		time.Sleep(espera)
	}

	if errT2 != nil {
		// Compensacion C1 (unica transaccion completada: T1).
		fmt.Println("  [SAGA] Fallo definitivo en T2 -> compensacion C1 (reembolso)")
		if err := s.Sub.CompensarDebito(monto, errT2.Error()); err != nil {
			fmt.Printf("  [C1 ERROR] %v\n", err)
		} else {
			fmt.Printf("  [C1 OK] Saldo restaurado=%d centavos | estado=%s\n",
				s.Sub.Saldo.MontoCentavos, s.Sub.Estado)
		}
		return errT2
	}
	fmt.Printf("  [T2 OK] QoS aprovisionado: %d MB | estado=%s\n", s.Sub.CuotaMB, s.Sub.Estado)

	// ------------------------------------------------------------------
	// T3: emitir factura. Si falla, compensar C2 y luego C1 (orden inverso).
	// ------------------------------------------------------------------
	if s.FallarT3 {
		errT3 := errors.New("fallo al emitir la factura en el contexto BSS")
		fmt.Printf("  [T3 FALLO] %v\n", errT3)
		fmt.Println("  [SAGA] Compensando en orden inverso: C2 (QoS) -> C1 (reembolso)")

		s.Sub.RevertirQoS(errT3.Error())
		fmt.Println("  [C2 OK] Cuota 5G revertida")

		if err := s.Sub.CompensarDebito(monto, errT3.Error()); err != nil {
			fmt.Printf("  [C1 ERROR] %v\n", err)
		} else {
			fmt.Printf("  [C1 OK] Saldo restaurado=%d centavos | estado=%s\n",
				s.Sub.Saldo.MontoCentavos, s.Sub.Estado)
		}
		return errT3
	}

	factura, err := s.Sub.EmitirFactura(monto)
	if err != nil {
		fmt.Printf("  [T3 FALLO] %v\n", err)
		return err
	}
	fmt.Printf("  [T3 OK] Factura emitida=%s | estado=%s | saldo=%d centavos\n",
		factura, s.Sub.Estado, s.Sub.Saldo.MontoCentavos)
	fmt.Println("  [SAGA COMMIT] T1 + T2 + T3 confirmadas.")
	return nil
}

// ============================================================================
// 4. COMPOSITION ROOT / DEMOSTRACION
// ============================================================================

func main() {
	// Desde Go 1.20 el generador global math/rand se siembra solo; no se
	// requiere rand.Seed(). Full Jitter usa rand.Float64() del generador global.
	msisdn, err := NuevoMSISDN("+584144150522")
	if err != nil {
		panic(err)
	}

	saldoInicial, err := NuevoDinero(50_000, "USD")
	if err != nil {
		panic(err)
	}
	precio, err := NuevoDinero(15_000, "USD")
	if err != nil {
		panic(err)
	}

	fmt.Println("=== MOTOR BSS: DDD + CIRCUIT BREAKER + FULL JITTER + SAGA ===")

	// ------------------------------------------------------------------
	// Escenario 1: camino feliz (T1 -> T2 -> T3)
	// ------------------------------------------------------------------
	sub1, _ := NuevaSuscripcion5G("SUB-7701", msisdn, saldoInicial)
	saga1 := &SagaOrchestrator{
		Sub:      sub1,
		Breaker:  NuevoCircuitBreaker(2, 2*time.Second),
		Intentos: 3,
	}
	if err := saga1.Ejecutar(precio, 20_480); err != nil {
		fmt.Printf("  [Escenario 1] error inesperado: %v\n", err)
	}
	imprimirEventos(sub1)

	// ------------------------------------------------------------------
	// Escenario 2: fallo en T2 -> breaker OPEN + compensacion C1
	// ------------------------------------------------------------------
	sub2, _ := NuevaSuscripcion5G("SUB-7702", msisdn, saldoInicial)
	saga2 := &SagaOrchestrator{
		Sub:      sub2,
		Breaker:  NuevoCircuitBreaker(2, 5*time.Second),
		FallarT2: true,
		Intentos: 4,
	}
	if err := saga2.Ejecutar(precio, 20_480); err == nil {
		fmt.Println("  [Escenario 2] ERROR: se esperaba un fallo")
	}
	imprimirEventos(sub2)

	// ------------------------------------------------------------------
	// Escenario 3: fallo en T3 -> compensaciones C2 y C1 en reversa
	// ------------------------------------------------------------------
	sub3, _ := NuevaSuscripcion5G("SUB-7703", msisdn, saldoInicial)
	saga3 := &SagaOrchestrator{
		Sub:      sub3,
		Breaker:  NuevoCircuitBreaker(2, 2*time.Second),
		FallarT3: true,
		Intentos: 3,
	}
	if err := saga3.Ejecutar(precio, 20_480); err == nil {
		fmt.Println("  [Escenario 3] ERROR: se esperaba un fallo")
	}
	imprimirEventos(sub3)

	fmt.Println("\n=== FIN: consistencia eventual restaurada por compensaciones ===")
}

func imprimirEventos(sub *Suscripcion5G) {
	fmt.Printf("  Bitacora de %s (estado final=%s, saldo=%d, cuota=%d MB):\n",
		sub.ID, sub.Estado, sub.Saldo.MontoCentavos, sub.CuotaMB)
	for _, evento := range sub.Eventos() {
		fmt.Printf("    %s | %-55s | %d centavos\n",
			evento.EventID, evento.Descripcion, evento.MontoCentavos)
	}
}
