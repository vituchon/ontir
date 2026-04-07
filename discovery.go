package main

import (
	"fmt"
	"time"
)

// DiscoveryStrategy es la interfaz del patrón Strategy.
// Cada implementación decide cómo y cuándo dejar de paginar.
type TickerDiscoveryStrategy interface {
	Discover() []string
	Name() string
}

// ── FixedDiscovery ────────────────────────────────────────────────────────────
// Recorre exactamente N páginas, sin importar si el contenido se repite.
// Simple, predecible, igual al comportamiento original del programa.

type FixedTickerDiscovery struct {
	Pages int
	Delay time.Duration
}

func NewFixedDiscovery(pages int) *FixedTickerDiscovery {
	return &FixedTickerDiscovery{Pages: pages, Delay: 300 * time.Millisecond}
}

func (f *FixedTickerDiscovery) Name() string {
	return fmt.Sprintf("FixedDiscovery(%d páginas)", f.Pages)
}

func (f *FixedTickerDiscovery) Discover() []string {
	seen := map[string]bool{}
	var symbols []string

	for i := 1; i <= f.Pages; i++ {
		fmt.Printf("  [Fixed] Página %d/%d...\n", i, f.Pages)
		pageSymbols := extractSymbolsFromPage(i)

		for _, bondTicker := range pageSymbols {
			if !seen[bondTicker] {
				seen[bondTicker] = true
				symbols = append(symbols, bondTicker)
			}
		}
		time.Sleep(f.Delay)
	}
	return symbols
}

// ── DynamicDiscovery ──────────────────────────────────────────────────────────
// Pagina hasta detectar que el sitio recicla contenido.
//
// inversoy.com.ar no devuelve 404 al sobrepasar el límite de páginas —
// en cambio devuelve tickers que ya aparecieron en páginas anteriores,
// posiblemente en distinto orden.
//
// Estrategia: mantenemos un map[string]bool de tickers ya vistos.
// Si una página completa no aporta ningún ticker nuevo → el sitio
// está reciclando → cortamos. Es más robusto que comparar strings
// de página completos porque no depende del orden de aparición.

type DynamicTickerDiscovery struct {
	MaxPages int
	Delay    time.Duration
}

func NewDynamicDiscovery(maxPages int) *DynamicTickerDiscovery {
	return &DynamicTickerDiscovery{MaxPages: maxPages, Delay: 300 * time.Millisecond}
}

func (d *DynamicTickerDiscovery) Name() string {
	return fmt.Sprintf("DynamicDiscovery(max %d páginas)", d.MaxPages)
}

func (d *DynamicTickerDiscovery) Discover() []string {
	seenByTicker := map[string]bool{}
	var tickers []string

	for page := 1; page <= d.MaxPages; page++ {
		fmt.Printf("  [Dynamic] Página %d...\n", page)
		pageTickers := extractSymbolsFromPage(page)

		if len(pageTickers) == 0 {
			fmt.Printf("  [Dynamic] Página %d vacía → fin.\n", page)
			break
		}

		// contar cuántos tickers nuevos aporta esta página
		newCount := 0
		for _, bondTicker := range pageTickers {
			if !seenByTicker[bondTicker] {
				seenByTicker[bondTicker] = true
				tickers = append(tickers, bondTicker)
				newCount++
			}
		}

		// si ningún ticker fue nuevo → el sitio está reciclando → cortar
		if newCount == 0 {
			fmt.Printf("  [Dynamic] Página %d no aportó tickers nuevos → fin del listado real.\n", page)
			break
		}

		fmt.Printf("  [Dynamic] +%d tickers nuevos (total: %d)\n", newCount, len(tickers))
		time.Sleep(d.Delay)
	}
	return tickers
}
