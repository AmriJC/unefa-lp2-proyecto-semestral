/*
 * ============================================================================
 * lab1_memoria_y_complejidad/cdr_memory_profiler.c
 *
 * EJERCICIO 1 - Paso 1.1: Perfilado fisico-logico de memoria.
 * Demuestra, con el mismo registro CDR 5G de 6 campos:
 *   (a) En que segmento vive cada variable: Global (.data/.bss), Stack y Heap.
 *   (b) El coste real del Struct Padding mediante sizeof() y offsetof().
 *   (c) Cuanto RAM se ahorra en un lote de 10.000.000 de estructuras y
 *       cuantos registros caben en una linea de cache L1 de 64 bytes.
 *
 * Compilacion exigida por la guia (debe producir 0 warnings):
 *   gcc -Wall -Wextra -Werror -O0 cdr_memory_profiler.c -o cdr_profiler
 *
 * Estandar: C11 / C17. Solo biblioteca estandar.
 * ============================================================================
 */

#include <inttypes.h>
#include <stddef.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>

/* Lote industrial de referencia: 10.000.000 de registros CDR. */
#define LOTE_ESTRUCTURAS 10000000ULL

/* Tamano de linea de cache L1 en x86-64 / ARM64. */
#define LINEA_CACHE_L1 64U

/* ---------------------------------------------------------------------------
 * Segmentos de memoria del proceso
 *
 *   version_protocolo        -> .data  (inicializada en tiempo de compilacion)
 *   contador_cdr_global      -> .bss   (sin inicializar; el kernel la anula)
 *   variables locales        -> Stack  (crece hacia direcciones bajas)
 *   malloc()                 -> Heap   (crece hacia direcciones altas)
 * ------------------------------------------------------------------------- */

uint32_t version_protocolo = 5U;   /* .data */
uint64_t contador_cdr_global;      /* .bss  */

/* ---------------------------------------------------------------------------
 * 1. ESTRUCTURA DESALINEADA (antipatron)
 *
 * Los campos de 1 byte se intercalan con los de 8 y 4 bytes, de modo que el
 * compilador inserta bytes invisibles de relleno (padding) para respetar la
 * alineacion natural de cada tipo en una arquitectura de 64 bits.
 * ------------------------------------------------------------------------- */
struct CDR_Desalineado {
    char     tipo_red;        /* offset  0 : 1 byte  */
    uint64_t imsi_abonado;    /* offset  8 : 8 bytes (7 bytes de padding) */
    char     bandera_roaming; /* offset 16 : 1 byte  */
    uint32_t celda_id;        /* offset 20 : 4 bytes (3 bytes de padding) */
    char     codigo_estado;   /* offset 24 : 1 byte  */
    uint16_t puerto_origen;   /* offset 26 : 2 bytes (1 byte de padding)  */
};                            /* sizeof     : 32 bytes (4 bytes de cola)  */

/* ---------------------------------------------------------------------------
 * 2. ESTRUCTURA OPTIMIZADA
 *
 * Exactamente los mismos 6 campos, reordenados de mayor a menor requerimiento
 * de alineacion natural en 64 bits:
 *   uint64_t (8) -> uint32_t (4) -> uint16_t (2) -> char (1) x 3
 * El relleno interno desaparece y solo queda el de cola.
 * ------------------------------------------------------------------------- */
struct CDR_Optimizado {
    uint64_t imsi_abonado;    /* offset  0 : 8 bytes */
    uint32_t celda_id;        /* offset  8 : 4 bytes */
    uint16_t puerto_origen;   /* offset 12 : 2 bytes */
    char     tipo_red;        /* offset 14 : 1 byte  */
    char     bandera_roaming; /* offset 15 : 1 byte  */
    char     codigo_estado;   /* offset 16 : 1 byte  */
};                            /* sizeof     : 24 bytes (7 bytes de cola) */

static void imprimir_offset(const char *campo, size_t desplazamiento)
{
    printf("      %-17s offset = %2zu bytes\n", campo, desplazamiento);
}

int main(void)
{
    struct CDR_Optimizado  cdr_stack;   /* Stack */
    struct CDR_Optimizado *cdr_heap;    /* Heap  */

    /* -----------------------------------------------------------------------
     * (a) Direcciones virtuales de los tres segmentos
     * -------------------------------------------------------------------- */
    printf("=== 1. MAPA DE SEGMENTOS DE MEMORIA VIRTUAL ===\n");
    printf("  [.DATA ] version_protocolo (global)  : %p\n",
           (void *)&version_protocolo);
    printf("  [.BSS  ] contador_cdr_global (global) : %p\n",
           (void *)&contador_cdr_global);

    cdr_stack.imsi_abonado    = UINT64_C(734020123456789);
    cdr_stack.celda_id        = 4401U;
    cdr_stack.puerto_origen   = 2152U;
    cdr_stack.tipo_red        = '5';
    cdr_stack.bandera_roaming = 1;
    cdr_stack.codigo_estado   = 'A';

    printf("  [STACK ] cdr_stack (variable local)   : %p\n",
           (void *)&cdr_stack);

    cdr_heap = malloc(sizeof *cdr_heap);
    if (cdr_heap == NULL) {
        fprintf(stderr, "ERROR: malloc() no pudo reservar el bloque del Heap.\n");
        return EXIT_FAILURE;
    }

    cdr_heap->imsi_abonado    = UINT64_C(734020123456789);
    cdr_heap->celda_id        = 4401U;
    cdr_heap->puerto_origen   = 2152U;
    cdr_heap->tipo_red        = '5';
    cdr_heap->bandera_roaming = 0;
    cdr_heap->codigo_estado   = 'A';

    printf("  [HEAP  ] cdr_heap (bloque malloc)     : %p\n",
           (void *)cdr_heap);

    /* -----------------------------------------------------------------------
     * (b) sizeof() y offsetof() de cada campo
     * -------------------------------------------------------------------- */
    printf("\n=== 2. STRUCT PADDING: sizeof() y offsetof() ===\n");
    printf("  sizeof(struct CDR_Desalineado) = %zu bytes\n",
           sizeof(struct CDR_Desalineado));
    printf("  sizeof(struct CDR_Optimizado)  = %zu bytes\n",
           sizeof(struct CDR_Optimizado));

    printf("\n  CDR_Desalineado (orden original: 1, 8, 1, 4, 1, 2):\n");
    imprimir_offset("tipo_red",        offsetof(struct CDR_Desalineado, tipo_red));
    imprimir_offset("imsi_abonado",    offsetof(struct CDR_Desalineado, imsi_abonado));
    imprimir_offset("bandera_roaming", offsetof(struct CDR_Desalineado, bandera_roaming));
    imprimir_offset("celda_id",        offsetof(struct CDR_Desalineado, celda_id));
    imprimir_offset("codigo_estado",   offsetof(struct CDR_Desalineado, codigo_estado));
    imprimir_offset("puerto_origen",   offsetof(struct CDR_Desalineado, puerto_origen));

    printf("\n  CDR_Optimizado (8, 4, 2, 1, 1, 1):\n");
    imprimir_offset("imsi_abonado",    offsetof(struct CDR_Optimizado, imsi_abonado));
    imprimir_offset("celda_id",        offsetof(struct CDR_Optimizado, celda_id));
    imprimir_offset("puerto_origen",   offsetof(struct CDR_Optimizado, puerto_origen));
    imprimir_offset("tipo_red",        offsetof(struct CDR_Optimizado, tipo_red));
    imprimir_offset("bandera_roaming", offsetof(struct CDR_Optimizado, bandera_roaming));
    imprimir_offset("codigo_estado",   offsetof(struct CDR_Optimizado, codigo_estado));

    /* -----------------------------------------------------------------------
     * (c) Impacto en RAM y en lineas de cache L1 de 64 bytes
     * -------------------------------------------------------------------- */
    {
        const size_t   bytes_desalineado = sizeof(struct CDR_Desalineado);
        const size_t   bytes_optimizado  = sizeof(struct CDR_Optimizado);
        const size_t   ahorro_unitario   = bytes_desalineado - bytes_optimizado;
        const uint64_t ram_desalineado   = (uint64_t)bytes_desalineado * LOTE_ESTRUCTURAS;
        const uint64_t ram_optimizado    = (uint64_t)bytes_optimizado * LOTE_ESTRUCTURAS;
        const uint64_t ahorro_total      = ram_desalineado - ram_optimizado;
        const unsigned cdr_por_linea_des = (unsigned)(LINEA_CACHE_L1 / bytes_desalineado);
        const unsigned cdr_por_linea_opt = (unsigned)(LINEA_CACHE_L1 / bytes_optimizado);
        const double   reduccion_pct     =
            100.0 * (double)ahorro_unitario / (double)bytes_desalineado;

        printf("\n=== 3. IMPACTO EN RAM Y EN LINEAS DE CACHE L1 (64 B) ===\n");
        printf("  Registros por linea L1 (Desalineado) : %u  (%u bytes utiles de 64)\n",
               cdr_por_linea_des, cdr_por_linea_des * (unsigned)bytes_desalineado);
        printf("  Registros por linea L1 (Optimizado)  : %u  (%u bytes utiles de 64)\n",
               cdr_por_linea_opt, cdr_por_linea_opt * (unsigned)bytes_optimizado);
        printf("  Ahorro por registro                  : %zu bytes (%.2f %%)\n",
               ahorro_unitario, reduccion_pct);

        printf("\n  Lote de %" PRIu64 " estructuras:\n", (uint64_t)LOTE_ESTRUCTURAS);
        printf("    RAM con CDR_Desalineado : %" PRIu64 " bytes (%.2f MiB)\n",
               ram_desalineado,
               (double)ram_desalineado / (1024.0 * 1024.0));
        printf("    RAM con CDR_Optimizado  : %" PRIu64 " bytes (%.2f MiB)\n",
               ram_optimizado,
               (double)ram_optimizado / (1024.0 * 1024.0));
        printf("    AHORRO TOTAL DE RAM     : %" PRIu64 " bytes (%.2f MiB)\n",
               ahorro_total,
               (double)ahorro_total / (1024.0 * 1024.0));
        printf("    AHORRO EN MILLONES      : %.2f millones de bytes\n",
               (double)ahorro_total / 1000000.0);
    }

    /* Liberacion explicita: se verifica que no existan Memory Leaks. */
    free(cdr_heap);
    cdr_heap = NULL;

    printf("\n[OK] free() liberado sobre el bloque del Heap. Sin Memory Leaks.\n");
    return EXIT_SUCCESS;
}
