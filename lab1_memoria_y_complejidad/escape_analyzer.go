// ============================================================================
// lab1_memoria_y_complejidad/escape_analyzer.go
//
// EJERCICIO 1 - Paso 1.2: Escape Analysis y complejidad asintotica.
//
//   CrearEnStackPorValor() Sesion5G   -> devuelve una copia por valor.
//   CrearConEscapeAlHeap() *Sesion5G  -> devuelve &s; la referencia sobrevive
//                                        al frame y el compilador mueve s al Heap.
//
// Auditoria del compilador:
//   go build -gcflags="-m" lab1_memoria_y_complejidad/escape_analyzer.go
//
// Ejecucion del benchmark (1.000 busquedas sobre N = 100.000 abonados):
//   go run lab1_memoria_y_complejidad/escape_analyzer.go
//
// Nota de metrologia: en Windows el reloj de time.Now() puede tener una
// granularidad de ~0,5 ms. Un lote de 1.000 busquedas en un mapa hash dura
// decenas de microsegundos, es decir, MENOS que un tick del reloj, y se
// reportaria como 0 us. Por eso el lote se repite hasta acumular una duracion
// medible y el resultado se normaliza por busqueda (us/op). El numero de
// pasadas se imprime para que la medicion sea auditable.
// ============================================================================

package main

import (
	"fmt"
	"math/rand"
	"time"
)

// Sesion5G es el registro de telemetria de una sesion de datos 5G.
// No contiene punteros internos: eso mejora la localidad de cache.
type Sesion5G struct {
	ID         uint64
	MSISDN     uint64
	LatenciaMs uint32
	ConsumoKb  uint64
	Activa     bool
	Celda5GID  uint32
}

// CrearEnStackPorValor construye la sesion y la retorna POR VALOR.
// Al devolverse una copia, ninguna referencia sobrevive al frame: el
// compilador puede mantener la variable en el Stack (no escapa).
func CrearEnStackPorValor() Sesion5G {
	s := Sesion5G{
		ID:         1001,
		MSISDN:     584141234567,
		LatenciaMs: 12,
		ConsumoKb:  1024,
		Activa:     true,
		Celda5GID:  4401,
	}
	return s
}

// CrearConEscapeAlHeap retorna el puntero a una variable local.
// En C esto seria un dangling pointer; en Go el Escape Analysis demuestra que
// la referencia escapa del frame y mueve s al Heap ("moved to heap: s").
func CrearConEscapeAlHeap() *Sesion5G {
	s := Sesion5G{
		ID:         2002,
		MSISDN:     584149876543,
		LatenciaMs: 9,
		ConsumoKb:  2048,
		Activa:     true,
		Celda5GID:  4401,
	}
	return &s
}

const (
	totalAbonados  = 100_000 // N del lote
	totalBusquedas = 1_000   // elementos a buscar por pasada
	semillaLote    = 2026    // reproducibilidad del benchmark

	// Duracion minima que debe acumular cada metodo para que la medicion
	// supere la granularidad del reloj del sistema operativo.
	duracionMinima = 5 * time.Millisecond

	// Tope de seguridad para no caer en un bucle infinito si el reloj
	// devolviera siempre cero.
	maxPasadas = 100_000
)

// busquedaLineal recorre el slice hasta encontrar el ID.
// Tiempo: O(n) en el peor caso (elemento ausente o en la ultima posicion).
// Espacio auxiliar: O(1).
func busquedaLineal(lote []Sesion5G, objetivo uint64) (Sesion5G, bool) {
	for i := 0; i < len(lote); i++ {
		if lote[i].ID == objetivo {
			return lote[i], true
		}
	}
	return Sesion5G{}, false
}

// granularidadReloj devuelve el primer delta no nulo entre dos lecturas
// consecutivas de time.Now(), es decir, el tamano del tick observable del
// reloj. Sirve para documentar el error de medida.
//
// No basta con leer un numero fijo de veces: si todas las lecturas caben
// dentro del mismo tick, todos los deltas son cero. Por eso se itera hasta
// observar el primer avance, con un tope para no bloquear la ejecucion.
func granularidadReloj() time.Duration {
	const maxLecturas = 2_000_000

	previa := time.Now()
	for i := 0; i < maxLecturas; i++ {
		actual := time.Now()
		if delta := actual.Sub(previa); delta > 0 {
			return delta
		}
		previa = actual
	}
	return 0
}

// medirLineal ejecuta el lote de busquedas lineales las veces necesarias
// hasta acumular duracionMinima. Devuelve el tiempo total, las pasadas
// realizadas y el checksum de UNA pasada (checksum/pasadas).
func medirLineal(lote []Sesion5G, objetivos []uint64) (time.Duration, int, uint64) {
	var acumulado time.Duration
	var checksum uint64
	pasadas := 0

	for acumulado < duracionMinima && pasadas < maxPasadas {
		inicio := time.Now()
		for _, objetivo := range objetivos {
			if s, ok := busquedaLineal(lote, objetivo); ok {
				checksum += s.ID
			}
		}
		acumulado += time.Since(inicio)
		pasadas++
	}
	return acumulado, pasadas, checksum
}

// medirHash hace lo mismo con el indice map[uint64]Sesion5G.
func medirHash(indice map[uint64]Sesion5G, objetivos []uint64) (time.Duration, int, uint64) {
	var acumulado time.Duration
	var checksum uint64
	pasadas := 0

	for acumulado < duracionMinima && pasadas < maxPasadas {
		inicio := time.Now()
		for _, objetivo := range objetivos {
			if s, ok := indice[objetivo]; ok {
				checksum += s.ID
			}
		}
		acumulado += time.Since(inicio)
		pasadas++
	}
	return acumulado, pasadas, checksum
}

func main() {
	fmt.Println("=== 1. ESCAPE ANALYSIS: STACK vs HEAP EN GO ===")

	enStack := CrearEnStackPorValor()
	enHeap := CrearConEscapeAlHeap()

	fmt.Printf("  CrearEnStackPorValor -> valor    : ID=%d MSISDN=%d Activa=%t\n",
		enStack.ID, enStack.MSISDN, enStack.Activa)
	fmt.Printf("  CrearConEscapeAlHeap -> puntero  : ID=%d MSISDN=%d Activa=%t\n",
		enHeap.ID, enHeap.MSISDN, enHeap.Activa)

	// ------------------------------------------------------------------
	// 2. Lote de 100.000 abonados y su indice hash
	// ------------------------------------------------------------------
	rng := rand.New(rand.NewSource(semillaLote))

	lote := make([]Sesion5G, totalAbonados)
	indiceHash := make(map[uint64]Sesion5G, totalAbonados)

	for i := 0; i < totalAbonados; i++ {
		s := Sesion5G{
			ID:         uint64(i + 1),
			MSISDN:     uint64(584140000000 + i),
			LatenciaMs: uint32(8 + rng.Intn(60)),
			ConsumoKb:  uint64(rng.Intn(50_000)),
			Activa:     rng.Intn(100) < 90,
			Celda5GID:  uint32(4400 + rng.Intn(100)),
		}
		lote[i] = s
		indiceHash[s.ID] = s
	}

	// 1.000 objetivos; el ultimo elemento fuerza el peor caso lineal.
	objetivos := make([]uint64, 0, totalBusquedas)
	for i := 0; i < totalBusquedas-1; i++ {
		objetivos = append(objetivos, uint64(1+rng.Intn(totalAbonados)))
	}
	objetivos = append(objetivos, uint64(totalAbonados))

	// ------------------------------------------------------------------
	// 3. Calibracion del reloj
	// ------------------------------------------------------------------
	granularidad := granularidadReloj()
	fmt.Printf("\n=== 2. CALIBRACION DEL RELOJ (time.Now) ===\n")
	if granularidad > 0 {
		fmt.Printf("  Granularidad medida       : %d ns (%.3f ms)\n",
			granularidad.Nanoseconds(),
			float64(granularidad.Nanoseconds())/1_000_000.0)
	} else {
		fmt.Println("  Granularidad medida       : no observable en 2.000.000 de lecturas")
	}
	fmt.Println("  Si un lote de 1.000 busquedas dura menos que un tick, se repite")
	fmt.Println("  hasta acumular 5 ms y se normaliza por busqueda (us/op).")

	// Calentamiento: evita medir la primera pasada con cache fria.
	_, _, _ = medirLineal(lote, objetivos)
	_, _, _ = medirHash(indiceHash, objetivos)

	// ------------------------------------------------------------------
	// 4. Medicion: busqueda lineal O(n)
	// ------------------------------------------------------------------
	tiempoLineal, pasadasLineal, checksumLineal := medirLineal(lote, objetivos)

	// ------------------------------------------------------------------
	// 5. Medicion: busqueda en mapa hash O(1) promedio
	// ------------------------------------------------------------------
	tiempoHash, pasadasHash, checksumHash := medirHash(indiceHash, objetivos)

	// ------------------------------------------------------------------
	// 6. Reporte normalizado en microsegundos
	// ------------------------------------------------------------------
	usLineal := float64(tiempoLineal.Nanoseconds()) / 1_000.0
	usHash := float64(tiempoHash.Nanoseconds()) / 1_000.0
	opsLineal := float64(pasadasLineal * totalBusquedas)
	opsHash := float64(pasadasHash * totalBusquedas)

	fmt.Println("\n=== 3. BENCHMARK BIG-O: LINEAL O(n) vs MAPA HASH O(1) ===")
	fmt.Printf("  Abonados en el lote       : %d\n", totalAbonados)
	fmt.Printf("  Busquedas por pasada      : %d\n", totalBusquedas)

	fmt.Printf("\n  Busqueda lineal O(n):\n")
	fmt.Printf("    pasadas medidas         : %d\n", pasadasLineal)
	fmt.Printf("    tiempo medido           : %.3f us\n", usLineal)
	fmt.Printf("    tiempo por busqueda     : %.3f us/op\n", usLineal/opsLineal)

	fmt.Printf("\n  Busqueda hash O(1):\n")
	fmt.Printf("    pasadas medidas         : %d\n", pasadasHash)
	fmt.Printf("    tiempo medido           : %.3f us\n", usHash)
	fmt.Printf("    tiempo por busqueda     : %.3f us/op\n", usHash/opsHash)

	if usHash > 0 {
		fmt.Printf("\n  Factor de mejora          : %.1fx\n", (usLineal/opsLineal)/(usHash/opsHash))
	} else {
		fmt.Println("\n  [AVISO] El tiempo del mapa siguio por debajo del reloj.")
	}

	if checksumLineal/uint64(pasadasLineal) == checksumHash/uint64(pasadasHash) {
		fmt.Printf("  Checksum de verificacion  : %d (ambos metodos coinciden)\n",
			checksumLineal/uint64(pasadasLineal))
	} else {
		fmt.Printf("  ERROR: checksums distintos (%d != %d)\n",
			checksumLineal/uint64(pasadasLineal), checksumHash/uint64(pasadasHash))
	}

	fmt.Println("  [OK] La busqueda lineal crece O(n); el mapa hash es O(1) promedio.")
}
