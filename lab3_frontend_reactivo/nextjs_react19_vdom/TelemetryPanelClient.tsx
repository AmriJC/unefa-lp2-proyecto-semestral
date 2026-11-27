// ============================================================================
// lab3_frontend_reactivo/nextjs_react19_vdom/TelemetryPanelClient.tsx
//
// EJERCICIO 3 - Paso 3.1: Panel de telemetria 5G con React 19 / Next.js 15.
//
// "use client" declara la Frontera de Serializacion: este componente se ejecuta
// en el navegador y todo lo que cruce desde un Server Component debe ser un DTO
// plano y serializable (nada de funciones, clases ni instancias de Date).
//
// Modelo de actualizacion: Virtual DOM Fiber.
//   - `packets` es una VENTANA DESLIZANTE: cada rafaga agrega paquetes y los
//     mas antiguos se descartan (FIFO, maximo VENTANA_MAXIMA).
//   - `useMemo` memoriza los agregados (latencia promedio y celdas criticas)
//     para no recalcularlos en renders que no cambian la ventana.
//   - El commit sigue siendo O(N) en el subarbol: useMemo memoriza el CALCULO,
//     no la reconciliacion de Fiber.
//
// Ubicacion sugerida en una app Next.js real:
//   app/telemetry/TelemetryPanelClient.tsx
// ============================================================================

"use client";

import { useMemo, useState } from "react";

/** Muestra de telemetria de una radiobase 5G. DTO plano y serializable. */
export interface CellTelemetryDTO {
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

/** Catalogo de radiobases del panel. */
const CELDAS = [
  "gNB-0441",
  "gNB-0442",
  "gNB-0443",
  "gNB-0444",
  "gNB-0445",
  "gNB-0446",
  "gNB-0447",
  "gNB-0448",
] as const;

/** Instantanea inicial: permite renderizar el panel sin backend. */
const SEMILLA: readonly CellTelemetryDTO[] = [
  { cellId: "gNB-0441", latencyMs: 18, packetLossPct: 0.12, throughputMbps: 84.5 },
  { cellId: "gNB-0442", latencyMs: 27, packetLossPct: 0.35, throughputMbps: 76.2 },
  { cellId: "gNB-0443", latencyMs: 63, packetLossPct: 1.8, throughputMbps: 41.7 },
  { cellId: "gNB-0444", latencyMs: 12, packetLossPct: 0.05, throughputMbps: 96.4 },
  { cellId: "gNB-0445", latencyMs: 74, packetLossPct: 2.4, throughputMbps: 33.9 },
  { cellId: "gNB-0446", latencyMs: 31, packetLossPct: 0.6, throughputMbps: 68.1 },
  { cellId: "gNB-0447", latencyMs: 22, packetLossPct: 0.2, throughputMbps: 88.0 },
  { cellId: "gNB-0448", latencyMs: 55, packetLossPct: 1.1, throughputMbps: 52.3 },
];

/**
 * Genera `cantidad` paquetes nuevos. Se usa Math.random porque el objetivo del
 * laboratorio es medir el coste de actualizacion, no la fuente de datos.
 */
function crearRafaga(cantidad: number): CellTelemetryDTO[] {
  const nuevos: CellTelemetryDTO[] = [];

  for (let i = 0; i < cantidad; i += 1) {
    const indice = Math.floor(Math.random() * CELDAS.length);
    nuevos.push({
      cellId: CELDAS[indice],
      latencyMs: Math.round(5 + Math.random() * 115),
      packetLossPct: Number((Math.random() * 5).toFixed(2)),
      throughputMbps: Number((5 + Math.random() * 115).toFixed(1)),
    });
  }

  return nuevos;
}

interface TelemetryPanelProps {
  /** Instantanea enviada por el Server Component. Opcional para uso autonomo. */
  initialSnapshot?: readonly CellTelemetryDTO[];
}

export default function TelemetryPanelClient({
  initialSnapshot = SEMILLA,
}: TelemetryPanelProps) {
  // Ventana deslizante de paquetes. El inicializador perezoso copia la
  // instantanea para no mutar el arreglo recibido por props.
  const [packets, setPackets] = useState<CellTelemetryDTO[]>(() => [...initialSnapshot]);

  const [rafagas, setRafagas] = useState(0);
  const [tiempoCalculoMs, setTiempoCalculoMs] = useState(0);
  const [tiempoCuadroMs, setTiempoCuadroMs] = useState(0);

  // Agregados memorizados: solo se recalculan si cambia la ventana.
  // Complejidad O(N) con N = paquetes en ventana (maximo 200).
  const metricas = useMemo(() => {
    const total = packets.length;
    const sumaLatencia = packets.reduce((acumulado, paquete) => acumulado + paquete.latencyMs, 0);
    const latenciaPromedio = total === 0 ? 0 : sumaLatencia / total;

    // "Celdas en estado critico": se cuenta cada radiobase UNA vez, usando su
    // muestra mas reciente dentro de la ventana. Contar paquetes inflaria el
    // indicador, porque una misma celda aparece muchas veces en la ventana.
    const ultimaLatenciaPorCelda = new Map<string, number>();
    for (const paquete of packets) {
      ultimaLatenciaPorCelda.set(paquete.cellId, paquete.latencyMs);
    }

    let celulasCriticas = 0;
    ultimaLatenciaPorCelda.forEach((latencia) => {
      if (latencia > UMBRAL_CRITICO_MS) {
        celulasCriticas += 1;
      }
    });

    return {
      latenciaPromedio: Number(latenciaPromedio.toFixed(2)),
      celulasCriticas,
      celdasDistintas: ultimaLatenciaPorCelda.size,
    };
  }, [packets]);

  // La tabla muestra lo mas reciente arriba. Se memoriza para no invertir el
  // arreglo en cada render ajeno a la ventana.
  const filas = useMemo(() => [...packets].reverse(), [packets]);

  const inyectarRafaga = (): void => {
    // performance.now() es monotonico y de resolucion sub-milisegundo: sirve
    // para medir trabajo de JS, no para leer la hora del sistema.
    const t0 = performance.now();

    const nuevos = crearRafaga(TAMANO_RAFAGA);
    setPackets((anteriores) => [...anteriores, ...nuevos].slice(-VENTANA_MAXIMA));

    const t1 = performance.now();
    setRafagas((n) => n + 1);
    setTiempoCalculoMs(Number((t1 - t0).toFixed(3)));

    // React 19 procesa el setState de un evento discreto antes del siguiente
    // cuadro; el callback de requestAnimationFrame corre tras el commit y el
    // paint, por lo que mide el coste percibido (calculo + reconciliacion).
    requestAnimationFrame(() => {
      setTiempoCuadroMs(Number((performance.now() - t0).toFixed(2)));
    });
  };

  return (
    <section aria-labelledby="noc-heading" className="tm-panel">
      <style>{ESTILOS}</style>

      <header className="tm-cabecera">
        <h2 id="noc-heading">Telemetria NOC 5G — React 19 (Virtual DOM Fiber)</h2>

        <p className="tm-metricas" aria-live="polite">
          Latencia promedio: <strong>{metricas.latenciaPromedio} ms</strong>
          {" | "}Celdas criticas (&gt; {UMBRAL_CRITICO_MS} ms):{" "}
          <strong className={metricas.celulasCriticas > 0 ? "tm-alerta" : ""}>
            {metricas.celulasCriticas}
          </strong>
          {" | "}Ventana: <strong>{packets.length}</strong> paquetes de{" "}
          {metricas.celdasDistintas} celdas
        </p>

        <p className="tm-tiempos" aria-live="polite">
          Rafagas inyectadas: <strong>{rafagas}</strong>
          {" | "}Calculo del lote: <strong>{tiempoCalculoMs} ms</strong>
          {" | "}Hasta el cuadro: <strong>{tiempoCuadroMs} ms</strong>
        </p>

        <button type="button" onClick={inyectarRafaga} className="tm-boton">
          Inyectar rafaga de telemetria
        </button>
      </header>

      <table className="tm-tabla">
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
          {filas.map((paquete, indice) => {
            const critica = paquete.latencyMs > UMBRAL_CRITICO_MS;
            const escala = Math.min(paquete.latencyMs / 120, 1);

            return (
              <tr key={`${paquete.cellId}-${indice}`} className={critica ? "tm-critica" : ""}>
                <td>{paquete.cellId}</td>
                <td>
                  {/* transform: scaleX() se resuelve en el compositor GPU:
                      0 Layout y 0 Paint por actualizacion. */}
                  <span className="tm-barra" aria-hidden="true">
                    <span style={{ transform: `scaleX(${escala})` }} />
                  </span>
                  <span className={critica ? "tm-alerta" : "tm-ok"}>{paquete.latencyMs} ms</span>
                </td>
                <td>{paquete.packetLossPct.toFixed(2)} %</td>
                <td>{paquete.throughputMbps.toFixed(1)} Mbps</td>
              </tr>
            );
          })}
        </tbody>
      </table>

      {packets.length === 0 && <p className="tm-vacia">La ventana esta vacia.</p>}
    </section>
  );
}

// CSS embebido para que el artefacto sea un unico archivo autocontenido.
// Prefijo "tm-" para no colisionar con estilos globales de la aplicacion.
const ESTILOS = `
.tm-panel { font-family: system-ui, -apple-system, "Segoe UI", sans-serif; color: #0f172a; padding: 1.5rem; }
.tm-cabecera { display: flex; flex-direction: column; gap: .5rem; margin-bottom: 1rem; }
.tm-cabecera h2 { margin: 0; font-size: 1.15rem; }
.tm-metricas, .tm-tiempos { margin: 0; background: #e0f2fe; border: 1px solid #7dd3fc; border-radius: .5rem; padding: .5rem .75rem; font-variant-numeric: tabular-nums; }
.tm-tiempos { background: #f1f5f9; border-color: #cbd5e1; }
.tm-boton { align-self: flex-start; background: #1d4ed8; color: #fff; border: 0; border-radius: .5rem; padding: .6rem 1rem; font-weight: 600; cursor: pointer; }
.tm-boton:hover { background: #1e40af; }
.tm-boton:focus-visible { outline: 3px solid #93c5fd; outline-offset: 2px; }
.tm-tabla { width: 100%; border-collapse: collapse; font-size: .9rem; }
.tm-tabla caption { text-align: left; padding-bottom: .5rem; color: #475569; }
.tm-tabla th, .tm-tabla td { text-align: left; padding: .4rem .5rem; border-bottom: 1px solid #e2e8f0; font-variant-numeric: tabular-nums; }
.tm-tabla thead th { background: #f8fafc; font-size: .8rem; text-transform: uppercase; letter-spacing: .04em; color: #475569; }
.tm-critica { background: #fef2f2; }
.tm-ok { color: #047857; font-weight: 600; }
.tm-alerta { color: #b91c1c; font-weight: 700; }
.tm-barra { display: inline-block; width: 90px; height: 6px; margin-right: .5rem; background: #e2e8f0; border-radius: 3px; overflow: hidden; vertical-align: middle; }
.tm-barra > span { display: block; width: 100%; height: 100%; background: #2b6cb0; transform-origin: left center; will-change: transform; }
.tm-vacia { color: #475569; }
`;
