package main

import (
	"fmt"
	"os"
	"strings"

	"golang.org/x/term"
)

// ── Estilos ANSI ──────────────────────────────────────────────────────────────
const (
	ansiReset     = "\033[0m"
	ansiBold      = "\033[1m"
	ansiDim       = "\033[2m"
	ansiBlue      = "\033[34m"
	ansiBlueBG    = "\033[44m"
	ansiCyan      = "\033[36m"
	ansiGreen     = "\033[32m"
	ansiYellow    = "\033[33m"
	ansiWhite     = "\033[37m"
	ansiGray      = "\033[90m"
	ansiBgBlack   = "\033[40m"
	ansiBgDark    = "\033[48;5;234m"
	ansiBgHeader  = "\033[48;5;17m"
	ansiBgRow     = "\033[48;5;232m"
	ansiBgRowAlt  = "\033[48;5;233m"
	ansiBgSelect  = "\033[48;5;24m"
	ansiClearLine = "\033[2K"
	ansiHome      = "\033[H"
	ansiClear     = "\033[2J"
	ansiHideCur   = "\033[?25l"
	ansiShowCur   = "\033[?25h"
	ansiSaveScrn  = "\033[?1049h"
	ansiRestScrn  = "\033[?1049l"
)

// ── Viewer state ──────────────────────────────────────────────────────────────

type viewer struct {
	bonds      []StockField
	rows       []viewRow  // filas procesadas (una por ON)
	filtered   []viewRow  // filas tras filtro de búsqueda
	cursor     int        // fila seleccionada
	offset     int        // primera fila visible
	termW      int
	termH      int
	searchMode bool
	searchQ    string
}

type viewRow struct {
	symbol  string
	tir     string
	paridad string
	vto     string
	tipo    string
	proxPago string
}

// buildRows colapsa los bonds por símbolo en una fila por ON
func buildRows(bonds []StockField) []viewRow {
	// orden de aparición
	seen := map[string]bool{}
	var order []string
	data := map[string]map[string]string{}

	for _, b := range bonds {
		if !seen[b.Ticker] {
			seen[b.Ticker] = true
			order = append(order, b.Ticker)
			data[b.Ticker] = map[string]string{}
		}
		data[b.Ticker][b.Name] = b.Value
	}

	var rows []viewRow
	for _, sym := range order {
		d := data[sym]
		rows = append(rows, viewRow{
			symbol:   sym,
			tir:      d["TIR"],
			paridad:  d["Paridad"],
			vto:      d["Fecha de vencimiento"],
			tipo:     d["Tipo de bono"],
			proxPago: d["Próxima fecha de pago"],
		})
	}
	return rows
}

func newViewer(bonds []StockField) *viewer {
	rows := buildRows(bonds)
	w, h, _ := term.GetSize(int(os.Stdout.Fd()))
	if w == 0 { w = 100 }
	if h == 0 { h = 30 }
	v := &viewer{bonds: bonds, rows: rows, filtered: rows, termW: w, termH: h}
	return v
}

// ── Rendering ─────────────────────────────────────────────────────────────────

func pad(s string, n int) string {
	if len(s) >= n {
		return s[:n]
	}
	return s + strings.Repeat(" ", n-len(s))
}

func (v *viewer) visibleRows() int {
	// header(3) + footer(2)
	return v.termH - 5
}

func (v *viewer) render() {
	fmt.Print(ansiHome)

	// ── Header ──────────────────────────────────────────────────────────────
	title := fmt.Sprintf(" inversoy TUI  v%s  |  %d instrumentos", version, len(v.rows))
	if v.searchQ != "" {
		title += fmt.Sprintf("  |  búsqueda: %q  (%d resultados)", v.searchQ, len(v.filtered))
	}
	fmt.Printf("%s%s%s%s%s\n",
		ansiBgHeader, ansiBold, ansiWhite,
		pad(title, v.termW),
		ansiReset)

	// columnas
	fmt.Printf("%s%s%s%s%s\n",
		ansiBgHeader, ansiBold, ansiCyan,
		pad(fmt.Sprintf("  %-10s %-8s %-8s %-12s %-12s %s",
			"TICKER", "TIR", "PARIDAD", "VENCIMIENTO", "PROX.PAGO", "TIPO"), v.termW),
		ansiReset)

	fmt.Printf("%s%s\n", ansiGray, strings.Repeat("─", v.termW)+ansiReset)

	// ── Filas ────────────────────────────────────────────────────────────────
	visible := v.visibleRows()
	end := v.offset + visible
	if end > len(v.filtered) {
		end = len(v.filtered)
	}

	for i := v.offset; i < end; i++ {
		row := v.filtered[i]
		selected := i == v.cursor

		bg := ansiBgRow
		if i%2 == 0 {
			bg = ansiBgRowAlt
		}
		if selected {
			bg = ansiBgSelect
		}

		// colorear TIR
		tirColor := ansiWhite
		if row.tir != "" {
			// quitar % para comparar
			tirStr := strings.TrimSuffix(row.tir, "%")
			var tirVal float64
			fmt.Sscanf(tirStr, "%f", &tirVal)
			switch {
			case tirVal >= 8:
				tirColor = ansiGreen
			case tirVal >= 5:
				tirColor = ansiYellow
			default:
				tirColor = ansiGray
			}
		}

		prefix := "  "
		if selected {
			prefix = ansiBold + "▶ "
		}

		line := fmt.Sprintf("%s%-10s %s%-8s%s %-8s %-12s %-12s %s",
			prefix,
			pad(row.symbol, 10),
			tirColor, pad(row.tir, 8), ansiReset+bg,
			pad(row.paridad, 8),
			pad(row.vto, 12),
			pad(row.proxPago, 12),
			row.tipo,
		)

		fmt.Printf("%s%s%s%s\n", bg, ansiWhite, pad(line, v.termW), ansiReset)
	}

	// rellenar líneas vacías
	for i := end - v.offset; i < visible; i++ {
		fmt.Printf("%s%s\n", ansiBgRow, strings.Repeat(" ", v.termW)+ansiReset)
	}

	// ── Footer ────────────────────────────────────────────────────────────────
	fmt.Printf("%s%s\n", ansiGray, strings.Repeat("─", v.termW)+ansiReset)

	if v.searchMode {
		fmt.Printf("%s%s Búsqueda: %s%s%s",
			ansiBgHeader, ansiYellow, ansiBold, v.searchQ+"█", ansiReset)
	} else {
		footer := " ↑↓ mover  PgUp/PgDn  / buscar  ESC limpiar  q salir"
		if v.cursor >= 0 && v.cursor < len(v.filtered) {
			sel := v.filtered[v.cursor]
			footer = fmt.Sprintf(" %s[%d/%d]%s  %s%s%s  TIR:%s  Paridad:%s  Vto:%s",
				ansiBold, v.cursor+1, len(v.filtered), ansiReset,
				ansiBold+ansiCyan, sel.symbol, ansiReset,
				sel.tir, sel.paridad, sel.vto)
		}
		fmt.Printf("%s%s%s%s", ansiBgHeader, ansiWhite, pad(footer, v.termW), ansiReset)
	}
}

// ── Input handling ────────────────────────────────────────────────────────────

func (v *viewer) applySearch() {
	if v.searchQ == "" {
		v.filtered = v.rows
		return
	}
	q := strings.ToUpper(v.searchQ)
	var result []viewRow
	for _, r := range v.rows {
		if strings.Contains(strings.ToUpper(r.symbol), q) ||
			strings.Contains(strings.ToUpper(r.tipo), q) {
			result = append(result, r)
		}
	}
	v.filtered = result
	v.cursor = 0
	v.offset = 0
}

func (v *viewer) moveCursor(delta int) {
	v.cursor += delta
	if v.cursor < 0 { v.cursor = 0 }
	if v.cursor >= len(v.filtered) { v.cursor = len(v.filtered) - 1 }

	visible := v.visibleRows()
	if v.cursor < v.offset {
		v.offset = v.cursor
	}
	if v.cursor >= v.offset+visible {
		v.offset = v.cursor - visible + 1
	}
}

func (v *viewer) run() {
	// entrar en modo raw
	oldState, err := term.MakeRaw(int(os.Stdin.Fd()))
	if err != nil {
		fmt.Println("No se pudo entrar en modo raw:", err)
		return
	}
	defer term.Restore(int(os.Stdin.Fd()), oldState)

	fmt.Print(ansiSaveScrn + ansiHideCur + ansiClear)
	defer fmt.Print(ansiRestScrn + ansiShowCur)

	buf := make([]byte, 16)
	for {
		v.render()

		n, _ := os.Stdin.Read(buf)
		if n == 0 {
			continue
		}

		if v.searchMode {
			switch {
			case buf[0] == 27: // ESC
				v.searchMode = false
				v.searchQ = ""
				v.applySearch()
			case buf[0] == 13: // Enter
				v.searchMode = false
			case buf[0] == 127 || buf[0] == 8: // Backspace
				if len(v.searchQ) > 0 {
					v.searchQ = v.searchQ[:len(v.searchQ)-1]
					v.applySearch()
				}
			default:
				if buf[0] >= 32 {
					v.searchQ += string(buf[:n])
					v.applySearch()
				}
			}
			continue
		}

		// modo normal
		switch {
		case buf[0] == 'q' || buf[0] == 'Q':
			return
		case buf[0] == '/':
			v.searchMode = true
			v.searchQ = ""
		case buf[0] == 27 && n > 2 && buf[1] == 91: // secuencias ESC [
			switch buf[2] {
			case 65: // ↑
				v.moveCursor(-1)
			case 66: // ↓
				v.moveCursor(1)
			case 53: // PgUp (ESC[5~)
				v.moveCursor(-v.visibleRows())
			case 54: // PgDn (ESC[6~)
				v.moveCursor(v.visibleRows())
			case 72: // Home
				v.moveCursor(-len(v.filtered))
			case 70: // End
				v.moveCursor(len(v.filtered))
			}
		case buf[0] == 27: // ESC solo
			v.searchQ = ""
			v.applySearch()
		case buf[0] == 'g': // ir al inicio
			v.moveCursor(-len(v.filtered))
		case buf[0] == 'G': // ir al final
			v.moveCursor(len(v.filtered))
		case buf[0] == 'j': // vim-style down
			v.moveCursor(1)
		case buf[0] == 'k': // vim-style up
			v.moveCursor(-1)
		}
	}
}

// runViewer es el punto de entrada del viewer
func runViewer(filename string) {
	bonds, err := readCSV(filename)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error leyendo %s: %v\n", filename, err)
		os.Exit(1)
	}
	if len(bonds) == 0 {
		fmt.Fprintf(os.Stderr, "El archivo %s está vacío.\n", filename)
		os.Exit(1)
	}

	v := newViewer(bonds)
	v.run()
}
