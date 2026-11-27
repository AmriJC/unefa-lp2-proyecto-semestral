// ============================================================================
// lab4_backend_poliglota/rust_antifraude/motor_antifraude.rs
//
// Motor antifraude Zero-Copy con Ownership, Borrow Checker, lifetimes
// explicitos <'a> y concurrencia segura con Arc<Mutex<T>>.
//
// Compilacion y ejecucion:
//   rustc -O motor_antifraude.rs -o motor_antifraude
//   ./motor_antifraude
// ============================================================================

use std::sync::{Arc, Mutex};
use std::thread;

/// Transaccion de entrada. Es la unica estructura que posee los Strings.
#[derive(Debug, Clone)]
struct Transaccion {
    id: String,
    msisdn: String,
    monto_centavos: u64,
    pais: String,
}

/// Alerta Zero-Copy: NO clona id_tx, msisdn ni motivo. Solo guarda referencias
/// a los slices de memoria del lote de entrada. El lifetime 'a garantiza que
/// ninguna alerta sobreviva al lote que la origina (imposible Dangling Pointer).
struct AlertaFraude<'a> {
    id_tx: &'a str,
    msisdn: &'a str,
    motivo: &'a str,
    monto_centavos: u64,
}

/// Estado compartido entre los 4 hilos, protegido por Mutex (interior mutability).
struct EstadisticasRiesgo {
    transacciones_auditadas: u64,
    alertas: u64,
    monto_sospechoso_centavos: u64,
    por_hilo: [u64; 4],
}

impl Default for EstadisticasRiesgo {
    fn default() -> Self {
        Self {
            transacciones_auditadas: 0,
            alertas: 0,
            monto_sospechoso_centavos: 0,
            por_hilo: [0; 4],
        }
    }
}

fn main() {
    const TOTAL_TRANSACCIONES: usize = 40_000;
    const HILOS: usize = 4;

    // Lote inmutable compartido: Arc evita copiar 40.000 registros por hilo.
    let lote: Arc<Vec<Transaccion>> = Arc::new(
        (0..TOTAL_TRANSACCIONES)
            .map(|i| Transaccion {
                id: format!("TX-{:08}", i),
                msisdn: format!("+58414{:07}", i % 10_000_000),
                monto_centavos: if i % 997 == 0 {
                    950_000 + (i as u64)
                } else {
                    100 + (i as u64 % 50_000)
                },
                pais: if i % 1_003 == 0 {
                    String::from("XX") // jurisdiccion de riesgo
                } else {
                    String::from("VE")
                },
            })
            .collect(),
    );

    let estadisticas = Arc::new(Mutex::new(EstadisticasRiesgo::default()));
    let mut handles = Vec::with_capacity(HILOS);

    println!("=== MOTOR ANTIFRAUDE RUST (OWNERSHIP + ARC<MUTEX<T>>) ===");
    println!("  Transacciones del lote : {}", TOTAL_TRANSACCIONES);
    println!("  Hilos nativos          : {}", HILOS);
    println!("  Estrategia             : particion por indice (idx % {})", HILOS);

    for hilo in 0usize..HILOS {
        let lote_hilo = Arc::clone(&lote);
        let stats_hilo = Arc::clone(&estadisticas);

        handles.push(thread::spawn(move || {
            let mut auditadas: u64 = 0;
            let mut alertas: u64 = 0;
            let mut monto_sospechoso: u64 = 0;

            // Las alertas toman prestado del lote_hilo (que vive en este hilo).
            let mut muestras: Vec<AlertaFraude<'_>> = Vec::new();

            for (idx, tx) in lote_hilo.iter().enumerate() {
                if idx % HILOS != hilo {
                    continue;
                }

                auditadas += 1;

                let monto_atipico = tx.monto_centavos > 500_000;
                let pais_riesgo = tx.pais == "XX";

                if monto_atipico || pais_riesgo {
                    let motivo = if monto_atipico && pais_riesgo {
                        "monto_atipico_y_pais_riesgo"
                    } else if monto_atipico {
                        "monto_atipico"
                    } else {
                        "pais_riesgo"
                    };

                    alertas += 1;
                    monto_sospechoso += tx.monto_centavos;

                    // Zero-copy: se referencian los Strings originales, sin clone().
                    muestras.push(AlertaFraude {
                        id_tx: &tx.id,
                        msisdn: &tx.msisdn,
                        motivo,
                        monto_centavos: tx.monto_centavos,
                    });
                }
            }

            // Se consume una muestra dentro del hilo para demostrar que las
            // referencias son validas mientras el lote vive.
            let primera = muestras.first().map(|a| {
                format!(
                    "{} | {} | {} | {} centavos",
                    a.id_tx, a.msisdn, a.motivo, a.monto_centavos
                )
            });

            // Seccion critica minima: actualizar el estado compartido.
            {
                let mut stats = stats_hilo.lock().expect("Mutex envenenado");
                stats.transacciones_auditadas += auditadas;
                stats.alertas += alertas;
                stats.monto_sospechoso_centavos += monto_sospechoso;
                stats.por_hilo[hilo] += auditadas;
            }

            (hilo, auditadas, alertas, primera)
        }));
    }

    for handle in handles {
        let (hilo, auditadas, alertas, primera) = handle.join().expect("hilo panico");
        println!(
            "  [Hilo {}] auditadas={} alertas={} primera_muestra={:?}",
            hilo, auditadas, alertas, primera
        );
    }

    let stats = estadisticas.lock().expect("Mutex envenenado");
    println!("\n=== RESUMEN CONSOLIDADO ===");
    println!("  Auditadas              : {}", stats.transacciones_auditadas);
    println!("  Alertas                : {}", stats.alertas);
    println!(
        "  Monto sospechoso       : {} centavos",
        stats.monto_sospechoso_centavos
    );
    println!("  Reparto por hilo       : {:?}", stats.por_hilo);
    println!("  [OK] Sin data races: el Borrow Checker lo garantiza en compilacion.");
}
