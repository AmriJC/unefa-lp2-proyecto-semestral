# Comparativa de Web Vitals — React 19 (Virtual DOM) vs. Svelte 5 (Runes AOT)

**Laboratorio 3 — Panel de telemetría 5G en tiempo real**
**Lenguaje de Programación II · 05S-2629-D1 · 1.er corte**

Mismo panel, mismo DTO (`cellId`, `latencyMs`, `packetLossPct`, `throughputMbps`), misma
ventana deslizante de 200 paquetes y misma ráfaga de 20 paquetes por pulsación. Cambia
únicamente el modelo reactivo: **Virtual DOM con diffing** frente a **signals compilados
AOT**.

> **Alcance de este documento.** El presupuesto de cuadro y las complejidades son
> cálculos exactos. Los valores de bundle, hidratación e INP son **órdenes de magnitud
> esperados**, NO mediciones de este repositorio: hay que confirmarlos en el LAB 04 con
> el protocolo del §6 y sustituir la columna "Medición". Presentar una cifra inventada
> como medida es un error grave en la defensa.

---

## 1. Presupuesto de cuadro (Frame Budget)

La pantalla se refresca a una frecuencia fija. El tiempo disponible para producir cada
cuadro es el inverso de esa frecuencia:

```text
60 Hz  ->  T_frame = 1000 ms / 60  = 16,666... ms  ≈ 16,67 ms
120 Hz ->  T_frame = 1000 ms / 120 =  8,333... ms  ≈  8,33 ms
```

Ese presupuesto **no es solo para JavaScript**. El navegador debe encadenar varias fases
en el hilo principal y, si una sola se pasa del total, el cuadro se descarta (*jank*):

```text
T_JS + T_Style + T_Layout + T_Paint + T_Composite ≤ T_frame
```

Ejemplo de reparto realista a 60 Hz (§6 explica cómo medir cada casilla):

| Fase | Presupuesto objetivo | Qué la dispara |
|---|---:|---|
| JavaScript (evento + React/Svelte + `useMemo`) | ≤ 8,0 ms | Cálculo del lote, reconciliación o escritura de signals |
| Recalculo de estilo | ≤ 2,0 ms | Cambios de clase o de variables CSS |
| Layout (reflow) | ≤ 2,0 ms | Cambios de `width`, `height`, `top`, `left`, fuentes |
| Paint | ≤ 2,0 ms | Sombras, gradientes, texto repintado |
| Composite | ≤ 1,0 ms | Capas promovidas a GPU |
| **Total** | **≤ 15,0 ms** | Queda ~1,67 ms de holgura para GC y eventos del sistema |

A 120 Hz el mismo trabajo debe caber en **8,33 ms**: la holgura desaparece y decisiones
como `transform: scaleX()` (fase de composición) dejan de ser un detalle estético para
convertirse en un requisito de arquitectura.

### 1.1 Cuántas actualizaciones caben

```text
A 60 Hz, si cada actualización consumiera un cuadro completo: 60 actualizaciones/s
A 20 Hz (ráfaga cada 50 ms): cada actualización dispone de 50 ms = 3 cuadros de 16,67 ms
```

Por eso una ráfaga de 20 Hz es exigente pero viable; el problema aparece cuando el
trabajo por actualización crece con el número de nodos (O(N)) en lugar de con el número
de datos realmente modificados.

### 1.2 Tarea larga (*long task*)

El navegador considera **tarea larga** cualquier bloqueo del hilo principal superior a
**50 ms**. Una tarea larga retrasa la respuesta a la interacción y es la causa más
frecuente de un INP alto: el usuario pulsa el botón y el manejador no puede ejecutarse
hasta que la tarea anterior termina.

---

## 2. Complejidad de actualización: O(N) diffing vs. O(1) signals

### 2.1 React 19 — Virtual DOM Fiber

Al llamar `setPackets`, React:

1. Ejecuta de nuevo el componente y construye un árbol de elementos (objetos JS).
2. **Reconcilia** (`reconcileChildren`) el árbol nuevo contra el `current` de Fiber,
   comparando tipo y `key` nodo por nodo.
3. Aplica los cambios en la fase de *commit* y agenda efectos.

El coste de la reconciliación es proporcional al número de nodos del subárbol afectado:

```text
T_diff ≈ c · N        con N = nodos del subárbol re-renderizado
```

`useMemo` evita repetir **el cálculo de los agregados**, pero **no** evita ni el
re-render del componente ni la reconciliación. Con 200 paquetes en la ventana y 4 celdas
por fila, N ≈ 800 nodos por actualización.

### 2.2 Svelte 5 — Signals y DAG reactivo

El compilador AOT transforma cada `$state` en un signal con una lista de dependientes.
Al escribir el signal:

1. Se marca como *dirty* cada nodo dependiente (coste O(1) por signal escrito).
2. Se agenda un *flush* que ejecuta solo los efectos afectados.
3. Cada efecto conoce la instrucción exacta que debe ejecutar (`text_content`,
   `set_attribute`, `style.setProperty`) sobre un nodo DOM concreto.

```text
T_update ≈ O(1) por signal escrito  +  O(d) por nodos DOM dependientes
```

Si se mutan `m` celdas de un panel de N, el coste es `O(m)`, no `O(N)`: no hay árbol
intermedio que comparar. Esa es la razón por la que se habla de **O(1) por señal** y no
de "O(1) para toda la aplicación".

| Aspecto | React 19 (Fiber) | Svelte 5 (Runes) |
|---|---|---|
| Unidad reactiva | Componente + hook | Signal compilado |
| Trabajo por actualización | Diffing del subárbol + commit | Escritura directa al nodo |
| Complejidad | `O(N)` sobre nodos del subárbol | `O(1)` por signal, `O(m)` por mutaciones |
| Memoria | Dos árboles Fiber (`current` + `workInProgress`) | DOM + signals |
| Recálculo de derivados | `useMemo` con comparación de dependencias | `$derived` con grafo de dependencias |
| Depuración | DevTools + React DevTools (árbol virtual) | DevTools del navegador (DOM real) |

### 2.3 Ejemplo numérico

Con 200 paquetes y 4 celdas por fila:

| Modelo | Operaciones dominantes por ráfaga | Orden |
|---|---:|---|
| React 19 | ~800 comparaciones de reconciliación + commit de nodos cambiados | `O(N)` |
| Svelte 5 | 20 paquetes nuevos → ~80 escrituras de nodo + 1 recálculo derivado | `O(m)` |

La diferencia no está en "React es lento": está en que React paga un coste proporcional
al **tamaño del árbol** y Svelte, al **número de datos modificados**.

---

## 3. Bundle JS

Lo que se envía al navegador antes de poder hidratar:

| Artefacto | Qué incluye | Orden de magnitud (gzip) |
|---|---|---:|
| React 19 + React DOM | Runtime del reconciler, scheduler, JSX runtime | ≈ 45–55 KB |
| Svelte 5 | Runtime mínimo de signals + componente compilado | ≈ 3–8 KB |

No son cifras medidas aquí: dependen de la versión exacta, del bundler (Turbopack,
Vite, Rollup), de la minificación y de si se usa RSC. En el panel concreto, React añade
además el coste del propio componente y de sus imports.

Por qué importa el bundle: cada KB de JS es un KB que el navegador debe **descargar,
parsear y compilar** antes del primer render interactivo. En redes móviles, 40 KB de
diferencia pueden ser cientos de milisegundos de *parse/compile* en un CPU de gama
media.

---

## 4. Hidratación

**Hidratar** es adoptar el HTML entregado por el servidor: recorrerlo, crear el estado
del componente y adjuntar los *listeners*. Hasta que termina, el HTML se ve pero no
responde.

| Aspecto | React 19 | Svelte 5 |
|---|---|---|
| Qué recorre | Árbol de Fiber completo del límite `"use client"` | Solo los bloques del componente |
| Cómo adjunta eventos | Delegación en la raíz + mapa de listeners | Listeners directos por nodo |
| Memoria durante la hidratación | Dos árboles (servidor hidratado + work-in-progress) | DOM + signals |
| Mejora reciente | Hidratación selectiva por Suspense boundaries | Hidratación por componente con signals |

La hidratación no cambia el HTML: cambia **cuánto trabajo hace el hilo principal** antes
de que la página sea interactiva. Un panel NOC con muchos nodos paga ese coste una sola
vez al cargar; el INP, en cambio, se paga en cada interacción.

---

## 5. INP (Interaction to Next Paint)

**INP** mide, para las interacciones del usuario (clic, tecla, toque), el tiempo desde
el evento hasta el siguiente cuadro pintado con respuesta visual. Sustituyó a FID como
métrica de capacidad de respuesta en Core Web Vitals (marzo de 2024).

| Umbral | Valor |
|---|---:|
| Bueno | ≤ 200 ms |
| Necesita mejorar | 200–500 ms |
| Pobre | > 500 ms |

Qué lo degrada en este panel:

1. **Trabajo O(N) en el manejador**: si el diffing tarda 40 ms, la respuesta se retrasa
   al menos ese tiempo.
2. **Tareas largas previas**: un `setInterval` de telemetría que bloquea el hilo impide
   atender el clic.
3. **Layout sincrónico**: leer `offsetHeight` tras escribir estilos fuerza *layout
   thrashing*.

El panel evita los tres: la ráfaga se genera en un solo lote, la barra usa `transform`
y no se consultan métricas de layout durante el evento.

---

## 6. Protocolo de medición reproducible (LAB 04)

### 6.1 Preparar ambos scaffolds

```bash
# React 19 / Next.js 15
npx create-next-app@latest telemetry-react --ts --app --eslint
# copiar TelemetryPanelClient.tsx en app/telemetry/ y renderizarlo desde un Server Component

npm run build && npm run start
```

```bash
# Svelte 5 / SvelteKit
npx sv create telemetry-svelte --template minimal --types ts
# copiar +page.svelte en src/routes/telemetry/

npm run build && npm run preview
```

### 6.2 Bundle real (gzip, no caracteres)

Un script que mide bytes comprimidos de verdad, no longitud de texto:

```js
// medir-bundle.mjs — node medir-bundle.mjs <carpeta>
import { readdirSync, readFileSync, statSync } from "node:fs";
import { join } from "node:path";
import { gzipSync } from "node:zlib";

const raiz = process.argv[2] ?? ".next/static";
let total = 0;

function recorrer(dir) {
  for (const entrada of readdirSync(dir)) {
    const ruta = join(dir, entrada);
    if (statSync(ruta).isDirectory()) {
      recorrer(ruta);
    } else if (ruta.endsWith(".js")) {
      total += gzipSync(readFileSync(ruta)).byteLength;
    }
  }
}

recorrer(raiz);
console.log(`${raiz}: ${(total / 1024).toFixed(1)} KB gzip`);
```

```bash
node medir-bundle.mjs .next/static
node medir-bundle.mjs .svelte-kit/output/client
```

### 6.3 Hidratación y trabajo de CPU

1. Chrome DevTools → **Performance** → grabar desde la navegación.
2. Localizar el bloque *Evaluate Script* + *Function Call* posterior al `DOMContentLoaded`.
3. Anotar el instante en que el panel responde al primer clic (marca manual o
   `performance.mark("interactivo")` en un `useEffect`/`$effect` de montaje).

### 6.4 INP

Con la extensión **Web Vitals** o el paquete `web-vitals`:

```js
new PerformanceObserver((lista) => {
  for (const entrada of lista.getEntries()) {
    console.log("interaccion:", entrada.name, entrada.duration.toFixed(1), "ms");
  }
}).observe({ type: "event", buffered: true, durationThreshold: 16 });
```

El INP final es el percentil 98 de las interacciones (o la peor si hay pocas), no el
promedio.

### 6.5 Reglas de comparación justa

1. Mismo snapshot inicial de celdas y misma secuencia de ráfagas (misma semilla).
2. Misma máquina, misma versión de Chrome, sin extensiones, modo incógnito.
3. Build de producción en ambos casos (`next build`, `vite build`).
4. Repetir 5 veces y reportar **mediana y P95**, no una sola corrida.
5. Anotar CPU y memoria del equipo: sin ese dato, las cifras no son comparables.

---

## 7. Tabla consolidada

| Métrica | Umbral | React 19 (VDOM) | Svelte 5 (Runes) | Medición en LAB 04 |
|---|---|---:|---:|---|
| Bundle JS (gzip) | presupuesto < 80 KB | ≈ 45–55 KB | ≈ 3–8 KB | ____ |
| Hidratación | < 50 ms (objetivo) | a medir | a medir | ____ |
| LCP | ≤ 2,5 s | a medir | a medir | ____ |
| INP | ≤ 200 ms | a medir | a medir | ____ |
| CLS | ≤ 0,10 | ~0 (sin cambios de layout) | ~0 (sin cambios de layout) | ____ |
| Complejidad de actualización | — | `O(N)` diffing | `O(1)` por signal | cálculo, no medición |
| Memoria | — | 2 árboles Fiber | DOM + signals | ____ |

---

## 8. Lectura de ingeniería

- **No hay ganador absoluto.** React 19 aporta ecosistema, RSC y React Compiler; Svelte 5
  aporta runtime mínimo y actualizaciones quirúrgicas.
- **El cuello de botella es el hilo principal**, no el framework. Un panel que recibe
  20 Hz debe mantener el trabajo por actualización por debajo del presupuesto de cuadro.
- **`useMemo` no es una cura**: memoriza cálculos, no reconciliación. Si el panel crece a
  miles de celdas, React necesita virtualización de listas (`react-window`) o mover el
  cálculo fuera del hilo (Web Worker).
- **La decisión se toma midiendo.** Este documento fija el método y las fórmulas; las
  cifras definitivas salen del LAB 04.

---

## 9. Preguntas probables en la defensa

1. **¿Por qué 16,67 ms y no 16 ms?** Porque 60 Hz significa 60 cuadros por segundo:
   `1000/60 = 16,666…`. Redondear a 16 es un error de 0,67 ms, un 4 % del presupuesto.
2. **¿Qué memoriza `useMemo`?** El resultado de un cálculo mientras sus dependencias no
   cambien. No evita el re-render ni el diffing del subárbol.
3. **¿Qué significa O(1) en Svelte si muto 200 celdas?** Que cada signal escrito cuesta
   O(1) respecto al total de la aplicación; con `m` mutaciones el coste es `O(m)`, no
   `O(N)` por reconstrucción de árbol.
4. **¿Por qué `transform: scaleX()` y no `width`?** `width` dispara Layout y Paint;
   `transform` se resuelve en el compositor GPU sin afectar la geometría.
5. **¿Qué es INP y en qué se diferencia de FID?** INP mide todas las interacciones y su
   latencia hasta el siguiente paint; FID solo medía el retardo de la primera entrada.
6. **¿Por qué `"use client"`?** Marca la frontera de serialización: ese subárbol se envía
   al navegador y sus props deben ser serializables. Sin la directiva, el componente se
   trataría como Server Component y no podría usar `useState`.
7. **¿La ventana deslizante es O(1)?** No: copiar y recortar el arreglo es `O(N)` con
   N = tamaño de ventana (200). Lo que cambia entre frameworks es el coste de **render**,
   no el de construir el arreglo. Con `slice(-200)` el coste está acotado por la ventana.
