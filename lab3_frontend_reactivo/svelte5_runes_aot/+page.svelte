<!--
  ============================================================================
  lab3_frontend_reactivo/svelte5_runes_aot/+page.svelte

  EJERCICIO 3 - Paso 3.2: el MISMO panel de telemetria con Svelte 5 (Runes).

  Sin Virtual DOM: el compilador AOT traduce cada $state a un signal y cada
  bloque del template a una instruccion que escribe directamente en el nodo
  DOM afectado. No hay arbol de elementos intermedio ni diffing.

    $state     -> signal de grano fino (proxies para objetos y arreglos).
    $derived.by-> nodo del DAG reactivo; se recalcula solo si cambia su
                  dependencia (los agregados de la ventana).
    $derived   -> expresion derivada simple (la lista invertida de la tabla).
    $effect    -> se usa solo si hay un recurso externo que limpiar; este
                  componente no abre intervalos ni suscripciones.

  Ubicacion sugerida en SvelteKit:
    src/routes/telemetry/+page.svelte
  ============================================================================
-->
<script lang="ts">
  /** Muestra de telemetria de una radiobase 5G. */
  interface CellTelemetryDTO {
    cellId: string;
    latencyMs: number;
    packetLossPct: number;
    throughputMbps: number;
  }

  /** Umbral de estado critico exigido por la guia: latencyMs > 50. */
  const UMBRAL_CRITICO_MS = 50;

  /** Tamano maximo de la ventana deslizante de paquetes. */
  const VENTANA_MAXIMA = 200;

  /** Paquetes nuevos que inyecta cada pulsacion del boton. */
  const TAMANO_RAFAGA = 20;

  const CELDAS: readonly string[] = [
    "gNB-0441",
    "gNB-0442",
    "gNB-0443",
    "gNB-0444",
    "gNB-0445",
    "gNB-0446",
    "gNB-0447",
    "gNB-0448",
  ];

  // Ventana deslizante como signal. Asignar un arreglo nuevo dispara solo los
  // efectos que dependen de `packets`; el resto del template no se toca.
  let packets = $state<CellTelemetryDTO[]>([
    { cellId: "gNB-0441", latencyMs: 18, packetLossPct: 0.12, throughputMbps: 84.5 },
    { cellId: "gNB-0442", latencyMs: 27, packetLossPct: 0.35, throughputMbps: 76.2 },
    { cellId: "gNB-0443", latencyMs: 63, packetLossPct: 1.8, throughputMbps: 41.7 },
    { cellId: "gNB-0444", latencyMs: 12, packetLossPct: 0.05, throughputMbps: 96.4 },
    { cellId: "gNB-0445", latencyMs: 74, packetLossPct: 2.4, throughputMbps: 33.9 },
    { cellId: "gNB-0446", latencyMs: 31, packetLossPct: 0.6, throughputMbps: 68.1 },
    { cellId: "gNB-0447", latencyMs: 22, packetLossPct: 0.2, throughputMbps: 88.0 },
    { cellId: "gNB-0448", latencyMs: 55, packetLossPct: 1.1, throughputMbps: 52.3 },
  ]);

  let rafagas = $state(0);
  let tiempoCalculoMs = $state(0);
  let tiempoCuadroMs = $state(0);

  // Agregados de la ventana. $derived.by agrupa varias dependencias en un solo
  // nodo del DAG: mientras `packets` no cambie, no se recalcula nada.
  let metricas = $derived.by(() => {
    const total = packets.length;
    const sumaLatencia = packets.reduce((acumulado, paquete) => acumulado + paquete.latencyMs, 0);
    const latenciaPromedio = total === 0 ? 0 : sumaLatencia / total;

    // Cada radiobase cuenta UNA vez, con su muestra mas reciente.
    const ultimaLatenciaPorCelda = new Map<string, number>();
    for (const paquete of packets) {
      ultimaLatenciaPorCelda.set(paquete.cellId, paquete.latencyMs);
    }

    let celulasCriticas = 0;
    for (const latencia of ultimaLatenciaPorCelda.values()) {
      if (latencia > UMBRAL_CRITICO_MS) {
        celulasCriticas += 1;
      }
    }

    return {
      latenciaPromedio: Number(latenciaPromedio.toFixed(2)),
      celulasCriticas,
      celdasDistintas: ultimaLatenciaPorCelda.size,
    };
  });

  // Lista para la tabla: lo mas reciente arriba.
  let filas = $derived([...packets].reverse());

  function crearRafaga(cantidad: number): CellTelemetryDTO[] {
    const nuevos: CellTelemetryDTO[] = [];

    for (let i = 0; i < cantidad; i += 1) {
      nuevos.push({
        cellId: CELDAS[Math.floor(Math.random() * CELDAS.length)],
        latencyMs: Math.round(5 + Math.random() * 115),
        packetLossPct: Number((Math.random() * 5).toFixed(2)),
        throughputMbps: Number((5 + Math.random() * 115).toFixed(1)),
      });
    }

    return nuevos;
  }

  function inyectarRafaga(): void {
    // performance.now() es monotonico y sub-milisegundo.
    const t0 = performance.now();

    // Ventana deslizante FIFO: se agregan TAMANO_RAFAGA paquetes y se
    // descartan los mas antiguos. Una sola asignacion al signal.
    packets = [...packets, ...crearRafaga(TAMANO_RAFAGA)].slice(-VENTANA_MAXIMA);

    tiempoCalculoMs = Number((performance.now() - t0).toFixed(3));
    rafagas += 1;

    // El DOM ya se actualizo de forma sincrona al final del evento; este
    // callback corre tras el paint y mide el coste percibido del cuadro.
    requestAnimationFrame(() => {
      tiempoCuadroMs = Number((performance.now() - t0).toFixed(2));
    });
  }

  function escala(latencyMs: number): string {
    return `scaleX(${Math.min(latencyMs / 120, 1)})`;
  }
</script>

<svelte:head>
  <title>Telemetria NOC 5G — Svelte 5 Runes</title>
</svelte:head>

<section aria-labelledby="noc-heading-svelte" class="tm-panel">
  <header class="tm-cabecera">
    <h2 id="noc-heading-svelte">Telemetria NOC 5G — Svelte 5 (Runes AOT)</h2>

    <p class="tm-metricas" aria-live="polite">
      Latencia promedio: <strong>{metricas.latenciaPromedio} ms</strong>
      {" | "}Celdas criticas (&gt; {UMBRAL_CRITICO_MS} ms):{" "}
      <strong class={metricas.celulasCriticas > 0 ? "tm-alerta" : ""}>
        {metricas.celulasCriticas}
      </strong>
      {" | "}Ventana: <strong>{packets.length}</strong> paquetes de
      {metricas.celdasDistintas} celdas
    </p>

    <p class="tm-tiempos" aria-live="polite">
      Rafagas inyectadas: <strong>{rafagas}</strong>
      {" | "}Calculo del lote: <strong>{tiempoCalculoMs} ms</strong>
      {" | "}Hasta el cuadro: <strong>{tiempoCuadroMs} ms</strong>
    </p>

    <button type="button" onclick={inyectarRafaga} class="tm-boton">
      Inyectar rafaga de telemetria
    </button>
  </header>

  <table class="tm-tabla">
    <caption>
      Ventana deslizante: ultimos {packets.length} paquetes (maximo {VENTANA_MAXIMA})
    </caption>
    <thead>
      <tr>
        <th scope="col">Radiobase</th>
        <th scope="col">Latencia E2E</th>
        <th scope="col">Perdida</th>
        <th scope="col">Throughput</th>
      </tr>
    </thead>
    <tbody>
      {#each filas as paquete, indice (paquete.cellId + "-" + indice)}
        <tr class={paquete.latencyMs > UMBRAL_CRITICO_MS ? "tm-critica" : ""}>
          <td>{paquete.cellId}</td>
          <td>
            <!-- El compilador conoce este nodo: la mutacion del signal escribe
                 directamente sobre el, sin diffing ni VDOM. -->
            <span class="tm-barra" aria-hidden="true">
              <span style:transform={escala(paquete.latencyMs)}></span>
            </span>
            <span class={paquete.latencyMs > UMBRAL_CRITICO_MS ? "tm-alerta" : "tm-ok"}>
              {paquete.latencyMs} ms
            </span>
          </td>
          <td>{paquete.packetLossPct.toFixed(2)} %</td>
          <td>{paquete.throughputMbps.toFixed(1)} Mbps</td>
        </tr>
      {/each}
    </tbody>
  </table>

  {#if packets.length === 0}
    <p class="tm-vacia">La ventana esta vacia.</p>
  {/if}
</section>

<style>
  /* CSS con alcance de componente: Svelte lo compila a selectores con hash. */
  .tm-panel {
    font-family: system-ui, -apple-system, "Segoe UI", sans-serif;
    color: #0f172a;
    padding: 1.5rem;
  }

  .tm-cabecera {
    display: flex;
    flex-direction: column;
    gap: 0.5rem;
    margin-bottom: 1rem;
  }

  .tm-cabecera h2 {
    margin: 0;
    font-size: 1.15rem;
  }

  .tm-metricas,
  .tm-tiempos {
    margin: 0;
    background: #e0f2fe;
    border: 1px solid #7dd3fc;
    border-radius: 0.5rem;
    padding: 0.5rem 0.75rem;
    font-variant-numeric: tabular-nums;
  }

  .tm-tiempos {
    background: #f1f5f9;
    border-color: #cbd5e1;
  }

  .tm-boton {
    align-self: flex-start;
    background: #1d4ed8;
    color: #ffffff;
    border: 0;
    border-radius: 0.5rem;
    padding: 0.6rem 1rem;
    font-weight: 600;
    cursor: pointer;
  }

  .tm-boton:hover {
    background: #1e40af;
  }

  .tm-boton:focus-visible {
    outline: 3px solid #93c5fd;
    outline-offset: 2px;
  }

  .tm-tabla {
    width: 100%;
    border-collapse: collapse;
    font-size: 0.9rem;
  }

  .tm-tabla caption {
    text-align: left;
    padding-bottom: 0.5rem;
    color: #475569;
  }

  .tm-tabla th,
  .tm-tabla td {
    text-align: left;
    padding: 0.4rem 0.5rem;
    border-bottom: 1px solid #e2e8f0;
    font-variant-numeric: tabular-nums;
  }

  .tm-tabla thead th {
    background: #f8fafc;
    font-size: 0.8rem;
    text-transform: uppercase;
    letter-spacing: 0.04em;
    color: #475569;
  }

  .tm-critica {
    background: #fef2f2;
  }

  .tm-ok {
    color: #047857;
    font-weight: 600;
  }

  .tm-alerta {
    color: #b91c1c;
    font-weight: 700;
  }

  .tm-barra {
    display: inline-block;
    width: 90px;
    height: 6px;
    margin-right: 0.5rem;
    background: #e2e8f0;
    border-radius: 3px;
    overflow: hidden;
    vertical-align: middle;
  }

  .tm-barra > span {
    display: block;
    width: 100%;
    height: 100%;
    background: #2b6cb0;
    transform-origin: left center;
    will-change: transform; /* Capa promovida a GPU: 0 Layout / 0 Paint */
  }

  .tm-vacia {
    color: #475569;
  }
</style>
