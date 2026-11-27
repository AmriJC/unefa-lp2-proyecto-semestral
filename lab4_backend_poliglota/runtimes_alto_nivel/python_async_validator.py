# ============================================================================
# lab4_backend_poliglota/runtimes_alto_nivel/python_async_validator.py
#
# Validacion asincrona concurrente de lotes con asyncio.gather, Type Hints
# estrictos y @dataclass(slots=True). Analisis del GIL: asyncio es cooperativo
# en UN solo hilo; es ideal para I/O-Bound (red, DB), no para CPU-Bound.
#
# Ejecucion:
#   python python_async_validator.py
#
# Requisito: Python 3.12+
# ============================================================================

from __future__ import annotations

import asyncio
import re
import time
from dataclasses import dataclass
from typing import Final

# ITU-T E.164: "+" + primer digito 1-9 + entre 6 y 14 digitos.
PATRON_E164: Final[re.Pattern[str]] = re.compile(r"^\+[1-9]\d{6,14}$")
MONTO_MAXIMO_CENTAVOS: Final[int] = 10_000_000  # 100.000,00 USD


@dataclass(slots=True, frozen=True)
class Transaccion:
    """DTO inmutable de entrada. slots=True reduce la huella en el Heap."""

    id: int
    msisdn: str
    monto_centavos: int
    pais: str


@dataclass(slots=True, frozen=True)
class ResultadoValidacion:
    """Resultado inmutable de la validacion."""

    id: int
    valida: bool
    motivo: str


async def validar_transaccion(tx: Transaccion) -> ResultadoValidacion:
    """Simula una validacion I/O-Bound (p. ej. consulta a un servicio externo).

    `await asyncio.sleep(0)` cede el control al Event Loop sin bloquear.
    En un caso real aqui iria un `await cliente.post(...)`.
    """
    await asyncio.sleep(0.002)  # 2 ms de latencia simulada de red

    if not PATRON_E164.match(tx.msisdn):
        return ResultadoValidacion(tx.id, False, "MSISDN viola ITU-T E.164")

    if tx.monto_centavos <= 0:
        return ResultadoValidacion(tx.id, False, "monto debe ser positivo")

    if tx.monto_centavos > MONTO_MAXIMO_CENTAVOS:
        return ResultadoValidacion(tx.id, False, "monto excede el limite antifraude")

    if tx.pais == "XX":
        return ResultadoValidacion(tx.id, False, "pais en lista de riesgo")

    return ResultadoValidacion(tx.id, True, "OK")


async def validar_lote(lote: list[Transaccion]) -> list[ResultadoValidacion]:
    """Lanza todas las validaciones concurrentemente y preserva el orden."""
    return list(await asyncio.gather(*(validar_transaccion(tx) for tx in lote)))


def construir_lote(total: int) -> list[Transaccion]:
    """Genera un lote deterministico de prueba."""
    lote: list[Transaccion] = []
    for i in range(total):
        msisdn = f"+58414{i:07d}"
        if i % 97 == 0:
            msisdn = "0414-numero-invalido"
        monto = 100 + (i % 50_000)
        if i % 211 == 0:
            monto = 20_000_000
        pais = "XX" if i % 503 == 0 else "VE"
        lote.append(Transaccion(id=i + 1, msisdn=msisdn, monto_centavos=monto, pais=pais))
    return lote


async def main() -> None:
    total = 5_000
    lote = construir_lote(total)

    print("=== PYTHON 3.12+: VALIDACION ASINCRONA CON ASYNCIO ===")
    print(f"  Transacciones : {total}")
    print(f"  Concurrencia  : asyncio.gather (1 hilo, Event Loop cooperativo)")
    print(f"  GIL           : no se libera en Python puro; asyncio sirve para I/O\n")

    inicio = time.perf_counter()
    resultados = await validar_lote(lote)
    duracion = time.perf_counter() - inicio

    validas = sum(1 for r in resultados if r.valida)
    invalidas = total - validas
    throughput = total / duracion if duracion > 0 else 0.0

    print("=== RESULTADOS ===")
    print(f"  Validas        : {validas}")
    print(f"  Invalidas      : {invalidas}")
    print(f"  Duracion       : {duracion:.4f} s")
    print(f"  Throughput     : {throughput:,.0f} tx/segundo")
    print(f"  Memoria DTO    : slots=True (sin __dict__ por instancia)")

    print("\n  Primeras 5 invalidas:")
    mostradas = 0
    for resultado in resultados:
        if resultado.valida:
            continue
        print(f"    tx={resultado.id:5d} -> {resultado.motivo}")
        mostradas += 1
        if mostradas == 5:
            break

    print("\n  [OK] asyncio.gather solapa la espera de I/O sin crear 5.000 hilos del SO.")


if __name__ == "__main__":
    asyncio.run(main())
