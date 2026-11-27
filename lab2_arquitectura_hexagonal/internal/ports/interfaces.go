// Package ports declara las abstracciones (interfaces) que conectan el nucleo
// con el mundo exterior. Aplican los principios DIP e ISP de SOLID.
package ports

import (
	"context"

	"unefa-lp2/lab2/internal/domain"
)

// RepositorioTransacciones es un puerto de salida (driven port).
// El dominio y la aplicacion desconocen si detras hay memoria, PostgreSQL o ScyllaDB.
type RepositorioTransacciones interface {
	BuscarPorIdempotencia(ctx context.Context, idempotencyKey string) (*domain.TransaccionRecarga, bool, error)
	BuscarPorID(ctx context.Context, id string) (*domain.TransaccionRecarga, bool, error)
	Guardar(ctx context.Context, tx *domain.TransaccionRecarga) error
}

// PasarelaPagoBancaria es un puerto de salida hacia el banco/adquirente.
// Recibe la Idempotency-Key para que el proveedor real pueda deduplicar del
// lado del banco; la garantia local de "no cobrar dos veces" se implementa en
// la capa de aplicacion, antes de invocar este puerto.
type PasarelaPagoBancaria interface {
	Cobrar(ctx context.Context, msisdn string, montoCentavos int64, idempotencyKey string) (referencia string, err error)
}

// NotificadorAuditoria registra eventos inmutables para trazabilidad.
type NotificadorAuditoria interface {
	Registrar(ctx context.Context, evento string, tx *domain.TransaccionRecarga) error
}
