// Package adapters contiene implementaciones concretas de los puertos.
// Es la capa volatil: aqui si pueden aparecer detalles de infraestructura.
package adapters

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"unefa-lp2/lab2/internal/domain"
	"unefa-lp2/lab2/internal/ports"
)

// RepositorioMemoria es un adaptador secundario thread-safe.
// En produccion se sustituye por PostgreSQL sin tocar dominio ni aplicacion.
type RepositorioMemoria struct {
	mu              sync.RWMutex
	porID           map[string]*domain.TransaccionRecarga
	porIdempotencia map[string]*domain.TransaccionRecarga
}

// NuevoRepositorioMemoria crea el adaptador en memoria.
func NuevoRepositorioMemoria() *RepositorioMemoria {
	return &RepositorioMemoria{
		porID:           make(map[string]*domain.TransaccionRecarga),
		porIdempotencia: make(map[string]*domain.TransaccionRecarga),
	}
}

// BuscarPorIdempotencia implementa ports.RepositorioTransacciones.
func (r *RepositorioMemoria) BuscarPorIdempotencia(_ context.Context, key string) (*domain.TransaccionRecarga, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	tx, ok := r.porIdempotencia[key]
	if !ok {
		return nil, false, nil
	}
	return clonar(tx), true, nil
}

// BuscarPorID implementa ports.RepositorioTransacciones.
func (r *RepositorioMemoria) BuscarPorID(_ context.Context, id string) (*domain.TransaccionRecarga, bool, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	tx, ok := r.porID[id]
	if !ok {
		return nil, false, nil
	}
	return clonar(tx), true, nil
}

// Guardar implementa ports.RepositorioTransacciones.
func (r *RepositorioMemoria) Guardar(_ context.Context, tx *domain.TransaccionRecarga) error {
	if tx == nil {
		return fmt.Errorf("no se puede guardar una transaccion nil")
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	copia := clonar(tx)
	r.porID[copia.ID] = copia
	r.porIdempotencia[copia.IdempotencyKey] = copia
	return nil
}

func clonar(tx *domain.TransaccionRecarga) *domain.TransaccionRecarga {
	copia := *tx
	return &copia
}

// PasarelaPagoSimulada representa al banco. Cuenta los cobros efectivos para
// demostrar que tres reintentos con la misma llave cobran una sola vez.
type PasarelaPagoSimulada struct {
	cobros atomic.Int64
	fallar bool
}

// NuevaPasarelaPagoSimulada construye la pasarela.
func NuevaPasarelaPagoSimulada(fallar bool) *PasarelaPagoSimulada {
	return &PasarelaPagoSimulada{fallar: fallar}
}

// Cobrar implementa ports.PasarelaPagoBancaria.
func (p *PasarelaPagoSimulada) Cobrar(_ context.Context, msisdn string, montoCentavos int64, idempotencyKey string) (string, error) {
	if p.fallar {
		return "", fmt.Errorf("timeout del adquirente para %s", msisdn)
	}
	// Prefijo seguro: el contrato exige UUID, pero un adaptador no debe
	// entrar en panico si recibiera una llave mas corta.
	prefijo := idempotencyKey
	if len(prefijo) > 8 {
		prefijo = prefijo[:8]
	}

	p.cobros.Add(1)
	return fmt.Sprintf("REF-%s-%d", prefijo, montoCentavos), nil
}

// CobrosEfectivos expone el contador para las aserciones de main.
func (p *PasarelaPagoSimulada) CobrosEfectivos() int64 {
	return p.cobros.Load()
}

// AuditoriaConsola imprime eventos en stdout (adaptador secundario).
type AuditoriaConsola struct {
	mu      sync.Mutex
	eventos []string
}

// NuevoAuditoriaConsola construye el adaptador.
func NuevoAuditoriaConsola() *AuditoriaConsola {
	return &AuditoriaConsola{}
}

// Registrar implementa ports.NotificadorAuditoria.
func (a *AuditoriaConsola) Registrar(_ context.Context, evento string, tx *domain.TransaccionRecarga) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	linea := fmt.Sprintf("[AUDIT] %-32s %s", evento, tx)
	a.eventos = append(a.eventos, linea)
	fmt.Println("  " + linea)
	return nil
}

// TotalEventos devuelve cuantos eventos se registraron.
func (a *AuditoriaConsola) TotalEventos() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.eventos)
}

// Verificacion en tiempo de compilacion de que los adaptadores cumplen los puertos.
var (
	_ ports.RepositorioTransacciones = (*RepositorioMemoria)(nil)
	_ ports.PasarelaPagoBancaria     = (*PasarelaPagoSimulada)(nil)
	_ ports.NotificadorAuditoria     = (*AuditoriaConsola)(nil)
)
