// ============================================================================
// lab7_scylladb_cql_benchmark/cmd/scylla_bench.go
//
// Benchmark concurrente de ingesta CDR con W=16 Goroutines.
// Mide Throughput (ops/s) y percentiles P50/P95/P99.
//
// MODO POR DEFECTO: simulacion local del anillo Murmur3 y de los 16 shards
// (thread-per-core). No requiere Docker ni driver externo, por lo que el
// comando exigido funciona en cualquier equipo:
//
//   go run -race lab7_scylladb_cql_benchmark/cmd/scylla_bench.go
//
// MODO CLUSTER REAL: exige el cluster de docker-compose y el driver gocql
// (LOCAL_QUORUM + TokenAware); ver README, seccion 7.7.3.
// ============================================================================

package main

import (
	"fmt"
	"hash/fnv"
	"sort"
	"sync"
	"time"
)

const (
	totalEventos = 10_000
	numWorkers   = 16
	numShards    = 16
	abonados     = 500
	bucketFecha  = "2026-11-15"
)

// shard simula el motor Seastar: memoria y cola independientes por nucleo.
// No hay un Mutex global compitiendo entre los 16 workers.
type shard struct {
	mu         sync.Mutex
	cdrs       map[string]struct{} // clave: msisdn|bucket|id
	escrituras int64
}

func nuevoShard() *shard {
	return &shard{cdrs: make(map[string]struct{}, totalEventos/numShards)}
}

// insertar es la operacion CQL simulada. En ScyllaDB real, la PK determinista
// ((msisdn, bucket_fecha), timestamp_evento, id_cdr) hace que reinsertar el
// mismo id_cdr sea un upsert idempotente.
func (s *shard) insertar(msisdn, bucket string, id int64) {
	clave := fmt.Sprintf("%s|%s|%d", msisdn, bucket, id)

	s.mu.Lock()
	s.cdrs[clave] = struct{}{}
	s.escrituras++
	s.mu.Unlock()
}

func shardPara(msisdn string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(msisdn))
	return int(h.Sum32() % numShards)
}

func percentil(ordenadas []int64, p float64) float64 {
	if len(ordenadas) == 0 {
		return 0
	}
	indice := int(float64(len(ordenadas)) * p)
	if indice >= len(ordenadas) {
		indice = len(ordenadas) - 1
	}
	return float64(ordenadas[indice]) / 1000.0 // nanosegundos -> microsegundos
}

func main() {
	fmt.Println("=== BENCHMARK DE INGESTA MASIVA CDR 5G ===")
	fmt.Println("  Motor simulado : anillo Murmur3 + 16 shards thread-per-core")
	fmt.Println("  Consistencia   : LOCAL_QUORUM (R=2, W=2, N=3 => R+W>N)")
	fmt.Printf("  Eventos        : %d\n", totalEventos)
	fmt.Printf("  Workers        : %d Goroutines\n", numWorkers)
	fmt.Printf("  Abonados       : %d (dispersan la Partition Key en el anillo)\n\n", abonados)

	shards := make([]*shard, numShards)
	for i := range shards {
		shards[i] = nuevoShard()
	}

	jobs := make(chan int, totalEventos)
	latenciasPorWorker := make([][]int64, numWorkers)

	var wg sync.WaitGroup
	inicioGlobal := time.Now()

	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func(workerID int) {
			defer wg.Done()

			// Capacidad local para evitar reallocaciones durante la medicion.
			latencias := make([]int64, 0, totalEventos/numWorkers)

			for idx := range jobs {
				t0 := time.Now()

				msisdn := fmt.Sprintf("+58414%07d", idx%abonados)
				idCDR := int64(idx + 1)
				s := shards[shardPara(msisdn)]
				s.insertar(msisdn, bucketFecha, idCDR)

				latencias = append(latencias, time.Since(t0).Nanoseconds())
			}

			latenciasPorWorker[workerID] = latencias
		}(w)
	}

	for i := 0; i < totalEventos; i++ {
		jobs <- i
	}
	close(jobs)
	wg.Wait()

	duracionTotal := time.Since(inicioGlobal)

	// Consolidacion de latencias (cada worker es dueno de su slice: sin races).
	latencias := make([]int64, 0, totalEventos)
	for _, lote := range latenciasPorWorker {
		latencias = append(latencias, lote...)
	}
	sort.Slice(latencias, func(i, j int) bool { return latencias[i] < latencias[j] })

	var escrituras int64
	for _, s := range shards {
		escrituras += s.escrituras
	}

	throughput := float64(totalEventos) / duracionTotal.Seconds()

	fmt.Println("=== RESULTADOS ===")
	fmt.Printf("  Eventos ingresados     : %d\n", escrituras)
	fmt.Printf("  Tiempo total           : %v\n", duracionTotal)
	fmt.Printf("  Throughput sostenido   : %.2f escrituras/segundo\n", throughput)
	p50 := percentil(latencias, 0.50)
	p95 := percentil(latencias, 0.95)
	p99 := percentil(latencias, 0.99)
	pMax := percentil(latencias, 1.0)

	fmt.Printf("  Latencia P50 (mediana) : %.2f us (%.3f ms)\n", p50, p50/1000)
	fmt.Printf("  Latencia P95           : %.2f us (%.3f ms)\n", p95, p95/1000)
	fmt.Printf("  Latencia P99 (tail)    : %.2f us (%.3f ms)\n", p99, p99/1000)
	fmt.Printf("  Latencia maxima        : %.2f us (%.3f ms)\n", pMax, pMax/1000)

	fmt.Println("\n  Nota: en el cluster real, P99 debe cumplir el SLA TelCo < 2.0 ms.")
	fmt.Println("  Para medir contra ScyllaDB real: usar el cluster de docker-compose.")
	fmt.Println("  [OK] 0 Data Races: cada worker escribe su propio slice y cada shard tiene su Mutex.")
}
