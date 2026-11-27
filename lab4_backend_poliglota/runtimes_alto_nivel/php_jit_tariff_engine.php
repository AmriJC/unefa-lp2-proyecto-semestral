<?php
// ============================================================================
// lab4_backend_poliglota/runtimes_alto_nivel/php_jit_tariff_engine.php
//
// Motor de tarifas TelCo con tipado estricto, Backed Enum, readonly class y
// expresion match. Pensado para PHP 8.3+ con OPcache + Tracing JIT.
//
// Ejecucion:
//   php php_jit_tariff_engine.php
//
// Requisito: PHP 8.3+
// ============================================================================

declare(strict_types=1);

enum TipoRed: string
{
    case QUINTA_GENERACION = '5G';
    case CUARTA_GENERACION = '4G';
    case FIBRA = 'FTTH';
}

enum EstadoLinea: string
{
    case ACTIVA = 'ACTIVA';
    case SUSPENDIDA = 'SUSPENDIDA';
    case CANCELADA = 'CANCELADA';
}

/**
 * Value Object inmutable. readonly class impide mutar sus propiedades
 * despues de la construccion (inmutabilidad verificada por el motor Zend).
 */
final readonly class ResultadoTarifa
{
    public function __construct(
        public string $msisdn,
        public TipoRed $red,
        public int $consumoMb,
        public int $tarifaCentavos,
        public string $detalle,
    ) {
    }

    public function tarifaUsd(): string
    {
        return number_format($this->tarifaCentavos / 100, 2, '.', ',');
    }
}

final class MotorTarifas
{
    private const int CARGO_BASE_5G_CENTAVOS = 25;
    private const int CARGO_BASE_4G_CENTAVOS = 15;
    private const int CARGO_BASE_FIBRA_CENTAVOS = 10;

    /**
     * Calcula la tarifa aplicando match exhaustivo sobre el Backed Enum.
     * match lanza UnhandledMatchError si aparece un caso no cubierto:
     * es preferible fallar ruidosamente a cobrar mal.
     */
    public function calcular(string $msisdn, TipoRed $red, int $consumoMb): ResultadoTarifa
    {
        if (!preg_match('/^\+[1-9]\d{6,14}$/', $msisdn)) {
            throw new InvalidArgumentException("MSISDN viola ITU-T E.164: {$msisdn}");
        }
        if ($consumoMb < 0) {
            throw new InvalidArgumentException('El consumo en MB no puede ser negativo.');
        }

        [$base, $porBloque, $bloqueMb, $detalle] = match ($red) {
            TipoRed::QUINTA_GENERACION => [
                self::CARGO_BASE_5G_CENTAVOS,
                5,
                100,
                'Plan 5G: base + 5 centavos por cada 100 MB',
            ],
            TipoRed::CUARTA_GENERACION => [
                self::CARGO_BASE_4G_CENTAVOS,
                3,
                100,
                'Plan 4G: base + 3 centavos por cada 100 MB',
            ],
            TipoRed::FIBRA => [
                self::CARGO_BASE_FIBRA_CENTAVOS,
                1,
                500,
                'Fibra: base + 1 centavo por cada 500 MB',
            ],
        };

        $bloques = intdiv($consumoMb, $bloqueMb);
        $tarifa = $base + ($bloques * $porBloque);

        return new ResultadoTarifa(
            msisdn: $msisdn,
            red: $red,
            consumoMb: $consumoMb,
            tarifaCentavos: $tarifa,
            detalle: $detalle,
        );
    }
}

function ejecutar(): void
{
    $motor = new MotorTarifas();

    $casos = [
        ['+584144150522', TipoRed::QUINTA_GENERACION, 2048],
        ['+584144150523', TipoRed::CUARTA_GENERACION, 1024],
        ['+584144150524', TipoRed::FIBRA, 5000],
        ['+584144150525', TipoRed::QUINTA_GENERACION, 0],
    ];

    echo "=== PHP 8.3+: MOTOR DE TARIFAS (STRICT TYPES + ENUMS + READONLY) ===\n";
    echo '  PHP version : ' . PHP_VERSION . "\n";
    echo '  OPcache JIT : ' . (function_exists('opcache_get_status') ? 'disponible' : 'no cargado') . "\n\n";

    foreach ($casos as [$msisdn, $red, $consumoMb]) {
        $resultado = $motor->calcular($msisdn, $red, $consumoMb);
        printf(
            "  %-16s | %-5s | %6d MB | %6d centavos | %8s USD | %s\n",
            $resultado->msisdn,
            $resultado->red->value,
            $resultado->consumoMb,
            $resultado->tarifaCentavos,
            $resultado->tarifaUsd(),
            $resultado->detalle,
        );
    }

    // Demostracion de que readonly impide mutar el Value Object.
    $resultado = $motor->calcular('+584144150522', TipoRed::QUINTA_GENERACION, 100);
    try {
        $resultado->tarifaCentavos = 999999; // @phpstan-ignore-line
        echo "\n  [FALLO] readonly no protegio el Value Object.\n";
    } catch (Error $error) {
        echo "\n  [OK] readonly class impide mutar la tarifa: " . $error->getMessage() . "\n";
    }

    // Demostracion de rechazo de dominio.
    try {
        $motor->calcular('0414-invalido', TipoRed::QUINTA_GENERACION, 100);
    } catch (InvalidArgumentException $error) {
        echo '  [OK] Dominio rechazo MSISDN invalido: ' . $error->getMessage() . "\n";
    }
}

ejecutar();
