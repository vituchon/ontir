package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"time"
)

const version = "1.3.0"

func main() {
	var (
		showVersion = flag.Bool("version", false, "Muestra la versión y sale")
		doFetch     = flag.Bool("fetch", false, "Scrapea inversoy.com.ar y genera el CSV (Camino A)")
		doCashflow  = flag.Bool("cashflow", false, "Camino B: calcula TIR desde cupones.\n\tCon --fetch: para todas las ONs descubiertas.\n\tCon --ticker: para un ticker específico standalone.")
		doView      = flag.Bool("view", false, "Abre el viewer TUI interactivo")
		ticker      = flag.String("ticker", "", "Ticker específico. Con --cashflow: calcula TIR standalone. Solo: busca en el CSV.")
		price       = flag.Float64("price", 0, "Precio de compra como decimal del VN (ej: 1.0854). Opcional con --cashflow.")
		vn          = flag.Float64("vn", 10000, "Valor nominal en USD (default: 10000)")
		file        = flag.String("file", defaultCSV, "Archivo CSV (default: "+defaultCSV+")")
		pages       = flag.Int("pages", 25, "Páginas para FixedDiscovery")
		dynamic     = flag.Bool("dynamic", false, "Usar DynamicDiscovery")
		maxPages    = flag.Int("max-pages", 100, "Máximo páginas para DynamicDiscovery")
		delay       = flag.Int("delay", 300, "Delay entre requests en ms")
	)

	flag.Usage = func() {
		fmt.Printf(`
ontir v%s — Scraper y calculadora de TIR para Obligaciones Negociables

USO:
  ontir [flags]

FLAGS:
`, version)
		flag.PrintDefaults()
		fmt.Printf(`
EJEMPLOS:
  ontir --version
  ontir --fetch                              # Camino A: TIR desde inversoy
  ontir --fetch --cashflow                   # Camino A + B: agrega TIR_calculada
  ontir --fetch --cashflow --dynamic
  ontir --fetch --pages 50
  ontir --ticker ARC1O                       # buscar en el CSV
  ontir --cashflow --ticker ARC1O            # Camino B standalone para un ticker
  ontir --cashflow --ticker ARC1O --price 1.0854

VIEWER (teclas):
  ↑ ↓ j k   mover   PgUp/PgDn  página   g/G  inicio/fin   /  buscar   q  salir
`)
	}

	flag.Parse()

	// ── --version ──────────────────────────────────────────────────────────────
	if *showVersion {
		fmt.Printf("ontir v%s\n", version)
		os.Exit(0)
	}

	// ── --fetch ────────────────────────────────────────────────────────────────
	if *doFetch {
		_delay := time.Duration(*delay) * time.Millisecond

		var discoveryStrategy TickerDiscoveryStrategy
		if *dynamic {
			fmt.Printf("Estrategia: DynamicDiscovery (max %d páginas)\n", *maxPages)
			dynamic := NewDynamicDiscovery(*maxPages)
			dynamic.Delay = _delay
			discoveryStrategy = dynamic
		} else {
			fmt.Printf("Estrategia: FixedDiscovery (%d páginas)\n", *pages)
			fixed := NewFixedDiscovery(*pages)
			fixed.Delay = _delay
			discoveryStrategy = fixed
		}

		fmt.Println("Descubriendo ONs...")
		bondTickers := discoveryStrategy.Discover()
		fmt.Printf("Total ONs encontradas: %d\n\n", len(bondTickers))

		mode := "Camino A"
		if *doCashflow {
			mode = "Camino A + B"
		}
		fmt.Printf("%s — scrapeando...\n", mode)

		var allFields []StockField

		for i, bondTicker := range bondTickers {
			fmt.Printf("  [%d/%d] %s", i+1, len(bondTickers), bondTicker)
			// TODO: extract in function to calculate field for a given ticker, for example: func calculatedStockFields(ticker string) []StockField { ... }

			// Camino A: sumario
			fields := scrapeStockFields(bondTicker) // TODO: ejercicio, pensar como se podria combinar dos trabajos independientes, (1) descubrir ON  y  (2) calcular lo datos para una ON. Escenario donde la concurrencia sin duda aportería performance y throughput
			if len(fields) == 0 {
				fmt.Printf(" → sin datos\n")
				continue
			}

			// extraer paridad para usarla como precio en Camino B
			var buyPrice float64
			for _, field := range fields {
				if field.Name == "Paridad" && field.Value != "" {
					var p float64
					fmt.Sscanf(field.Value, "%f%%", &p)
					buyPrice = p / 100
				}
			}

			// Camino B: insertar TIR_calculada justo después de TIR
			if *doCashflow {
				calculatedTirField := calcTIRForTicker(bondTicker, buyPrice, *vn)
				var _fields []StockField // voy copiando campo a campo, y cuando llego a TIR agrego el campo de TIR_CALCUDADA
				for _, field := range fields {
					_fields = append(_fields, field)
					if field.Name == "TIR" {
						if calculatedTirField != nil {
							_fields = append(_fields, *calculatedTirField)
							fmt.Printf(" → TIR_calculada: %s\n", calculatedTirField.Value)
						} else {
							fmt.Printf(" → TIR_calculada: no disponible\n")
						}
					}
				}
				fields = _fields
			} else {
				fmt.Printf("\n")
			}

			allFields = append(allFields, fields...)
		}

		outFile := *file
		if err := writeCSV(allFields, outFile); err != nil {
			fmt.Fprintf(os.Stderr, "Error escribiendo CSV: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("\n✓ Listo [%s]: %s (%d instrumentos)\n", mode, outFile, len(bondTickers))
		return
	}

	// ── --view ─────────────────────────────────────────────────────────────────
	if *doView {
		runViewer(*file)
		return
	}

	// ── --cashflow --ticker TICKER (Camino B standalone) ───────────────────────
	if *doCashflow {
		if *ticker == "" {
			fmt.Fprintf(os.Stderr, "Usá --ticker para especificar el instrumento. Ej: --cashflow --ticker ARC1O\n")
			os.Exit(1)
		}

		bondTicker := *ticker
		buyPrice := *price

		// si no se pasó --price, buscar Paridad en el CSV
		if buyPrice == 0 {
			bonds, err := readCSV(*file)
			if err == nil {
				for _, b := range bonds {
					if b.Ticker == bondTicker && b.Name == "Paridad" {
						var p float64
						fmt.Sscanf(b.Value, "%f%%", &p)
						if p > 0 {
							buyPrice = p / 100
							fmt.Printf("Precio tomado del CSV (Paridad): %.4f\n", buyPrice)
						}
					}
				}
			}
		}
		if buyPrice == 0 {
			fmt.Fprintf(os.Stderr, "No se encontró precio para %s. Usá --price 1.0854\n", bondTicker)
			os.Exit(1)
		}

		runCashflow(bondTicker, buyPrice, *vn)
		return
	}

	// ── --ticker solo (buscar en CSV) ──────────────────────────────────────────
	if *ticker != "" {
		bonds, err := readCSV(*file)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error leyendo %s: %v\n", *file, err)
			os.Exit(1)
		}
		result := filterByTicker(bonds, *ticker)
		if len(result) == 0 {
			fmt.Fprintf(os.Stderr, "Ticker %q no encontrado en %s\n", *ticker, *file)
			os.Exit(1)
		}
		fmt.Printf("\n  Ticker: %s\n", *ticker)
		fmt.Println("  " + repeatStr("─", 50))
		for _, b := range result {
			fmt.Printf("  %-28s %s\n", b.Name, b.Value)
		}
		fmt.Println("  " + repeatStr("─", 50))
		return
	}

	flag.Usage()
}

// calcTIRForTicker scrapea los cupones y calcula la TIR.
// Devuelve nil si no se puede calcular (sin cupones, NaN, Inf, valor absurdo).
func calcTIRForTicker(bondTicker string, buyPrice float64, vn float64) *StockField {
	if buyPrice == 0 {
		buyPrice = 1.0
	}
	entries, err := FetchCashflowEntries(bondTicker)
	if err != nil || len(entries) == 0 {
		return nil
	}
	tir, err := CalcXIRR(entries, time.Now().Truncate(24*time.Hour), buyPrice, vn)
	if err != nil || math.IsNaN(tir) || math.IsInf(tir, 0) || math.Abs(tir) > 100 {
		return nil
	}
	return &StockField{
		Ticker: bondTicker,
		Name:   "TIR_calculada",
		Value:  fmt.Sprintf("%.2f%%", tir*100),
	}
}

// runCashflow es el punto de entrada del Camino B standalone.
func runCashflow(bondTicker string, price float64, vn float64) {
	fmt.Printf("Scrapeando cupones de %s...\n", bondTicker)
	entries, err := FetchCashflowEntries(bondTicker)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
	tir, err := CalcXIRR(entries, time.Now().Truncate(24*time.Hour), price, vn)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error calculando TIR: %v\n", err)
		os.Exit(1)
	}
	PrintCashflowTable(bondTicker, entries, tir, price, vn)
}

func repeatStr(s string, n int) string {
	r := ""
	for i := 0; i < n; i++ {
		r += s
	}
	return r
}

const defaultCSV = "tirs.csv"
