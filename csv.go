package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
)

const csvHeader = "Symbol,Name,Value"

// writeCSV escribe los bonds al archivo destino
func writeCSV(bonds []StockField, filename string) error {
	file, err := os.Create(filename)
	if err != nil {
		return fmt.Errorf("no se pudo crear %s: %w", filename, err)
	}
	defer file.Close()

	w := csv.NewWriter(file)
	defer w.Flush()

	w.Write([]string{"Symbol", "Name", "Value"})
	for _, b := range bonds {
		w.Write([]string{b.Symbol, b.Name, b.Value})
	}
	return w.Error()
}

// readCSV lee el archivo CSV y devuelve los bonds
func readCSV(filename string) ([]StockField, error) {
	file, err := os.Open(filename)
	if err != nil {
		return nil, fmt.Errorf("no se pudo abrir %s: %w", filename, err)
	}
	defer file.Close()

	r := csv.NewReader(file)
	// saltar header
	if _, err := r.Read(); err != nil {
		return nil, fmt.Errorf("CSV vacío o inválido")
	}

	var bonds []StockField
	for {
		record, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if len(record) < 3 {
			continue
		}
		bonds = append(bonds, StockField{
			Symbol: record[0],
			Name:   record[1],
			Value:  record[2],
		})
	}
	return bonds, nil
}

// filterByTicker devuelve solo los bonds del ticker dado
func filterByTicker(bonds []StockField, ticker string) []StockField {
	var result []StockField
	for _, b := range bonds {
		if b.Symbol == ticker {
			result = append(result, b)
		}
	}
	return result
}
