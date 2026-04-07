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

// extractSymbolsFromPage extrae los tickers de una página del listado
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

// scrapeBond extrae los campos de metadatos de una ON específica
func scrapeBond(symbol string) []StockField {
	url := "https://www.inversoy.com.ar/bonos/" + symbol
	html := fetchHTML(url)
	dl := extractDL(html)

	re := regexp.MustCompile(`<dt[^>]*>(.*?)</dt>\s*<dd[^>]*>(.*?)</dd>`)
	matches := re.FindAllStringSubmatch(dl, -1)

	var result []StockField
	for _, m := range matches {
		name := clean(m[1])
		value := clean(m[2])
		if name != "" && value != "" {
			result = append(result, StockField{Symbol: symbol, Name: name, Value: value})
		}
	}
	return result
}
