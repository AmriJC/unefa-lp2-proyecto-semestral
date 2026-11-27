# Árbol de Fallos (FTA) e Ishikawa técnico — Corrupción de `RIP` por desbordamiento de pila

**Laboratorio 1 — Lenguaje de Programación II (05S-2629-D1)**
**Paso 1.3 de la guía del 1.er corte**

**Evento tope (Top Event):** el servicio de autenticación TelCo/FinTech ejecuta una
dirección controlada por un atacante porque la dirección de retorno (`RIP`) guardada
en el `Stack Frame` fue sobrescrita por un desbordamiento de buffer.

---

## 1. Alcance y definiciones

| Término | Significado en este documento |
|---|---|
| `RIP` | *Instruction Pointer* (x86-64). Contiene la dirección de la próxima instrucción; `ret` la carga desde la pila. |
| Desbordamiento de pila | Escritura de más bytes de los que el buffer local admite, avanzando hacia direcciones altas del frame. |
| Corrupción de `RIP` | El valor guardado de la dirección de retorno deja de ser el original. |
| Secuestro de flujo | La CPU salta a una dirección elegida por el atacante (shellcode o ROP). |
| Mitigación | Defensa del compilador, del sistema operativo o del código que impide o detecta el evento. |

El árbol distingue dos niveles porque **no son el mismo evento**:

* `RIP` puede quedar **corrupto** con solo una escritura fuera de límites que alcance
  la ranura de retorno.
* El **secuestro de flujo explotable** exige además que ninguna defensa lo detenga.

---

## 2. Diagrama de Ishikawa (espina de pescado, 6M de Sistemas)

```mermaid
flowchart LR
    E(["Corrupción de RIP<br/>por Buffer Overflow"]):::top

    H["1. Hardware / Silicio<br/>• Pila ejecutable sin NX/DEP<br/>• Sin canarios en el silicio"]:::cause
    S["2. SO / Kernel<br/>• ASLR desactivado<br/>• Límites de pila sin endurecer"]:::cause
    R["3. Runtime / Memoria<br/>• strcpy / sprintf / gets<br/>• Buffer local de tamaño fijo<br/>• Sin bounds checking"]:::cause
    A["4. Algoritmia / Datos<br/>• Longitud de entrada no validada<br/>• Copia O(n) sin truncar<br/>• Índice calculado sin check"]:::cause
    N["5. Red / Dependencias<br/>• Payload mayor que el buffer<br/>• API externa sin sanitizar"]:::cause
    D["6. Factor humano / DevOps<br/>• Flags inseguros (-fno-stack-protector)<br/>• Sin fuzzing ni code review"]:::cause

    H --> E
    S --> E
    R --> E
    A --> E
    N --> E
    D --> E

    classDef top fill:#7f1d1d,stroke:#450a0a,color:#ffffff,font-weight:bold
    classDef cause fill:#fef3c7,stroke:#b45309,color:#111111
```

**Lectura:** la causa raíz es de **diseño** (no validar la longitud antes de copiar) y
se agrava por **defensas ausentes** en compilador y sistema operativo. El diagrama de
Ishikawa responde *por qué ocurrió*; el FTA responde *cómo se combinan las causas para
producir el evento*.

---

## 3. Árbol de Fallos (FTA, IEC 61025)

La compuerta superior es **AND**: para el secuestro de flujo deben coincidir
(1) una escritura que alcance la ranura de retorno y (2) la ausencia de una defensa
eficaz. Cada rama interna es **OR**: basta una sola causa para activarla.

```mermaid
flowchart TD
    TOP(("G0 · Secuestro de flujo<br/>RIP corrupto y ejecutado")):::top

    G1{{"G1 · AND<br/>Escritura alcanza RIP"}}
    G2{{"G2 · AND<br/>Defensa no detiene"}}

    G3{"G3 · OR<br/>Copia sin límite"}
    G4{"G4 · OR<br/>Layout favorable al ataque"}

    G5{"G5 · OR<br/>Mitigación ausente"}
    G6{"G6 · OR<br/>Mitigación insuficiente"}

    B1["B1 · Buffer local fijo<br/>char nombre[64]"]:::basic
    B2["B2 · strcpy / sprintf / gets<br/>sin tamaño de destino"]:::basic
    B3["B3 · Longitud de entrada<br/>no validada"]:::basic
    B4["B4 · Índice fuera de rango<br/>arreglo[i] sin check"]:::basic

    B5["B5 · Sin stack canary<br/>-fstack-protector ausente"]:::basic
    B6["B6 · Sin NX/DEP<br/>pila ejecutable"]:::basic
    B7["B7 · Sin ASLR<br/>direcciones predecibles"]:::basic

    B8["B8 · Sin FORTIFY_SOURCE<br/>libc sin checks"]:::basic
    B9["B9 · Sin ASan / fuzzing<br/>el fallo no se detecta en CI"]:::basic
    B10["B10 · Compilación sin PIE/RELRO<br/>GOT escribible"]:::basic

    TOP --> G1
    TOP --> G2

    G1 --> G3
    G1 --> G4

    G3 --> B1
    G3 --> B2
    G4 --> B3
    G4 --> B4

    G2 --> G5
    G2 --> G6

    G5 --> B5
    G5 --> B6
    G5 --> B7
    G6 --> B8
    G6 --> B9
    G6 --> B10

    classDef top fill:#7f1d1d,stroke:#450a0a,color:#ffffff,font-weight:bold
    classDef basic fill:#e0f2fe,stroke:#0369a1,color:#0f172a
```

### 3.1 Álgebra booleana del árbol

Con `G0` como evento tope y cada `Bi` como causa básica:

```text
G1 = (B1 ∨ B2) ∧ (B3 ∨ B4)
G2 = (B5 ∨ B6 ∨ B7) ∧ (B8 ∨ B9 ∨ B10)
G0 = G1 ∧ G2
```

Si se asume independencia entre causas básicas:

```text
P(G1) = [1 - (1-P1)(1-P2)] · [1 - (1-P3)(1-P4)]
P(G2) = [1 - (1-P5)(1-P6)(1-P7)] · [1 - (1-P8)(1-P9)(1-P10)]
P(G0) = P(G1) · P(G2)
```

Consecuencias de ingeniería:

* La compuerta **AND** de `G0` explica por qué **una sola mitigación eficaz** derrumba la
  probabilidad del evento tope (basta con que `G2` sea falso).
* Las compuertas **OR** internas explican por qué **una sola** copia insegura (`B2`) es
  suficiente para desbordar: no hace falta que fallen todas las rutas de escritura.
* Si se modelara `G0` como OR se sobreestimaría el riesgo: la mayoría de los
  desbordamientos no llegan a `RIP` ni terminan en ejecución de código.

### 3.2 Corte mínimo

El **corte mínimo** (conjunto mínimo de causas básicas cuya ocurrencia produce el evento
tope) tiene tamaño 3, por ejemplo:

```text
{B1, B2, B5}   buffer fijo + copia sin límite + sin canario
{B2, B3, B6}   copia sin límite + entrada no validada + pila ejecutable
{B2, B3, B7}   copia sin límite + entrada no validada + sin ASLR
```

Esto demuestra formalmente que **eliminar una sola causa de cada corte** (por ejemplo,
validar la longitud y activar el canario) reduce el riesgo de forma sustancial, pero la
defensa correcta es en profundidad.

---

## 4. Mecánica física de la corrupción de `RIP`

Un `Stack Frame` x86-64 típico, de menor a mayor dirección:

```text
[ variables locales ][ canary ][ RBP guardado ][ dirección de retorno (RIP) ][ argumentos ]
                                                          ^
                                    strcpy escribe más allá del buffer
```

Secuencia del fallo:

1. `strcpy(destino, origen)` no conoce el tamaño de `destino`.
2. Si `origen` supera la capacidad, se sobrescriben variables locales y el `canary`.
3. Se sobrescribe `RBP`, lo que rompe el `leave`.
4. Se sobrescribe la **dirección de retorno**; al ejecutar `ret`, la CPU salta a la
   dirección elegida por el atacante.
5. Sin NX se ejecuta *shellcode* inyectado; con NX se reutiliza código existente (ROP).

Compuerta AND en acción: si el canario está presente (`G2` falso), el programa aborta en
`__stack_chk_fail` **antes** del `ret`, aunque la escritura haya alcanzado `RIP`.

---

## 5. Mitigaciones de defensa en profundidad

| Medida | Flag / técnica | Compuerta que ataca | Efecto |
|---|---|---|---|
| Validación de longitud | `if (len >= sizeof(destino)) return -2;` | `B3` | Rechaza la entrada antes de copiar. |
| API segura | `snprintf`, `strlcpy`, `memcpy` con `sizeof` | `B2` | Limita la escritura al tamaño del destino. |
| Canario de pila | `-fstack-protector-strong` | `B5` | Detecta la sobrescritura antes del `ret` y aborta. |
| Pila no ejecutable | `-z noexecstack` (NX/DEP) | `B6` | Impide ejecutar *shellcode* en la pila. |
| ASLR | `kernel.randomize_va_space=2` | `B7` | Aleatoriza direcciones; dificulta ROP. |
| Fortificación de libc | `-D_FORTIFY_SOURCE=2` con `-O2` | `B8` | Convierte `strcpy`/`sprintf` en variantes comprobadas. |
| PIE + RELRO | `-fPIE -pie -Wl,-z,relro,-z,now` | `B10` | Aleatoriza el binario y protege la GOT. |
| Pruebas dinámicas | ASan/UBSan, `libFuzzer`, AFL++ | `B9` | Detectan el desbordamiento en CI, no en producción. |

### Ejemplo correcto en C

```c
#include <stdio.h>
#include <string.h>

int autenticar(const char *entrada)
{
    char nombre[64];

    if (entrada == NULL) {
        return -1;
    }
    if (strlen(entrada) >= sizeof(nombre)) {
        return -2; /* entrada demasiado larga: se rechaza, no se trunca en silencio */
    }
    snprintf(nombre, sizeof(nombre), "%s", entrada);
    return 0;
}
```

Compilación endurecida:

```bash
gcc -O2 -Wall -Wextra -Werror \
    -fstack-protector-strong \
    -D_FORTIFY_SOURCE=2 \
    -fPIE -pie \
    -Wl,-z,relro,-z,now \
    -Wl,-z,noexecstack \
    autenticar.c -o autenticar
```

---

## 6. Conclusión para la defensa oral

* El evento tope es el **secuestro de flujo por `RIP` corrupto**, no un simple
  "error del programa".
* La causa inmediata es una **escritura fuera de límites**; la causa raíz es la
  **ausencia de validación de longitud**.
* La compuerta **AND** superior demuestra que la explotación exige escritura **y**
  defensa insuficiente; las compuertas **OR** internas demuestran que una sola vía
  basta para desbordar.
* El *struct padding* del Paso 1.1 no causa el desbordamiento: el padding es un
  problema de **rendimiento y memoria**; el overflow es un problema de **seguridad**.
* La mitigación no es "aumentar el buffer": es **validar el contrato de entrada** y
  **compilar con defensas**.
