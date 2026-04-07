package main

import (
	"flag"
	"fmt"
	"os"
	"time"
)

const version = "1.0.0"

func main() {
	// ── Flags ──────────────────────────────────────────────────────────────────
	var (
		showVersion = flag.Bool("version", false, "Muestra la versión y sale")
		doFetch     = flag.Bool("fetch", false, "Scrapea inversoy.com.ar y genera el CSV")
		doView      = flag.Bool("view", false, "Abre el viewer TUI interactivo")
		ticker      = flag.String("ticker", "", "Busca un ticker específico en el CSV")
		output      = flag.String("output", "", "Exporta resultado a este archivo (usar con --ticker)")
		file        = flag.String("file", defaultCSV, "Archivo CSV a usar (default: "+defaultCSV+")")
		pages       = flag.Int("pages", 25, "Páginas fijas para FixedDiscovery")
		dynamic     = flag.Bool("dynamic", false, "Usar DynamicDiscovery en vez de FixedDiscovery")
		maxPages    = flag.Int("max-pages", 100, "Máximo de páginas para DynamicDiscovery")
		delay       = flag.Int("delay", 300, "Delay entre requests en milisegundos")
	)

	flag.Usage = func() {
		fmt.Printf(`
ontirs v%s — Scraper y viewer de Obligaciones Negociables (inversoy.com.ar)

USO:
  ontirs [flags]

FLAGS:
`, version)
		flag.PrintDefaults()
		fmt.Printf(`
EJEMPLOS:
  ontirs --version
  ontirs --fetch                          # scrapea con FixedDiscovery (25 páginas)
  ontirs --fetch --dynamic                # scrapea con DynamicDiscovery
  ontirs --fetch --pages 50              # FixedDiscovery con 50 páginas
  ontirs --fetch --dynamic --max-pages 200
  ontirs --fetch --file mi_output.csv    # guardar en otro archivo
  ontirs --view                           # viewer interactivo del CSV
  ontirs --view --file otro.csv          # viewer de otro archivo
  ontirs --ticker ARC1O                  # buscar una ON en el CSV
  ontirs --ticker ARC1O --output arc.csv # exportar esa ON a CSV

VIEWER (teclas):
  ↑ ↓ j k     mover cursor
  PgUp PgDn   saltar página
  g / G       ir al inicio / fin
  /           buscar por ticker
  ESC         limpiar búsqueda
  q           salir
`)
	}

	flag.Parse()

	// ── --version ──────────────────────────────────────────────────────────────
	if *showVersion {
		fmt.Printf("ontirs v%s\n", version)
		os.Exit(0)
	}

	// ── --fetch ────────────────────────────────────────────────────────────────
	if *doFetch {
		var strategy DiscoveryStrategy

		if *dynamic {
			fmt.Printf("Estrategia: DynamicDiscovery (max %d páginas)\n", *maxPages)
			d := NewDynamicDiscovery(*maxPages)
			d.Delay = time.Duration(*delay) * time.Millisecond
			strategy = d
		} else {
			fmt.Printf("Estrategia: FixedDiscovery (%d páginas)\n", *pages)
			f := NewFixedDiscovery(*pages)
			f.Delay = time.Duration(*delay) * time.Millisecond
			strategy = f
		}

		fmt.Println("Descubriendo ONs...")
		symbols := strategy.Discover()
		fmt.Printf("Total ONs encontradas: %d\n\n", len(symbols))

		fmt.Println("Scrapeando datos de cada ON...")
		var all []StockField
		for i, s := range symbols {
			fmt.Printf("  [%d/%d] %s\n", i+1, len(symbols), s)
			bonds := scrapeBond(s)
			if len(bonds) == 0 {
				fmt.Printf("         (sin datos)\n")
				continue
			}
			all = append(all, bonds...)
			time.Sleep(time.Duration(*delay) * time.Millisecond)
		}

		outFile := *file
		if err := writeCSV(all, outFile); err != nil {
			fmt.Fprintf(os.Stderr, "Error escribiendo CSV: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("\n✓ Listo: %s (%d instrumentos)\n", outFile, len(symbols))
		return
	}

	// ── --view ─────────────────────────────────────────────────────────────────
	if *doView {
		runViewer(*file)
		return
	}

	// ── --ticker ───────────────────────────────────────────────────────────────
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

		// mostrar en tabla ASCII
		fmt.Printf("\n  Ticker: %s\n", (*ticker))
		fmt.Println("  " + repeatStr("─", 50))
		for _, b := range result {
			fmt.Printf("  %-28s %s\n", b.Name, b.Value)
		}
		fmt.Println("  " + repeatStr("─", 50))

		// exportar si se pidió
		if *output != "" {
			if err := writeCSV(result, *output); err != nil {
				fmt.Fprintf(os.Stderr, "Error exportando: %v\n", err)
				os.Exit(1)
			}
			fmt.Printf("\n✓ Exportado a: %s\n", *output)
		}
		return
	}

	// sin flags → mostrar ayuda
	flag.Usage()
}

func repeatStr(s string, n int) string {
	result := ""
	for i := 0; i < n; i++ {
		result += s
	}
	return result
}

// defaultCSV es el nombre de archivo por defecto
const defaultCSV = "tirs.csv"
