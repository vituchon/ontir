package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

type Cashflow struct {
	Symbol string
	Name   string
	Value  string
}

func fetchHTML(url string) string {
	req, _ := http.NewRequest("GET", url, nil)
	req.Header.Set("User-Agent", "Mozilla/5.0")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Println("error:", err)
		return ""
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(resp.Body)
	return string(body)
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

func clean(s string) string {
	re := regexp.MustCompile(`<.*?>`)
	s = re.ReplaceAllString(s, "")
	return strings.TrimSpace(s)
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
			symbol := cols[0]

			// filtro básico
			if len(symbol) >= 3 && len(symbol) <= 10 {
				symbols = append(symbols, symbol)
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

func parseSymbolField(symbol string, dl string) []Cashflow {
	var result []Cashflow

	re := regexp.MustCompile(`<dt[^>]*>(.*?)</dt>\s*<dd[^>]*>(.*?)</dd>`)
	matches := re.FindAllStringSubmatch(dl, -1)

	for _, m := range matches {
		name := clean(m[1])
		value := clean(m[2])

		if name != "" && value != "" {
			result = append(result, Cashflow{
				Symbol: symbol,
				Name:   name,
				Value:  value,
			})
		}
	}

	return result
}

func scrapeBond(symbol string) []Cashflow {
	url := "https://www.inversoy.com.ar/bonos/" + symbol

	html := fetchHTML(url)
	dl := extractDL(html)

	return parseSymbolField(symbol, dl)
}

func main() {
	fmt.Println("Descubriendo ONs...")

	seen := map[string]bool{}
	var symbols []string

	// 1. recorrer páginas
	for i := 1; i <= 25; i++ {
		fmt.Println("Page:", i)

		pageSymbols := extractSymbolsFromPage(i)

		for _, s := range pageSymbols {
			if !seen[s] {
				seen[s] = true
				symbols = append(symbols, s)
			}
		}

		time.Sleep(300 * time.Millisecond)
	}

	fmt.Println("Total ONs encontradas:", len(symbols))

	// 2. scrapear cashflows
	var all []Cashflow

	for _, s := range symbols {
		fmt.Println("Scrapeando:", s)

		cf := scrapeBond(s)

		if len(cf) == 0 {
			fmt.Println("  (sin cashflows)")
			continue
		}

		all = append(all, cf...)

		time.Sleep(300 * time.Millisecond)
	}

	// 3. exportar CSV
	file, _ := os.Create("cashflows.csv")
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	writer.Write([]string{"Symbol", "Name", "Value"})

	for _, c := range all {
		writer.Write([]string{c.Symbol, c.Name, c.Value})
	}

	fmt.Println("Listo: cashflows.csv")
}
