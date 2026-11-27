// ============================================================================
// lab2_arquitectura_hexagonal/cmd/api/main.go
//
// Composition Root: el unico lugar donde se conocen las implementaciones
// concretas. El caso de uso recibe interfaces, nunca structs de infraestructura.
//
// Ejecucion:
//   cd lab2_arquitectura_hexagonal
//   go vet ./...
//   go run ./cmd/api/main.go
// ============================================================================

package main

import (
	"context"
	"fmt"
	"os"

	"unefa-lp2/lab2/internal/adapters"
	"unefa-lp2/lab2/internal/application"
)

func main() {
	ctx := context.Background()

	// --- Composition Root (inyeccion de dependencias) -----------------------
	repo := adapters.NuevoRepositorioMemoria()
	pasarela := adapters.NuevaPasarelaPagoSimulada(false)
	auditoria := adapters.NuevoAuditoriaConsola()
	servicio := application.NuevoServicioRecarga(repo, pasarela, auditoria)

	fallos := 0

	fmt.Println("=== AUDITORIA ARQUITECTONICA: PASARELA HEXAGONAL + RFC 7231 ===")
	fmt.Println("Dominio puro (I=0) | Puertos (DIP/ISP) | Adaptadores intercambiables")
	fmt.Println()

	// ---------------------------------------------------------------------
	// Caso A: recarga exitosa (201 Created)
	// ---------------------------------------------------------------------
	fmt.Println("[Caso A] Primera recarga valida:")
	res := servicio.EjecutarRecarga(
		ctx,
		"7c9e6679-7425-40de-944b-e07fc1f90ae7",
		"3f2504e0-4f89-41d3-9a0c-0305e82c3301",
		"+584144150522",
		1500,
	)
	imprimirResultado("A1", res)
	if res.CodigoHTTP != application.HTTPCreated {
		fallos++
	}

	// ---------------------------------------------------------------------
	// Caso B: tres reintentos con la MISMA Idempotency-Key.
	// Esperado: 200 OK en los tres, un solo cobro bancario.
	// ---------------------------------------------------------------------
	fmt.Println("\n[Caso B] Tres reintentos de red con la misma Idempotency-Key:")
	for intento := 1; intento <= 3; intento++ {
		res = servicio.EjecutarRecarga(
			ctx,
			"7c9e6679-7425-40de-944b-e07fc1f90ae7",
			"3f2504e0-4f89-41d3-9a0c-0305e82c3301",
			"+584144150522",
			1500,
		)
		imprimirResultado(fmt.Sprintf("B%d", intento), res)
		if res.CodigoHTTP != application.HTTPOK {
			fallos++
		}
	}

	if cobros := pasarela.CobrosEfectivos(); cobros != 1 {
		fmt.Printf("  [FALLO] Se esperaba 1 cobro efectivo y ocurrieron %d\n", cobros)
		fallos++
	} else {
		fmt.Println("  [OK] Un solo cobro efectivo: idempotencia garantizada (sin doble cobro).")
	}

	// ---------------------------------------------------------------------
	// Caso C: MSISDN que viola ITU-T E.164 (422 Unprocessable Entity)
	// ---------------------------------------------------------------------
	fmt.Println("\n[Caso C] MSISDN invalido (viola ITU-T E.164):")
	res = servicio.EjecutarRecarga(
		ctx,
		"8d0f7a10-1111-4c2b-9f3d-222233334444",
		"9b2f6a10-2222-4c2b-8f3d-555566667777",
		"0414-numero-invalido",
		1500,
	)
	imprimirResultado("C1", res)
	if res.CodigoHTTP != application.HTTPUnprocessableEntity {
		fallos++
	}

	// ---------------------------------------------------------------------
	// Caso D: monto cero o negativo (422 Unprocessable Entity)
	// ---------------------------------------------------------------------
	fmt.Println("\n[Caso D] Monto en centavos no positivo:")
	res = servicio.EjecutarRecarga(
		ctx,
		"8d0f7a10-1111-4c2b-9f3d-222233334445",
		"9b2f6a10-2222-4c2b-8f3d-555566667778",
		"+584144150523",
		0,
	)
	imprimirResultado("D1", res)
	if res.CodigoHTTP != application.HTTPUnprocessableEntity {
		fallos++
	}

	// ---------------------------------------------------------------------
	// Caso E: mismo ID con otra llave (409 Conflict)
	// ---------------------------------------------------------------------
	fmt.Println("\n[Caso E] Mismo ID con una Idempotency-Key distinta:")
	res = servicio.EjecutarRecarga(
		ctx,
		"7c9e6679-7425-40de-944b-e07fc1f90ae7",
		"aaaaaaaa-bbbb-4ccc-8ddd-eeeeeeeeeeee",
		"+584144150522",
		1500,
	)
	imprimirResultado("E1", res)
	if res.CodigoHTTP != application.HTTPConflict {
		fallos++
	}

	// ---------------------------------------------------------------------
	// Caso F: recarga valida en VES. El campo `currency` del contrato no se
	// ignora: la moneda viaja hasta el agregado y se preserva.
	// ---------------------------------------------------------------------
	fmt.Println("\n[Caso F] Recarga valida con moneda VES (ISO 4217):")
	res = servicio.EjecutarRecargaConMoneda(
		ctx,
		"1f0a2b3c-4d5e-4f60-8a7b-9c0d1e2f3a4b",
		"2e1b3c4d-5e6f-4a70-9b8c-0d1e2f3a4b5c",
		"+584144150524",
		2500,
		"VES",
	)
	imprimirResultado("F1", res)
	if res.CodigoHTTP != application.HTTPCreated {
		fallos++
	}
	if res.Transaccion == nil || res.Transaccion.Moneda != "VES" {
		fmt.Println("  [FALLO] La moneda enviada no se preservo en el agregado.")
		fallos++
	}

	// ---------------------------------------------------------------------
	// Caso G: contrato GET (200 existente / 404 inexistente)
	// ---------------------------------------------------------------------
	fmt.Println("\n[Caso G] Consulta GET de una transaccion existente y de una inexistente:")
	consulta := servicio.Buscar(ctx, "7c9e6679-7425-40de-944b-e07fc1f90ae7")
	imprimirResultado("G1", consulta)
	if consulta.CodigoHTTP != application.HTTPOK {
		fallos++
	}

	inexistente := servicio.Buscar(ctx, "00000000-0000-4000-8000-000000000000")
	imprimirResultado("G2", inexistente)
	if inexistente.CodigoHTTP != application.HTTPNotFound {
		fallos++
	}

	// ---------------------------------------------------------------------
	// Resumen
	// ---------------------------------------------------------------------
	fmt.Println("\n=== RESUMEN DE LA AUDITORIA ===")
	fmt.Printf("  Cobros efectivos en el banco : %d\n", pasarela.CobrosEfectivos())
	fmt.Printf("  Eventos de auditoria         : %d\n", auditoria.TotalEventos())
	fmt.Printf("  Casos fallidos               : %d\n", fallos)

	// Solo A y F deben llegar al banco: B son reintentos y C/D no son validas.
	if cobros := pasarela.CobrosEfectivos(); cobros != 2 {
		fmt.Printf("  [FALLO] Se esperaban 2 cobros reales (A y F) y hubo %d\n", cobros)
		fallos++
	}

	if fallos > 0 {
		fmt.Println("  [FALLO] Revise las invariantes del dominio y el control de idempotencia.")
		os.Exit(1)
	}

	fmt.Println("  [OK] Arquitectura hexagonal, DIP, RFC 7231 e idempotencia verificados.")
}

func imprimirResultado(etiqueta string, res application.ResultadoRecarga) {
	if res.Transaccion == nil {
		fmt.Printf("  [%s] HTTP %d | err=%v\n", etiqueta, res.CodigoHTTP, res.Err)
		return
	}

	fmt.Printf(
		"  [%s] HTTP %d | id=%s | msisdn=%s | monto=%d %s | estado=%s | err=%v\n",
		etiqueta,
		res.CodigoHTTP,
		res.Transaccion.ID,
		res.Transaccion.MSISDN,
		res.Transaccion.MontoCentavos,
		res.Transaccion.Moneda,
		res.Transaccion.Estado,
		res.Err,
	)
}
