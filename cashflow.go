package main

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

// ── Tipos ─────────────────────────────────────────────────────────────────────

// CashflowEntry representa un cupón individual de una ON.
// Los porcentajes (Amort, Interest, Total) son sobre el VN — ej: 2.04 significa 2.04%.
type CashflowEntry struct {
	Number   int
	Date     time.Time
	Amort    float64 // % del VN
	Interest float64 // % del VN
	Total    float64 // % del VN
}

// ── Scraping del segundo <dl> (cupones) ───────────────────────────────────────

// extractAllDLs devuelve todos los bloques <dl>...</dl> del HTML.
// inversoy.com.ar tiene dos: el primero con metadatos, el segundo con cupones.
func extractAllDLs(html string) []string {
	var result []string
	remaining := html
	for {
		start := strings.Index(remaining, "<dl")
		if start == -1 {
			break
		}
		end := strings.Index(remaining[start:], "</dl>")
		if end == -1 {
			break
		}
		result = append(result, remaining[start:start+end+5])
		remaining = remaining[start+end+5:]
	}
	return result
}

// parseCashflowDL parsea el segundo bloque <dl> que contiene los cupones.
// Cada cupón es un <div> con 5 pares <dt>/<dd>: Número, Fecha de pago,
// Amortización, Intereses, Total.
func parseCashflowDL(dl string) ([]CashflowEntry, error) {
	// extraer todos los pares dt/dd del bloque
	re := regexp.MustCompile(`(?s)<dt[^>]*>(.*?)</dt>\s*<dd[^>]*>(.*?)</dd>`)
	matches := re.FindAllStringSubmatch(dl, -1)

	var entries []CashflowEntry
	var current CashflowEntry
	fieldsLoaded := 0

	for _, m := range matches {
		name := clean(m[1])
		value := clean(m[2])

		switch name {
		case "Número":
			// si ya teníamos un cupón en construcción, guardarlo
			if fieldsLoaded > 0 {
				entries = append(entries, current)
				current = CashflowEntry{}
				fieldsLoaded = 0
			}
			fmt.Sscanf(value, "%d", &current.Number)
			fieldsLoaded++

		case "Fecha de pago":
			// formato DD/MM/YYYY
			parts := strings.Split(value, "/")
			if len(parts) == 3 {
				var d, mo, y int
				fmt.Sscanf(parts[0], "%d", &d)
				fmt.Sscanf(parts[1], "%d", &mo)
				fmt.Sscanf(parts[2], "%d", &y)
				current.Date = time.Date(y, time.Month(mo), d, 0, 0, 0, 0, time.UTC)
			}
			fieldsLoaded++

		case "Amortización":
			v := strings.TrimSuffix(strings.TrimSpace(value), "%")
			fmt.Sscanf(v, "%f", &current.Amort)
			fieldsLoaded++

		case "Intereses":
			v := strings.TrimSuffix(strings.TrimSpace(value), "%")
			fmt.Sscanf(v, "%f", &current.Interest)
			fieldsLoaded++

		case "Total":
			v := strings.TrimSuffix(strings.TrimSpace(value), "%")
			fmt.Sscanf(v, "%f", &current.Total)
			fieldsLoaded++
		}
	}

	// guardar el último cupón
	if fieldsLoaded > 0 {
		entries = append(entries, current)
	}

	if len(entries) == 0 {
		return nil, fmt.Errorf("no se encontraron cupones para este instrumento")
	}
	return entries, nil
}

// FetchCashflows dado un bondTicker scrapea inversoy.com.ar y devuelve
// los cupones futuros. Usa el HTML estático — no requiere browser.
func FetchCashflowEntries(bondTicker string) ([]CashflowEntry, error) {
	url := "https://www.inversoy.com.ar/bonos/" + bondTicker
	html := fetchHTML(url)
	if html == "" {
		return nil, fmt.Errorf("no se pudo obtener HTML para %s", bondTicker)
	}

	dls := extractAllDLs(html)
	if len(dls) < 2 {
		return nil, fmt.Errorf("no se encontró el bloque de cupones en la página de %s", bondTicker)
	}

	// el segundo <dl> contiene los cupones
	return parseCashflowDL(dls[1])
}

// ── Cálculo XIRR ─────────────────────────────────────────────────────────────

// xirrFlow es un flujo de caja con fecha exacta para el cálculo XIRR.
type xirrFlow struct {
	date time.Time
	cash float64
}

// CalcXIRR calcula la TIR anual usando fechas exactas (equivalente a XIRR de Excel).
//
// bondTicker: nombre del instrumento (solo para mensajes de error)
// entries:    cupones scrapeados con FetchCashflows
// purchaseDate: fecha de compra (t=0)
// price:      precio de compra como decimal del VN (ej: 1.0854 para 108.54%)
// vn:         valor nominal en USD (ej: 10000)
//
// Retorna la TIR anual como decimal (ej: 0.0613 = 6.13%)
func CalcXIRR(entries []CashflowEntry, purchaseDate time.Time, price float64, vn float64) (float64, error) {
	if len(entries) == 0 {
		return 0, fmt.Errorf("sin cupones para calcular TIR")
	}

	// construir flujos: t=0 es la compra (negativa), luego cada cupón
	flows := []xirrFlow{
		{date: purchaseDate, cash: -(price * vn)},
	}
	for _, e := range entries {
		// solo cupones futuros
		if e.Date.After(purchaseDate) {
			flows = append(flows, xirrFlow{
				date: e.Date,
				cash: (e.Total / 100) * vn,
			})
		}
	}

	if len(flows) < 2 {
		return 0, fmt.Errorf("no hay cupones futuros después de la fecha de compra")
	}

	// Newton-Raphson — mismo algoritmo que XIRR de Excel/Sheets
	// t se mide en años fraccionarios desde la fecha de compra
	r := 0.10 // guess inicial 10%
	d0 := flows[0].date

	for iter := 0; iter < 1000; iter++ {
		npv := 0.0
		deriv := 0.0

		for _, f := range flows {
			t := f.date.Sub(d0).Hours() / 24 / 365.25
			factor := math.Pow(1+r, t)
			npv += f.cash / factor
			deriv -= t * f.cash / (factor * (1 + r))
		}

		if math.Abs(deriv) < 1e-12 {
			break
		}

		newR := r - npv/deriv
		if math.Abs(newR-r) < 1e-8 {
			return newR, nil
		}
		r = newR
	}

	return r, nil
}

// ── Display helpers ───────────────────────────────────────────────────────────

// PrintCashflowTable imprime los cupones y la TIR calculada en la terminal.
func PrintCashflowTable(bondTicker string, entries []CashflowEntry, tir float64, price float64, vn float64) {
	sep := strings.Repeat("─", 62)

	fmt.Printf("\n  %s%s%s\n", ansiBold+ansiCyan, bondTicker, ansiReset)
	fmt.Printf("  Precio: %.4f  |  VN: USD %.0f  |  TIR calculada: %s%.2f%%%s\n\n",
		price, vn, ansiBold+ansiGreen, tir*100, ansiReset)

	fmt.Printf("  %s\n", sep)
	fmt.Printf("  %s%-6s  %-12s  %8s  %8s  %8s%s\n",
		ansiBold, "#", "FECHA PAGO", "AMORT%", "INT%", "TOTAL%", ansiReset)
	fmt.Printf("  %s\n", sep)

	for _, e := range entries {
		fmt.Printf("  %-6d  %-12s  %7.2f%%  %7.2f%%  %7.2f%%\n",
			e.Number,
			e.Date.Format("02/01/2006"),
			e.Amort,
			e.Interest,
			e.Total,
		)
	}
	fmt.Printf("  %s\n\n", sep)
}
