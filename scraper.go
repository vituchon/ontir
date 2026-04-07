package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
)

const userAgent = "Mozilla/5.0"

func fetchHTML(url string) string {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", userAgent)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error fetching %s: %v\n", url, err)
		return ""
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return string(body)
}

func clean(s string) string {
	re := regexp.MustCompile(`<.*?>`)
	s = re.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
}

func extractTable(html string) string {
	start := strings.Index(html, "<table")
	if start == -1 {
		return ""
	}
	end := strings.Index(html[start:], "</table>")
	if end == -1 {
		return ""
	}
	return html[start : start+end]
}

func extractRows(table string) []string {
	re := regexp.MustCompile(`(?s)<tr.*?>.*?</tr>`)
	return re.FindAllString(table, -1)
}

func extractCols(row string) []string {
	re := regexp.MustCompile(`(?s)<td.*?>(.*?)</td>`)
	matches := re.FindAllStringSubmatch(row, -1)
	var cols []string
	for _, m := range matches {
		cols = append(cols, clean(m[1]))
	}
	return cols
}

func extractSymbolsFromPage(page int) []string {
	url := fmt.Sprintf("https://www.inversoy.com.ar/?page=%d", page)
	html := fetchHTML(url)
	table := extractTable(html)
	rows := extractRows(table)

	var symbols []string
	for _, row := range rows {
		cols := extractCols(row)
		if len(cols) > 0 {
			s := cols[0]
			if len(s) >= 3 && len(s) <= 10 {
				symbols = append(symbols, s)
			}
		}
	}
	return symbols
}

func extractDL(html string) string {
	start := strings.Index(html, "<dl")
	if start == -1 {
		return ""
	}
	end := strings.Index(html[start:], "</dl>")
	if end == -1 {
		return ""
	}
	return html[start : start+end]
}

type StockField struct {
	Ticker string // Nombre identificatorio de un instrumento bursátil
	Name   string
	Value  string
}

func scrapeStockFields(bondTicker string) []StockField {
	url := "https://www.inversoy.com.ar/bonos/" + bondTicker
	html := fetchHTML(url)
	dl := extractDL(html)

	re := regexp.MustCompile(`<dt[^>]*>(.*?)</dt>\s*<dd[^>]*>(.*?)</dd>`)
	matches := re.FindAllStringSubmatch(dl, -1)

	var result []StockField
	for _, m := range matches {
		name := clean(m[1])
		value := clean(m[2])
		if name != "" && value != "" {
			result = append(result, StockField{
				Ticker: bondTicker,
				Name:   name,
				Value:  formatValue(name, value),
			})
		}
	}
	return result
}

// percentageFields: vienen como "6.13%" → normalizamos a "6.13%"  manteniendo el símbolo explícito para que Sheets con "Convertir texto en números" activado lo interprete como 0.0613 sin ambigüedad de locale.
var percentageFields = map[string]bool{
	"TIR":     true,
	"Paridad": true,
}

// dateFields: vienen como "DD/MM/YYYY" → convertimos a "YYYY-MM-DD" para que Sheets los reconozca como fechas sin ambigüedad.
var dateFields = map[string]bool{
	"Fecha de emisión":      true,
	"Fecha de vencimiento":  true,
	"Próxima fecha de pago": true,
}

func formatValue(name, value string) string {
	if percentageFields[name] {
		v := strings.TrimSuffix(strings.TrimSpace(value), "%")
		if v == "NaN" || v == "" {
			return ""
		}
		var f float64
		if _, err := fmt.Sscanf(v, "%f", &f); err != nil {
			return value
		}
		// "7.55%" — Sheets con "Convertir texto en números" lo lee como 0.0755
		return fmt.Sprintf("%.2f%%", f)
	}

	if dateFields[name] {
		// "DD/MM/YYYY" → "YYYY-MM-DD" (ISO 8601)
		parts := strings.Split(value, "/")
		if len(parts) == 3 {
			return parts[2] + "-" + parts[1] + "-" + parts[0]
		}
		return value
	}

	return value
}
