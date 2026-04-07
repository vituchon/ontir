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
		output      = flag.String("output", "", "Exporta resultado a este archivo (con --ticker)")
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
  ontir --ticker ARC1O --output arc.csv      # exportar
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
		delayDur := time.Duration(*delay) * time.Millisecond

		var strategy DiscoveryStrategy
		if *dynamic {
			fmt.Printf("Estrategia: DynamicDiscovery (max %d páginas)\n", *maxPages)
			d := NewDynamicDiscovery(*maxPages)
			d.Delay = delayDur
			strategy = d
		} else {
			fmt.Printf("Estrategia: FixedDiscovery (%d páginas)\n", *pages)
			f := NewFixedDiscovery(*pages)
			f.Delay = delayDur
			strategy = f
		}

		fmt.Println("Descubriendo ONs...")
		symbols := strategy.Discover()
		fmt.Printf("Total ONs encontradas: %d\n\n", len(symbols))

		mode := "Camino A"
		if *doCashflow {
			mode = "Camino A + B"
		}
		fmt.Printf("%s — scrapeando...\n", mode)

		var all []StockField

		for i, bondTicker := range symbols {
			fmt.Printf("  [%d/%d] %s", i+1, len(symbols), bondTicker)

			// Camino A: sumario
			fields := scrapeStockField(bondTicker)
			if len(fields) == 0 {
				fmt.Printf(" → sin datos\n")
				time.Sleep(delayDur)
				continue
			}

			// extraer paridad para usarla como precio en Camino B
			var buyPrice float64
			for _, f := range fields {
				if f.Name == "Paridad" && f.Value != "" {
					var p float64
					fmt.Sscanf(f.Value, "%f%%", &p)
					buyPrice = p / 100
				}
			}

			// Camino B: insertar TIR_calculada justo después de TIR
			if *doCashflow {
				tirCalc := calcTIRForTicker(bondTicker, buyPrice, *vn)
				var enriched []StockField
				for _, f := range fields {
					enriched = append(enriched, f)
					if f.Name == "TIR" {
						if tirCalc != nil {
							enriched = append(enriched, *tirCalc)
							fmt.Printf(" → TIR_calculada: %s\n", tirCalc.Value)
						} else {
							fmt.Printf(" → TIR_calculada: no disponible\n")
						}
					}
				}
				fields = enriched
			} else {
				fmt.Printf("\n")
			}

			all = append(all, fields...)
			time.Sleep(delayDur)
		}

		outFile := *file
		if err := writeCSV(all, outFile); err != nil {
			fmt.Fprintf(os.Stderr, "Error escribiendo CSV: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("\n✓ Listo [%s]: %s (%d instrumentos)\n", mode, outFile, len(symbols))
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
					if b.Symbol == bondTicker && b.Name == "Paridad" {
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
		if *output != "" {
			if err := writeCSV(result, *output); err != nil {
				fmt.Fprintf(os.Stderr, "Error exportando: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("\n✓ Exportado a: %s\n", *output)
		}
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
	entries, err := FetchCashflows(bondTicker)
	if err != nil || len(entries) == 0 {
		return nil
	}
	tir, err := CalcXIRR(entries, time.Now().Truncate(24*time.Hour), buyPrice, vn)
	if err != nil || math.IsNaN(tir) || math.IsInf(tir, 0) || math.Abs(tir) > 100 {
		return nil
	}
	return &StockField{
		Symbol: bondTicker,
		Name:   "TIR_calculada",
		Value:  fmt.Sprintf("%.2f%%", tir*100),
	}
}

// runCashflow es el punto de entrada del Camino B standalone.
func runCashflow(bondTicker string, price float64, vn float64) {
	fmt.Printf("Scrapeando cupones de %s...\n", bondTicker)
	entries, err := FetchCashflows(bondTicker)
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