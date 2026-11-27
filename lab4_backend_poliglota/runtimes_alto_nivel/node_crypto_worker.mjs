// ============================================================================
// lab4_backend_poliglota/runtimes_alto_nivel/node_crypto_worker.mjs
//
// Demuestra como desacoplar una tarea CPU-bound (PBKDF2/SHA-256) del Event
// Loop principal de libuv usando node:worker_threads.
//
// Ejecucion:
//   node node_crypto_worker.mjs
//
// Requisito: Node.js 20+
// ============================================================================

import { Worker, isMainThread, parentPort, workerData } from "node:worker_threads";
import { pbkdf2 } from "node:crypto";
import { performance } from "node:perf_hooks";

const ITERACIONES = 150_000;
const LONGITUD_CLAVE = 32;

/**
 * Deriva una clave con PBKDF2-SHA256 en el hilo actual.
 * @param {string} password
 * @param {string} salt
 * @returns {Promise<string>}
 */
function derivarClave(password, salt) {
  return new Promise((resolve, reject) => {
    pbkdf2(password, salt, ITERACIONES, LONGITUD_CLAVE, "sha256", (error, key) => {
      if (error) {
        reject(error);
        return;
      }
      resolve(key.toString("hex"));
    });
  });
}

if (!isMainThread) {
  // ------------------------------------------------------------------------
  // Codigo del Worker Thread: tiene su propio V8 aislado y su propio Event Loop.
  // ------------------------------------------------------------------------
  const { password, salt, id } = workerData;
  const t0 = performance.now();

  derivarClave(password, salt)
    .then((hash) => {
      parentPort.postMessage({
        id,
        hash,
        duracionMs: performance.now() - t0,
      });
    })
    .catch((error) => {
      parentPort.postMessage({ id, error: String(error) });
    });
} else {
  // ------------------------------------------------------------------------
  // Hilo principal: el Event Loop debe seguir respondiendo mientras el Worker
  // calcula. Se mide con un contador de ticks cada 10 ms.
  // ------------------------------------------------------------------------
  console.log("=== NODE.JS: EVENT LOOP + WORKER THREADS ===");
  console.log(`  Iteraciones PBKDF2 : ${ITERACIONES}`);
  console.log("  El hash se ejecuta en un V8 aislado, no en el hilo principal.\n");

  let ticks = 0;
  const intervalo = setInterval(() => {
    ticks += 1;
  }, 10);

  const inicio = performance.now();
  const worker = new Worker(new URL(import.meta.url), {
    workerData: {
      id: "worker-1",
      password: "clave-super-secreta-telco",
      salt: "unefa-lp2-2026",
    },
  });

  worker.on("message", (mensaje) => {
    const duracionTotal = performance.now() - inicio;
    clearInterval(intervalo);

    if (mensaje.error) {
      console.error(`  [ERROR] ${mensaje.error}`);
      process.exitCode = 1;
      return;
    }

    console.log("=== RESULTADO ===");
    console.log(`  Worker            : ${mensaje.id}`);
    console.log(`  Hash SHA-256      : ${mensaje.hash}`);
    console.log(`  Tiempo en Worker  : ${mensaje.duracionMs.toFixed(2)} ms`);
    console.log(`  Tiempo total      : ${duracionTotal.toFixed(2)} ms`);
    console.log(`  Ticks del Event Loop durante el hash : ${ticks}`);
    console.log(
      ticks > 0
        ? "  [OK] El Event Loop siguio respondiendo: la tarea CPU-bound no lo bloqueo."
        : "  [ALERTA] El Event Loop se bloqueo; revise si el calculo corre en el hilo principal.",
    );
  });

  worker.on("error", (error) => {
    clearInterval(intervalo);
    console.error("  [ERROR] Worker:", error);
    process.exitCode = 1;
  });

  worker.on("exit", (code) => {
    if (code !== 0) {
      console.error(`  [ERROR] Worker termino con codigo ${code}`);
      process.exitCode = 1;
    }
  });
}
