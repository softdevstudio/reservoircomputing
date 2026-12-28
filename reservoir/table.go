package reservoir

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
)

// Table is a CSV file in memory. Columns that aren't numbers are fine as long as
// nobody asks for them.
type Table struct {
	Names  []string
	rows   [][]string
	offset int // file row of rows[0]
}

// ReadCSV reads a table. If the first row is all numbers there is no header, and
// the columns are called col1, col2 and so on.
func ReadCSV(r io.Reader) (*Table, error) {
	c := csv.NewReader(r)
	c.TrimLeadingSpace = true
	rows, err := c.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, errors.New("the file is empty")
	}
	rows[0][0] = strings.TrimPrefix(rows[0][0], "\ufeff")
	header := false
	for _, s := range rows[0] {
		if _, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err != nil {
			header = true
		}
	}
	t := &Table{rows: rows, offset: 1}
	if !header {
		t.Names = columnNames("col", len(rows[0]))
		return t, nil
	}
	seen := map[string]bool{}
	for _, s := range rows[0] {
		s = strings.TrimSpace(s)
		if seen[s] {
			return nil, fmt.Errorf("two columns are called %q", s)
		}
		seen[s] = true
		t.Names = append(t.Names, s)
	}
	t.rows, t.offset = rows[1:], 2
	return t, nil
}

// Numbers returns the named columns as numbers, row by row.
func (t *Table) Numbers(names []string) ([][]float64, error) {
	idx := make([]int, len(names))
	for i, n := range names {
		idx[i] = -1
		for j, h := range t.Names {
			if h == strings.TrimSpace(n) {
				idx[i] = j
			}
		}
		if idx[i] < 0 {
			return nil, fmt.Errorf("there is no column %q; the columns are %s", n, strings.Join(t.Names, ", "))
		}
	}
	out := make([][]float64, len(t.rows))
	for i, r := range t.rows {
		out[i] = make([]float64, len(idx))
		for k, j := range idx {
			v, err := strconv.ParseFloat(strings.TrimSpace(r[j]), 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, fmt.Errorf("row %d, column %s: %q is not a number", i+t.offset, t.Names[j], r[j])
			}
			out[i][k] = v
		}
	}
	return out, nil
}

// FormatNumber writes a number so that it reads back exactly.
func FormatNumber(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
