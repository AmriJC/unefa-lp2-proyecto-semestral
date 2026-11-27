// Package domain contiene el nucleo puro del negocio (Enterprise Business Rules).
//
// REGLA ARQUITECTONICA: este paquete NO importa bases de datos, HTTP, gRPC ni
// frameworks externos. Su inestabilidad es I = Ce / (Ca + Ce) = 0 / (Ca + 0) = 0.
package domain

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// EstadoTransaccion modela la maquina de estados finita del agregado.
type EstadoTransaccion string

const (
	EstadoPendiente EstadoTransaccion = "PENDIENTE"
	EstadoAprobada  EstadoTransaccion = "APROBADA"
	EstadoRechazada EstadoTransaccion = "RECHAZADA"
)

var (
	// ErrMSISDNInvalido se retorna cuando el numero no cumple ITU-T E.164.
	ErrMSISDNInvalido = errors.New("violacion ITU-T E.164: MSISDN invalido")

	// ErrMontoInvalido protege la invariante FinTech: enteros positivos en centavos.
	ErrMontoInvalido = errors.New("invariante FinTech: el monto en centavos debe ser > 0")

	// ErrIdempotencyKeyInvalida exige UUID v4 para reintentos seguros (RFC 7231).
	ErrIdempotencyKeyInvalida = errors.New("Idempotency-Key invalida: se exige UUID v4")

	// ErrIDInvalido evita transacciones sin identidad.
	ErrIDInvalido = errors.New("el ID de la transaccion no puede estar vacio")

	// ErrTransicionInvalida impide saltos ilegales en la maquina de estados.
	ErrTransicionInvalida = errors.New("transicion de estado no permitida")

	// ErrMonedaInvalida restringe el catalogo ISO 4217 del laboratorio.
	ErrMonedaInvalida = errors.New("moneda no soportada: use USD o VES")
)

var (
	// ITU-T E.164: "+" seguido de 1-9 y entre 6 y 14 digitos adicionales.
	e164Regex = regexp.MustCompile(`^\+[1-9]\d{6,14}$`)

	// UUID v4 canonico (version 4 y variante RFC 4122).
	uuidV4Regex = regexp.MustCompile(
		`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-4[0-9a-fA-F]{3}-[89abAB][0-9a-fA-F]{3}-[0-9a-fA-F]{12}$`,
	)
)

// TransaccionRecarga es la raiz del agregado de la pasarela de recargas.
//
// Invariantes:
//  1. MSISDN valido bajo ITU-T E.164.
//  2. Monto estrictamente positivo expresado en centavos (int64, nunca float64).
//  3. La llave de idempotencia es un UUID v4.
//  4. Solo se permite PENDIENTE -> APROBADA o PENDIENTE -> RECHAZADA.
type TransaccionRecarga struct {
	ID             string
	IdempotencyKey string
	MSISDN         string
	MontoCentavos  int64
	Moneda         string
	Estado         EstadoTransaccion
	CreadaEn       time.Time
	ActualizadaEn  time.Time
}

// NuevaTransaccionRecarga es un Smart Constructor: impide que nazca una entidad
// invalida en memoria. No recibe float64 a proposito.
func NuevaTransaccionRecarga(id, idempKey, msisdn string, montoCentavos int64) (*TransaccionRecarga, error) {
	return NuevaTransaccionRecargaConMoneda(id, idempKey, msisdn, montoCentavos, "USD")
}

// NuevaTransaccionRecargaConMoneda permite elegir una moneda ISO 4217 soportada.
func NuevaTransaccionRecargaConMoneda(id, idempKey, msisdn string, montoCentavos int64, moneda string) (*TransaccionRecarga, error) {
	if strings.TrimSpace(id) == "" {
		return nil, ErrIDInvalido
	}
	if !uuidV4Regex.MatchString(idempKey) {
		return nil, ErrIdempotencyKeyInvalida
	}
	if !e164Regex.MatchString(msisdn) {
		return nil, fmt.Errorf("%w: %q", ErrMSISDNInvalido, msisdn)
	}
	if montoCentavos <= 0 {
		return nil, fmt.Errorf("%w: %d", ErrMontoInvalido, montoCentavos)
	}
	if moneda != "USD" && moneda != "VES" {
		return nil, fmt.Errorf("%w: %q", ErrMonedaInvalida, moneda)
	}

	ahora := time.Now().UTC()
	return &TransaccionRecarga{
		ID:             id,
		IdempotencyKey: idempKey,
		MSISDN:         msisdn,
		MontoCentavos:  montoCentavos,
		Moneda:         moneda,
		Estado:         EstadoPendiente,
		CreadaEn:       ahora,
		ActualizadaEn:  ahora,
	}, nil
}

// Aprobar ejecuta la transicion PENDIENTE -> APROBADA.
func (t *TransaccionRecarga) Aprobar() error {
	if t.Estado != EstadoPendiente {
		return fmt.Errorf("%w: %s -> APROBADA", ErrTransicionInvalida, t.Estado)
	}
	t.Estado = EstadoAprobada
	t.ActualizadaEn = time.Now().UTC()
	return nil
}

// Rechazar ejecuta la transicion PENDIENTE -> RECHAZADA.
func (t *TransaccionRecarga) Rechazar() error {
	if t.Estado != EstadoPendiente {
		return fmt.Errorf("%w: %s -> RECHAZADA", ErrTransicionInvalida, t.Estado)
	}
	t.Estado = EstadoRechazada
	t.ActualizadaEn = time.Now().UTC()
	return nil
}

// EsFinal indica si el agregado ya no admite mas transiciones.
func (t *TransaccionRecarga) EsFinal() bool {
	return t.Estado == EstadoAprobada || t.Estado == EstadoRechazada
}

// String facilita la auditoria sin acoplar el dominio a un logger.
func (t *TransaccionRecarga) String() string {
	return fmt.Sprintf(
		"Transaccion{id=%s, msisdn=%s, monto=%d %s, estado=%s}",
		t.ID, t.MSISDN, t.MontoCentavos, t.Moneda, t.Estado,
	)
}
