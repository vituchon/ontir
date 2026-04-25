# ontir

> Scraper y calculadora de TIR (XIRR) para **Obligaciones Negociables**
> argentinas, con viewer TUI interactivo.

CLI escrito en Go que descubre ONs listadas en
[inversoy.com.ar](https://www.inversoy.com.ar), scrapea su metadata y
flujo de cupones, y calcula la TIR anualizada vía Newton-Raphson
(equivalente a `XIRR` de Excel).

## Características

- **Descubrimiento de tickers** con dos estrategias: páginas fijas o
  detección dinámica que corta cuando el sitio empieza a reciclar
  contenido.
- **Camino A**: scraping del sumario por bono (TIR de mercado, paridad,
  fechas, tipo).
- **Camino B**: cálculo de TIR propia desde el flujo de cupones.
  Combinable con `--fetch` o standalone para un solo ticker.
- **Viewer TUI** con colores según el rango de TIR, búsqueda incremental
  y navegación vim-style sobre el CSV de salida.
- **Output Excel-friendly**: fechas en ISO 8601, porcentajes formateados.

## Requisitos

- Go 1.19 o superior.

## Instalación

```bash
git clone https://github.com/vituchon/ontir.git
cd ontir
go build -o ontir
```

## Uso

```bash
# Scrapear todas las ONs (Camino A) → tirs.csv
./ontir --fetch

# Scrapear + calcular TIR_calculada desde cupones (Camino A + B)
./ontir --fetch --cashflow

# Descubrimiento dinámico (corta cuando inversoy recicla páginas)
./ontir --fetch --dynamic

# TIR standalone para un ticker
./ontir --cashflow --ticker ARC1O
./ontir --cashflow --ticker ARC1O --price 1.0854 --vn 100000

# Buscar un ticker en el CSV
./ontir --ticker ARC1O

# Viewer interactivo
./ontir --view
```

Para ver todos los flags disponibles: `./ontir --help`.

## Glosario

- **Camino A** (`--fetch`): scrapear el sumario de cada ON desde
  inversoy (TIR de mercado, paridad, fechas, tipo).
- **Camino B** (`--cashflow`): calcular la TIR desde el flujo de
  cupones propio de la ON usando XIRR (Newton-Raphson). Puede correr
  standalone (`--ticker`) o combinado con `--fetch`.
- **TIR**: tasa interna de retorno publicada por inversoy.
- **TIR_calculada**: TIR computada por `ontir` aplicando XIRR sobre los
  cupones (con la paridad del CSV como precio de compra, salvo que se
  pase `--price` explícitamente).
- **Paridad**: precio del bono como porcentaje del valor nominal.
- **VN**: valor nominal del bono (default 10000 USD).

## Viewer — atajos de teclado

| Tecla                | Acción                          |
|----------------------|---------------------------------|
| `↑` `↓` / `j` `k`    | Mover cursor                    |
| `PgUp` / `PgDn`      | Página anterior / siguiente     |
| `g` / `G`            | Ir al inicio / fin              |
| `/`                  | Activar búsqueda                |
| `Esc`                | Limpiar búsqueda                |
| `q`                  | Salir                           |

## Estructura del proyecto

```
.
├── main.go        # CLI y orquestación
├── scraper.go     # Scraping HTML del sumario
├── discovery.go   # Estrategias de descubrimiento de tickers
├── cashflow.go    # Parser de cupones + XIRR (Newton-Raphson)
├── csv.go         # Lectura y escritura del CSV
├── viewer.go      # TUI interactivo
└── REVIEW.md      # Revisión del proyecto y roadmap de mejoras
```

## Notas

- El scraping depende de la estructura HTML actual de inversoy.com.ar.
  Cambios en el sitio pueden romper el parseo.
- La TIR se calcula tomando como fecha de compra el día de ejecución y
  filtrando solo cupones futuros.
- El delay entre requests es 300 ms por default para no castigar al
  servidor; ajustable con `--delay`.

## Versión

`v1.3.0`
