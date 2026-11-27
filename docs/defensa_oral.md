# Banco de preguntas para la defensa oral

**Lenguaje de Programación II — UNEFA 05S-2629-D1**
Documento de apoyo. Las respuestas están resumidas: en la defensa hay que
explicarlas con el código propio y, cuando aplique, con la salida real de la
consola.

---

## Parte I — 1.er corte

### Laboratorio 1: memoria, padding y complejidad

**1. ¿Por qué `CDR_Desalineado` mide 32 bytes si sus campos suman 17?**
Por la **alineación natural**. Cada tipo debe empezar en una dirección múltiplo
de su tamaño: `uint64_t` en múltiplo de 8, `uint32_t` en múltiplo de 4,
`uint16_t` en múltiplo de 2. El compilador inserta bytes de relleno (*padding*)
entre campos y al final (*tail padding*) para que un arreglo de estructuras
mantenga la alineación. Resultado: 1 + 7 + 8 + 1 + 3 + 4 + 1 + 1 + 2 + 4 = 32.

**2. ¿Cuál es el orden óptimo y cuánto se ahorra?**
Ordenar de mayor a menor alineación: `uint64_t`, `uint32_t`, `uint16_t`,
`char`, `char`, `char`. Queda en 24 bytes. Ahorro: 8 bytes por registro (25 %).
Para 10.000.000 de registros: 320 MB → 240 MB, es decir **80 MB menos**.

**3. ¿La estructura optimizada mete más registros por línea de caché?**
No. `64/32 = 2` y `64/24 = 2`. Ambas caben 2 por línea. La ganancia está en el
**ancho de banda y la RAM**, no en un salto de 2 a 3 registros. Hay que ser
honesto con eso en la defensa.

**4. ¿Padding y buffer overflow son lo mismo?**
No. El padding es un problema de **rendimiento y memoria** (bytes invisibles que
desperdician caché). El overflow es un problema de **seguridad**: una escritura
fuera de los límites del buffer que puede sobrescribir `RIP`. Se relacionan solo
en que ambos nacen del diseño de memoria de bajo nivel.

**5. ¿Qué demuestra `moved to heap: s`?**
Que el *Escape Analysis* del compilador probó que la variable local `s` sigue
siendo referenciada después de que su frame desaparezca (porque se retorna
`&s`). Para evitar un *dangling pointer*, mueve la variable al Heap y la gestiona
el GC. En `CrearEnStackPorValor`, como se retorna una copia, imprime
`s does not escape` y la variable se queda en el Stack.

**6. ¿Por qué la búsqueda en mapa es `O(1)` y la lineal `O(n)`?**
La lineal compara hasta encontrar el elemento: en promedio `n/2` comparaciones,
y en el peor caso `n`. El mapa calcula un *hash* de la clave, lo reduce a un
bucket y accede directamente: coste promedio constante. En el peor caso
patológico (todas las claves colisionan) el mapa degenera a `O(n)`, pero Go
mitiga con *buckets* y *overflow buckets*.

**7. ¿Qué es la compuerta OR del FTA?**
El evento tope (RIP corrupto) ocurre si hay una escritura fuera de límites **o**
si las defensas fallan. Basta una causa para materializar el fallo; por eso la
probabilidad no es el producto de todas las causas básicas. Si se modelara como
AND, el fallo sería casi imposible, lo que contradice la realidad.

**8. ¿Cómo se mitiga un buffer overflow?**
Validando la longitud antes de copiar (`strlen < sizeof`) y usando APIs seguras
(`snprintf`, `strncpy`). A nivel de compilador/SO: `-fstack-protector-strong`,
`-D_FORTIFY_SOURCE=2`, `-fPIE -pie`, `-Wl,-z,relro,-z,now`, pila no ejecutable,
ASLR y fuzzing en CI.

---

### Laboratorio 2: arquitectura hexagonal e idempotencia

**9. ¿Por qué la inestabilidad del dominio es `I = 0`?**
`I = Ce / (Ca + Ce)`, donde `Ce` son dependencias salientes y `Ca` entrantes.
El paquete `domain` no importa ningún paquete interno ni framework: solo la
biblioteca estándar. Por tanto `Ce = 0` e `I = 0`: es el núcleo más estable y
no depende de nadie.

**10. ¿Qué es un puerto y qué es un adaptador?**
Un **puerto** es una interfaz que expresa una necesidad del dominio/aplicación
(`RepositorioTransacciones`, `PasarelaPagoBancaria`). Un **adaptador** es una
implementación concreta (memoria, PostgreSQL, HTTP, gRPC). El caso de uso
depende de la interfaz (DIP); el *Composition Root* (`main.go`) decide qué
adaptador inyectar.

**11. ¿Por qué `PUT` es idempotente y `POST` no?**
Según RFC 7231 §4.2.2, `PUT` reemplaza el recurso identificado por la URI: repetir
la misma petición produce el mismo estado final, `f(f(x)) = f(x)`. `POST` crea un
subrecurso nuevo cada vez, por lo que dos envíos pueden crear dos recursos. Para
hacerlo seguro se exige `Idempotency-Key` y el servidor devuelve la respuesta
original si la llave ya fue procesada.

**12. ¿Dónde se guarda la idempotencia en memoria y cómo se garantiza la
concurrencia?**
En dos mapas (`porID`, `porIdempotencia`) protegidos por `sync.RWMutex`. La
lectura usa `RLock` y la escritura `Lock`. En PostgreSQL se materializa con una
columna `idempotency_key UUID NOT NULL UNIQUE`.

**13. ¿Qué pasa si dos peticiones con la misma llave llegan al mismo tiempo?**
En el adaptador en memoria, la segunda espera el `Lock` y, al entrar, encuentra
la transacción ya guardada. En producción, la restricción `UNIQUE` hace que una
de las dos falle con violación de unicidad; el caso de uso la trata como
reintento y devuelve `200`. Para evitarlo desde el inicio se puede usar
`INSERT ... ON CONFLICT DO NOTHING RETURNING` o un bloqueo por llave.

**14. ¿Por qué los montos son `int64` y no `float64`?**
IEEE 754 no representa exactamente todos los decimales (por ejemplo `0.1`). Sumar
centavos en coma flotante acumula error y puede descuadrar una conciliación
financiera. Con enteros, la aritmética es exacta. Se formatea a decimal solo en
la capa de presentación.

**15. ¿Qué diferencia hay entre `409 Conflict` y `422`?**
`409` indica un conflicto con el estado actual del recurso (por ejemplo, el mismo
`id` con otra `Idempotency-Key`). `422` indica que la sintaxis es válida pero el
contenido viola una regla de negocio (MSISDN inválido, monto no positivo).

---

### Laboratorio 3: React 19 vs Svelte 5

**16. ¿Por qué 16,67 ms y 8,33 ms?**
`1000 ms / 60 = 16,666… ms` y `1000 ms / 120 = 8,333… ms`. Es el tiempo máximo
para producir un cuadro. Si el trabajo del hilo principal supera ese presupuesto,
el navegador no puede pintar a la frecuencia objetivo y se percibe *jank*.

**17. ¿Qué es el Virtual DOM y qué coste tiene?**
Es una representación en memoria del árbol de UI. Ante un cambio, React genera
un nuevo árbol de elementos, lo compara con el anterior (*reconciliation*) y
aplica el mínimo de mutaciones al DOM real. El coste es `O(k)` sobre el subárbol
re-renderizado, más la memoria de mantener dos árboles Fiber.

**18. ¿Qué son las Runes de Svelte 5?**
Primitivas reactivas compiladas: `$state` (signal), `$derived` (nodo calculado
del DAG) y `$effect` (efecto con *teardown*). El compilador AOT traduce cada
lectura/escritura a una actualización directa del nodo DOM, sin VDOM. Mutar
`packets[i].latencyMs` actualiza solo ese nodo.

**19. ¿Por qué `useMemo` no elimina el coste de React?**
Porque memoriza el **cálculo derivado**, no la reconciliación. El componente
sigue re-ejecutándose y Fiber sigue comparando el subárbol. `useMemo` evita
recalcular los agregados, pero no el *diffing*.

**20. ¿Por qué `transform` es mejor que `width` para la barra?**
`width` cambia la geometría y dispara **Layout (Reflow)** y **Paint**. `transform`
se resuelve en el **compositor GPU** y no afecta el layout del documento. Con
`will-change: transform` la capa se promueve a textura y la animación es barata.

**21. ¿Qué mide INP?**
*Interaction to Next Paint*: el tiempo desde que el usuario interactúa hasta que
el siguiente cuadro refleja la respuesta. Mide la capacidad de respuesta del hilo
principal; un INP alto indica que el JS bloquea la interacción.

---

### Laboratorio 4: motor poliglota

**22. ¿Qué garantiza el Borrow Checker de Rust?**
En tiempo de compilación: o muchos lectores inmutables, o un único escritor
mutable, nunca ambos. También impide referencias que sobrevivan a sus datos
(*lifetimes*). Eso elimina *data races* y *use-after-free* sin GC. `Arc<Mutex<T>>`
resuelve la propiedad compartida entre hilos, pero la seguridad de los datos la
impone el compilador.

**23. ¿Por qué `AlertaFraude<'a>` no clona strings?**
Porque guarda `&'a str`, es decir, *slices* que apuntan a la memoria del lote
original. El *lifetime* `'a` garantiza que el lote vive al menos tanto como las
alertas. Copiar 40.000 strings al Heap sería `O(n)` en memoria y en tiempo.

**24. ¿Cómo evita Go los data races en el worker pool?**
Cada goroutine escribe en su propio slice de resultados; los contadores son
`atomic.Int64`; el canal `results` lo cierra un único goroutine después de
`wg.Wait()`; y el colector es el único dueño del slice final. `go run -race`
instrumenta los accesos y reporta cualquier carrera.

**25. ¿Qué significa que un canal sea `<-chan` o `chan<-`?**
Es direccionalidad en el tipo: `<-chan T` solo permite recibir y `chan<- T` solo
permite enviar. El compilador impide que un worker escriba en `jobs` o lea de
`results`, lo que documenta y refuerza el contrato de propiedad.

**26. ¿Por qué Node necesita `worker_threads` para PBKDF2?**
Porque Node ejecuta JavaScript en un solo hilo (Event Loop de libuv). Un cálculo
CPU-bound bloquea ese hilo y congela timers, I/O y peticiones. `worker_threads`
crea un V8 aislado con su propio Event Loop; el hilo principal sigue atendiendo
eventos y recibe el resultado por `postMessage`.

**27. ¿Por qué `asyncio` no acelera CPU-bound?**
Porque es concurrencia cooperativa en **un solo hilo**: el GIL impide ejecutar
bytecode Python en paralelo. `asyncio.gather` solapa **esperas de I/O**, no
cálculo. Para CPU puro se usa `multiprocessing` o una extensión nativa.

**28. ¿Qué aporta PHP 8.3 con `readonly class`, enums y `match`?**
`readonly` hace inmutables las propiedades (el motor Zend lanza `Error` si se
intenta mutar), los *Backed Enums* modelan dominios finitos y `match` es
exhaustivo: si falta un caso lanza `UnhandledMatchError`, lo que evita cobrar
mal por un valor inesperado. El JIT acelera bucles calientes.

---

## Parte II — 2.º corte

### Laboratorio 5: DDD, gRPC, resiliencia y saga

**29. ¿Qué es un agregado y cuál es su raíz?**
Un *cluster* de entidades y value objects que se tratan como una unidad de
consistencia. La raíz (`Suscripcion5G`) es el único punto de entrada: nadie muta
sus partes internas directamente. Las invariantes se protegen dentro de la raíz
y cada cambio emite un evento de dominio.

**30. ¿Por qué `Dinero` es un Value Object y no una entidad?**
Porque no tiene identidad propia: dos `Dinero` con el mismo monto y moneda son
intercambiables. Se compara por valor y es inmutable: `Sumar`/`Restar` retornan
una nueva instancia, nunca mutan la original.

**31. ¿Cómo funciona el Circuit Breaker?**
Tres estados: `CLOSED` deja pasar y cuenta fallos; al llegar al umbral pasa a
`OPEN` y falla rápido sin llamar al servicio; tras el *cooldown* pasa a
`HALF-OPEN` y permite una sonda. Si la sonda funciona vuelve a `CLOSED`; si falla,
vuelve a `OPEN`. Se protege con `sync.Mutex` porque el estado es compartido.

**32. ¿Por qué Full Jitter y no backoff fijo?**
Con backoff fijo, todos los clientes que fallan al mismo tiempo reintentan al
mismo tiempo (*thundering herd*). Full Jitter elige un retardo uniforme entre 0 y
`min(T_max, T_base·2^k)`, dispersa los reintentos y suaviza la carga.

**33. ¿En qué orden se compensa una saga y por qué?**
En orden **inverso** al de ejecución. Si falla `T3`, primero `C2` (revertir QoS)
y después `C1` (reembolsar). Compensar en orden directo dejaría el sistema en un
estado intermedio inconsistente (por ejemplo, saldo reembolsado con cuota aún
reservada).

**34. ¿Qué pasa si la compensación falla?**
La saga queda en un estado que requiere intervención: se reintenta con la misma
llave de idempotencia, se registra en una tabla de compensaciones pendientes y se
alerta. La consistencia es **eventual**, no instantánea; el sistema no debe
prometer atomicidad distribuida fuerte sin 2PC.

**35. ¿Por qué gRPC y no REST para el OCS?**
gRPC usa HTTP/2 (multiplexación, HPACK), Protobuf binario (menos bytes que JSON)
y *streaming* bidireccional. Para telemetría de alta frecuencia y latencia baja,
el ahorro de serialización y el streaming son decisivos. REST/JSON sigue siendo
mejor para clientes públicos.

**36. ¿Por qué `int64` en el `.proto` y no `double`?**
Mismo argumento FinTech: `double` es IEEE 754 y pierde exactitud. `int64` en
centavos es exacto y cabe en Varint. Los tags `1..15` usan 1 byte de cabecera.

---

### Laboratorio 6: PostgreSQL, BCNF y MVCC

**37. Demuestre que `abonados_bcnf` está en BCNF.**
BCNF exige que para toda dependencia funcional no trivial `X → Y`, `X` sea
superclave. En la tabla: `id_abonado` es PK; `msisdn` es `UNIQUE NOT NULL` y
`imsi` es `UNIQUE NOT NULL`, así que ambos son superclaves. `codigo_plan` no
determina ningún atributo no primo dentro de la tabla (el nombre y la renta viven
en `catalogo_planes_bcnf`). Por tanto no hay dependencias transitivas ni
parciales: está en BCNF.

**38. ¿Qué anomalías eliminó la descomposición?**
- **Inserción:** antes no se podía crear un plan sin abonados; ahora sí, en el
  catálogo.
- **Actualización:** cambiar el precio de un plan tocaba 500.000 filas; ahora una.
- **Borrado:** dar de baja al último abonado borraba el plan; ahora el catálogo
  persiste.

**39. ¿Qué son `ctid`, `xmin` y `xmax`?**
`ctid` es la ubicación física de la versión de la tupla (página, offset).
`xmin` es el XID de la transacción que la creó; `xmax` es el XID de la que la
borró o actualizó (0 si sigue vigente). Son columnas de sistema que revelan el
MVCC.

**40. ¿Por qué `UPDATE` no modifica la tupla en sitio?**
Porque otras transacciones pueden estar leyendo la versión anterior. PostgreSQL
crea una **nueva versión** con un `xmin` nuevo y marca la vieja con `xmax`. Las
lecturas usan su *snapshot* para decidir qué versión es visible. `VACUUM` limpia
las versiones muertas.

**41. ¿Qué diferencia hay entre `Seq Scan`, `Bitmap Index Scan` e `Index Only
Scan`?**
`Seq Scan` lee toda la tabla. `Bitmap Index Scan` consulta el índice, construye
un mapa de bits de páginas y luego visita el Heap en orden físico (bueno para
selectividad media). `Index Only Scan` responde solo con el índice si todas las
columnas están en él y el *Visibility Map* indica que las páginas son visibles
(`Heap Fetches: 0`).

**42. ¿Cuándo GIN y cuándo BRIN?**
GIN para búsquedas de contención en JSONB, arreglos o texto completo: invierte
clave/valor a `ctid`. BRIN para columnas correlacionadas físicamente con el orden
de inserción (series temporales): guarda `MIN`/`MAX` por rango de páginas y ocupa
muy poco, pero produce falsos positivos si no hay correlación.

**43. ¿Por qué `jsonb_path_ops` y no `jsonb_ops`?**
`jsonb_path_ops` indexa *hashes* de rutas completas, es más compacto y acelera
`@>` (contención). `jsonb_ops` indexa cada clave y valor por separado, permite
más operadores (`?`, `?|`, `?&`) pero ocupa más. Para el patrón de consulta del
laboratorio, `jsonb_path_ops` es la elección correcta.

**44. ¿Qué es `FOR UPDATE SKIP LOCKED`?**
`FOR UPDATE` bloquea las filas seleccionadas. `SKIP LOCKED` omite las que ya
están bloqueadas por otra transacción, en lugar de esperar. Es la base de las
colas en PostgreSQL: N workers reclaman lotes distintos sin contención.

---

### Laboratorio 7: ScyllaDB y modelado CQL

**45. ¿Por qué `bucket_fecha` está en la partition key?**
Porque sin él, todos los CDR de un abonado caerían en una sola partición que
crece indefinidamente (*wide partition*), degradando lecturas y compactación. El
bucket diario acota la partición a 24 h de tráfico y distribuye la carga. Es
*time-bucketing*.

**46. ¿Por qué `timestamp_evento` es clustering key y no partition key?**
Porque dentro de una partición las clustering keys ordenan físicamente las filas
y permiten *range scans* (`>=` / `<=`). Si estuviera en la partition key, cada
timestamp sería una partición distinta y no se podrían hacer rangos eficientes.

**47. ¿Qué hace TWCS?**
*TimeWindowCompactionStrategy* agrupa las SSTables por ventana temporal y
compacta solo dentro de la misma ventana. Es ideal para series temporales
inmutables con TTL: los datos viejos se descartan completos, sin reescribir los
nuevos.

**48. Explique `R + W > N`.**
Con `N = 3`, `W = 2`, `R = 2`: `2 + 2 = 4 > 3`. Cualquier conjunto de 2 réplicas
de lectura y 2 de escritura debe intersectarse en al menos 1 réplica (principio
del palomar), y esa réplica tiene el valor con el *timestamp* más reciente. Eso
da consistencia fuerte configurable con `LOCAL_QUORUM`.

**49. ¿Qué es *token-aware* y por qué importa?**
El driver calcula el token Murmur3 de la partition key y envía la petición
directamente a la réplica primaria, en lugar de a un coordinador aleatorio. Evita
un salto de red y reduce la latencia P99.

**50. ¿Por qué el benchmark mide P50, P95 y P99 y no solo el promedio?**
El promedio oculta la cola. En un SLA de telecomunicaciones importa el peor 1 %
de los usuarios: un P99 alto indica *tail latency* (GC, compactación, nodo lento)
que el promedio no revela.

---

### Laboratorio 8: Outbox y CQRS

**51. ¿Qué es el problema del Dual-Write?**
Escribir en dos sistemas (PostgreSQL y ScyllaDB) sin una transacción común. Si la
segunda escritura falla, los sistemas quedan inconsistentes: saldo debitado sin
CDR, o CDR sin débito. No hay `ROLLBACK` que abarque ambos motores.

**52. ¿Cómo lo resuelve el Transactional Outbox?**
El evento se inserta en `outbox_events` dentro de la **misma transacción ACID**
que muta el agregado. O se confirman las dos cosas, o ninguna. Un worker lee el
outbox y proyecta el evento a ScyllaDB. La consistencia entre ambos es eventual.

**53. ¿Por qué no usar 2PC?**
Porque exige coordinador, bloqueos distribuidos y que ambos motores lo soporten;
ScyllaDB no ofrece 2PC. Añade latencia y puntos de fallo. El Outbox cambia
atomicidad distribuida por **atomicidad local + reintentos idempotentes**.

**54. ¿La entrega es exactly-once?**
No. Es **at-least-once**: si el worker cae después de escribir en ScyllaDB pero
antes de marcar `PROCESSED`, el evento se reprocesa. La idempotencia se logra con
la PK determinista `(msisdn, bucket_fecha, timestamp_evento, id_cdr)`: el
reintento es un *upsert* sobre la misma fila, no un duplicado lógico.

**55. ¿Por qué marcar `PROCESSED` solo después del acuse de ScyllaDB?**
Porque si se marca antes y la escritura falla, el evento se pierde. El orden
correcto es: proyectar → confirmar → marcar. Si se cae en medio, el evento sigue
`PROCESSING`/`PENDING` y se reintenta.

**56. ¿Qué pasa con las filas que quedan en `PROCESSING` si un worker muere?**
Se necesita un *reaper*: un job que devuelva a `PENDING` las filas con
`status='PROCESSING'` y `updated_at` antiguo (por ejemplo, más de 5 minutos). Sin
él, quedarían bloqueadas lógicamente. Es una mejora obligatoria en producción.

**57. ¿Por qué `LIMIT 50` y no 1 o 10.000?**
Un lote demasiado pequeño multiplica los viajes a la base; uno demasiado grande
bloquea filas mucho tiempo y desbalancea a los workers. 50 es un compromiso:
amortiza el costo de la transacción sin retener bloqueos excesivos.

**58. ¿Cómo se garantiza que dos workers no procesen el mismo evento?**
Con `FOR UPDATE SKIP LOCKED` y marcando `PROCESSING` en la misma transacción en
que se reclaman las filas. El segundo worker ni siquiera ve esas filas: las salta.

---

## Preguntas transversales

**59. ¿Por qué todos los montos están en centavos?**
Exactitud. `int64` evita el error de IEEE 754 y permite sumar/restar sin perder
precisión. El formato decimal es solo de presentación.

**60. ¿Qué es la consistencia eventual y por qué es aceptable aquí?**
Es aceptable porque el sistema tolera que la proyección CQRS llegue unos
milisegundos después. El lado de comandos (saldo) es fuertemente consistente
(ACID); el lado de consultas (CDR en Scylla) converge. Para el negocio, es mejor
tener disponible el saldo exacto y un CDR con retraso mínimo que bloquear todo el
sistema esperando una transacción distribuida.

**61. ¿Qué se puede mejorar en este proyecto?**
- Reaper de filas `PROCESSING` huérfanas.
- Métricas Prometheus y trazas OpenTelemetry.
- Pruebas unitarias con `go test` y `-race` en CI.
- `go.sum` versionado y builds reproducibles.
- Migraciones con `golang-migrate` en lugar de scripts manuales.
- Autenticación TLS/mTLS en gRPC y ScyllaDB.
- Deduplicación exacta con `event_id` en ScyllaDB si se requiere *effectively-once*.

**62. ¿Cómo se demuestra que no hay data races?**
`go run -race` en los laboratorios 4, 5, 7 y 8. El detector instrumenta accesos a
memoria y reporta carreras con la pila de ambas goroutines. En Rust, el
compilador las impide; no hace falta detector en tiempo de ejecución.
