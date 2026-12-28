package main

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"

	"github.com/softdevstudio/reservoircomputing/reservoir"
)

type table struct{ *reservoir.Table }

func openTable(path string, stdin io.Reader) (*table, error) {
	r, name := stdin, "standard input"
	if path != "-" {
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		r, name = f, path
	}
	t, err := reservoir.ReadCSV(r)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return &table{t}, nil
}

func (t *table) columns(names []string) ([][]float64, error) { return t.Numbers(names) }

func writeCSV(w io.Writer, names []string, rows [][]float64) error {
	c := csv.NewWriter(w)
	if err := c.Write(names); err != nil {
		return err
	}
	rec := make([]string, len(names))
	for _, r := range rows {
		for i, v := range r {
			rec[i] = reservoir.FormatNumber(v)
		}
		if err := c.Write(rec); err != nil {
			return err
		}
	}
	c.Flush()
	return c.Error()
}
