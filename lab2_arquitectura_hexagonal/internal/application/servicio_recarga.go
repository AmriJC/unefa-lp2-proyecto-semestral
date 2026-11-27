// Package application orquesta el caso de uso. Solo depende de las interfaces
// de ports (DIP). No importa HTTP, SQL ni frameworks.
package application

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"unefa-lp2/lab2/internal/domain"
	"unefa-lp2/lab2/internal/ports"
)

// Codigos de estado alineados con RFC 7231 / RFC 9110.
const (
	HTTPOK                  = 200
	HTTPCreated             = 201
	HTTPBadRequest          = 400
	HTTPNotFound            = 404
	HTTPConflict            = 409
	HTTPUnprocessableEntity = 422
	HTTPInternalServerError = 500
	HTTPBadGateway          = 502
	HTTPServiceUnavailable  = 503
)

// ResultadoRecarga transporta el codigo HTTP, la entidad y el error de dominio.
type ResultadoRecarga struct {
	CodigoHTTP  int
	Transaccion *domain.TransaccionRecarga
	Err         error
}

// ServicioRecarga es el caso de uso orquestador.
type ServicioRecarga struct {
	repo      ports.RepositorioTransacciones
	pasarela  ports.PasarelaPagoBancaria
	auditoria ports.NotificadorAuditoria
}

// NuevoServicioRecarga inyecta unicamente abstracciones (Composition Root en main).
func NuevoServicioRecarga(
	repo ports.RepositorioTransacciones,
	pasarela ports.PasarelaPagoBancaria,
	auditoria ports.NotificadorAuditoria,
) *ServicioRecarga {
	return &ServicioRecarga{repo: repo, pasarela: pasarela, auditoria: auditoria}
}

// EjecutarRecarga implementa la idempotencia exigida por el RFC 7231 usando la
// moneda por defecto del laboratorio (USD):
//   - Si la Idempotency-Key ya fue procesada, retorna 200 con la transaccion
//     original SIN volver a debitar al cliente.
//   - Si el ID ya existe con otra llave, retorna 409 Conflict.
//   - Si el dominio rechaza los datos, retorna 422.
func (s *ServicioRecarga) EjecutarRecarga(
	ctx context.Context,
	id, idempotencyKey, msisdn string,
	montoCentavos int64,
) ResultadoRecarga {
	return s.ejecutarRecarga(ctx, id, idempotencyKey, msisdn, montoCentavos, "USD")
}

// EjecutarRecargaConMoneda honra el campo `currency` del contrato OpenAPI. La
// validacion de la moneda sigue perteneciendo al dominio: si no es ISO 4217
// soportada, el constructor devuelve error y el caso de uso responde 422.
func (s *ServicioRecarga) EjecutarRecargaConMoneda(
	ctx context.Context,
	id, idempotencyKey, msisdn string,
	montoCentavos int64,
	moneda string,
) ResultadoRecarga {
	return s.ejecutarRecarga(ctx, id, idempotencyKey, msisdn, montoCentavos, moneda)
}

// ejecutarRecarga concentra la secuencia comun para no duplicar reglas.
func (s *ServicioRecarga) ejecutarRecarga(
	ctx context.Context,
	id, idempotencyKey, msisdn string,
	montoCentavos int64,
	moneda string,
) ResultadoRecarga {
	// 1. Guardia de idempotencia: la llave es el contrato de reintento seguro.
	previa, existe, err := s.repo.BuscarPorIdempotencia(ctx, idempotencyKey)
	if err != nil {
		return ResultadoRecarga{CodigoHTTP: HTTPServiceUnavailable, Err: err}
	}
	if existe {
		return ResultadoRecarga{CodigoHTTP: HTTPOK, Transaccion: previa}
	}

	// 2. Colision de identidad: mismo ID con otra llave no es un reintento.
	porID, existeID, err := s.repo.BuscarPorID(ctx, id)
	if err != nil {
		return ResultadoRecarga{CodigoHTTP: HTTPServiceUnavailable, Err: err}
	}
	if existeID {
		return ResultadoRecarga{
			CodigoHTTP:  HTTPConflict,
			Transaccion: porID,
			Err:         fmt.Errorf("conflicto: la transaccion %s ya existe con otra Idempotency-Key", id),
		}
	}

	// 3. Validacion de invariantes en el nucleo de dominio.
	tx, err := domain.NuevaTransaccionRecargaConMoneda(
		id, idempotencyKey, msisdn, montoCentavos, moneda,
	)
	if err != nil {
		return ResultadoRecarga{CodigoHTTP: HTTPUnprocessableEntity, Err: err}
	}

	// 4. Cobro en la pasarela externa (puerto de salida).
	referencia, err := s.pasarela.Cobrar(ctx, tx.MSISDN, tx.MontoCentavos, tx.IdempotencyKey)
	if err != nil {
		_ = tx.Rechazar()
		_ = s.repo.Guardar(ctx, tx)
		_ = s.auditoria.Registrar(ctx, "RECARGA_RECHAZADA_PASARELA", tx)
		return ResultadoRecarga{
			CodigoHTTP:  HTTPBadGateway,
			Transaccion: tx,
			Err:         fmt.Errorf("pasarela bancaria rechazo el cobro: %w", err),
		}
	}

	// 5. Confirmacion del agregado y persistencia.
	if err := tx.Aprobar(); err != nil {
		return ResultadoRecarga{CodigoHTTP: HTTPInternalServerError, Transaccion: tx, Err: err}
	}
	if err := s.repo.Guardar(ctx, tx); err != nil {
		return ResultadoRecarga{CodigoHTTP: HTTPServiceUnavailable, Transaccion: tx, Err: err}
	}

	_ = s.auditoria.Registrar(ctx, "RECARGA_APROBADA:"+strings.TrimSpace(referencia), tx)

	return ResultadoRecarga{CodigoHTTP: HTTPCreated, Transaccion: tx}
}

// Buscar devuelve una transaccion por ID para el endpoint GET.
func (s *ServicioRecarga) Buscar(ctx context.Context, id string) ResultadoRecarga {
	tx, existe, err := s.repo.BuscarPorID(ctx, id)
	if err != nil {
		return ResultadoRecarga{CodigoHTTP: HTTPServiceUnavailable, Err: err}
	}
	if !existe {
		return ResultadoRecarga{
			CodigoHTTP: HTTPNotFound,
			Err:        errors.New("transaccion no encontrada"),
		}
	}
	return ResultadoRecarga{CodigoHTTP: HTTPOK, Transaccion: tx}
}
