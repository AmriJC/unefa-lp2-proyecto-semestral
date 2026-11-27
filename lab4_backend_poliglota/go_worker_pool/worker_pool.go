// ============================================================================
// lab4_backend_poliglota/go_worker_pool/worker_pool.go
//
// Worker Pool CSP con W=4 Goroutines, canales tipados y direccionales,
// sync.WaitGroup y contadores atomicos. Requisito excluyente:
//
//   go run -race lab4_backend_poliglota/go_worker_pool/worker_pool.go
//        -> 0 Data Races
//
// Modelo del planificador GMP:
//   G (goroutine)  -> unidad de trabajo logica.
//   M (machine)    -> hilo del SO.
//   P (processor)  -> contexto de ejecucion con cola local de Gs.
// Los canales desacoplan la produccion del consumo y el WaitGroup coordina
// el cierre sin cerrar un canal con escritores activos.
// ============================================================================

package main

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

// Transaccion es el DTO de entrada del motor antifraude.
type Transaccion struct {
	ID            int
	MSISDN        string
	MontoCentavos int64
	Pais          string
}

// ResultadoAuditoria es la salida de cada worker.
type ResultadoAuditoria struct {
	TransaccionID int
	Sospechosa    bool
	Motivo        string
}

// ProcesadorTransaccion es una interfaz de tipado estructural implicito:
// cualquier struct que implemente Procesar la satisface sin "implements".
type ProcesadorTransaccion interface {
	Procesar(tx Transaccion) ResultadoAuditoria
}

// ProcesadorReglas implementa las reglas de negocio del motor antifraude.
type ProcesadorReglas struct {
	UmbralMontoCentavos int64
}

// Procesar aplica reglas deterministas y devuelve una alerta si corresponde.
func (p ProcesadorReglas) Procesar(tx Transaccion) ResultadoAuditoria {
	if tx.MontoCentavos > p.UmbralMontoCentavos {
		return ResultadoAuditoria{
			TransaccionID: tx.ID,
			Sospechosa:    true,
			Motivo:        "monto_atipico",
		}
	}
	if tx.Pais == "XX" {
		return ResultadoAuditoria{
			TransaccionID: tx.ID,
			Sospechosa:    true,
			Motivo:        "pais_riesgo",
		}
	}
	return ResultadoAuditoria{
		TransaccionID: tx.ID,
		Sospechosa:    false,
		Motivo:        "OK",
	}
}

// contadores agrupa los atomic.Int64 compartidos por los workers.
// No requiere Mutex: cada Add es una operacion atomica a nivel de CPU.
type contadores struct {
	procesadas atomic.Int64
	alertas    atomic.Int64
}

// lanzarWorkers despliega W goroutines consumidoras.
//
// Direccion de los canales (contrato del enunciado):
//   - jobs    <-chan Transaccion : el worker SOLO puede leer.
//   - results chan<- Resultado   : el worker SOLO puede escribir.
//
// El productor cierra jobs; el WaitGroup cierra results cuando todos terminan.
func lanzarWorkers(
	jobs <-chan Transaccion,
	results chan<- ResultadoAuditoria,
	procesador ProcesadorTransaccion,
	workers int,
	c *contadores,
	wg *sync.WaitGroup,
) {
	for w := 0; w < workers; w++ {
		wg.Add(1)

		go func(workerID int) {
			defer wg.Done()

			for tx := range jobs {
				res := procesador.Procesar(tx)

				// Contadores atomicos: no requieren Mutex y no generan data races.
				c.procesadas.Add(1)
				if res.Sospechosa {
					c.alertas.Add(1)
				}

				results <- res
			}
		}(w)
	}
}

// EjecutarWorkerPool orquesta el pipeline completo:
//
//	productor -> jobs (buffered) -> W workers -> results -> colector
func EjecutarWorkerPool(
	transacciones []Transaccion,
	procesador ProcesadorTransaccion,
	workers int,
) (resultados []ResultadoAuditoria, procesadas int64, alertas int64) {
	if workers < 1 {
		workers = 1
	}

	// Buffer = W: absorbe rafagas cortas sin bloquear al productor.
	jobs := make(chan Transaccion, workers)
	results := make(chan ResultadoAuditoria, workers)

	var wg sync.WaitGroup
	var c contadores

	lanzarWorkers(jobs, results, procesador, workers, &c, &wg)

	// Cierre ordenado: cuando todos los workers terminan, se cierra results.
	go func() {
		wg.Wait()
		close(results)
	}()

	// Productor: alimenta el canal y lo cierra (nadie mas escribe en jobs).
	go func() {
		for _, tx := range transacciones {
			jobs <- tx
		}
		close(jobs)
	}()

	// Colector: unico dueno del slice resultados (no hay escritura concurrente).
	for res := range results {
		resultados = append(resultados, res)
	}

	// Orden determinista para que la salida sea reproducible.
	sort.Slice(resultados, func(i, j int) bool {
		return resultados[i].TransaccionID < resultados[j].TransaccionID
	})

	return resultados, c.procesadas.Load(), c.alertas.Load()
}

func main() {
	const totalTransacciones = 100_000
	const workers = 4

	// Generacion del lote de prueba.
	lote := make([]Transaccion, totalTransacciones)
	for i := 0; i < totalTransacciones; i++ {
		pais := "VE"
		if i%1003 == 0 {
			pais = "XX"
		}
		monto := int64(100 + (i % 50_000))
		if i%997 == 0 {
			monto = 950_000 + int64(i)
		}
		lote[i] = Transaccion{
			ID:            i + 1,
			MSISDN:        fmt.Sprintf("+58414%07d", i%10_000_000),
			MontoCentavos: monto,
			Pais:          pais,
		}
	}

	procesador := ProcesadorReglas{UmbralMontoCentavos: 500_000}

	fmt.Println("=== MOTOR ANTIFRAUDE GO: WORKER POOL CSP ===")
	fmt.Printf("  Transacciones : %d\n", totalTransacciones)
	fmt.Printf("  Workers (W)   : %d\n", workers)
	fmt.Printf("  Canales       : jobs (<-chan) / results (chan<-)\n")

	inicio := time.Now()
	resultados, procesadas, alertas := EjecutarWorkerPool(lote, procesador, workers)
	duracion := time.Since(inicio)

	fmt.Println("\n=== RESULTADOS ===")
	fmt.Printf("  Procesadas        : %d\n", procesadas)
	fmt.Printf("  Alertas           : %d\n", alertas)
	fmt.Printf("  Resultados        : %d\n", len(resultados))
	fmt.Printf("  Duracion          : %v\n", duracion)
	if duracion > 0 {
		fmt.Printf("  Throughput        : %.0f tx/segundo\n",
			float64(procesadas)/duracion.Seconds())
	}

	// Invariante: ningun resultado puede perderse ni duplicarse.
	if procesadas != totalTransacciones || int64(len(resultados)) != totalTransacciones {
		fmt.Println("  [FALLO] Se perdieron o duplicaron resultados en el pipeline.")
		return
	}

	// Muestra de las primeras alertas ordenadas.
	mostradas := 0
	for _, res := range resultados {
		if !res.Sospechosa {
			continue
		}
		fmt.Printf("  [ALERTA] tx=%d motivo=%s\n", res.TransaccionID, res.Motivo)
		mostradas++
		if mostradas == 5 {
			break
		}
	}

	fmt.Println("\n  [OK] Worker Pool finalizado; ejecute con -race para verificar 0 Data Races.")
}
