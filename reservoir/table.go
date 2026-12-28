package reservoir

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Table is a CSV file in memory. Columns that aren't numbers are fine as long as
// nobody asks for them.
type Table struct {
	Names []string
	// Note is a remark for the reader about how the file was understood, or "".
	Note  string
	rows  [][]string
	lines []int // where each row starts in the file
}

func isNumber(s string) bool {
	_, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return err == nil
}

// ReadCSV reads a table. If the first row is all numbers there is no header, and
// the columns are called col1, col2 and so on. A blank line between rows is an
// error: in a file with one column it is a missing value, and skipping it would
// shift everything after it in time.
func ReadCSV(r io.Reader) (*Table, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	c := csv.NewReader(bytes.NewReader(data))
	c.TrimLeadingSpace = true
	var rows [][]string
	var lines []int
	next, seen := 1, int64(0)
	for {
		rec, err := c.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		line, _ := c.FieldPos(0)
		if line > next {
			return nil, fmt.Errorf("line %d is blank; every line needs a row, as a gap would shift the rest in time", next)
		}
		rows, lines = append(rows, rec), append(lines, line)
		end := c.InputOffset()
		next += bytes.Count(data[seen:end], []byte("\n"))
		seen = end
	}
	if len(rows) == 0 {
		return nil, errors.New("the file is empty")
	}
	numbers, like := 0, len(rows) > 1
	for i, s := range rows[0] {
		if isNumber(s) {
			numbers++
		}
		like = like && isNumber(s) == isNumber(rows[1][i])
	}
	if numbers == len(rows[0]) {
		return &Table{Names: columnNames("col", numbers), rows: rows, lines: lines}, nil
	}
	t := &Table{rows: rows[1:], lines: lines[1:]}
	for _, s := range rows[0] {
		t.Names = append(t.Names, strings.TrimSpace(s))
	}
	if numbers > 0 && like {
		t.Note = "Note: the first line was read as column names, though it looks like data. If the file has no header, add one."
	}
	return t, nil
}

// CleanNames trims a list of column names and refuses empty and repeated ones.
func CleanNames(names []string) ([]string, error) {
	var out []string
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" {
			return nil, errors.New("a column name is empty")
		}
		if slices.Contains(out, n) {
			return nil, fmt.Errorf("column %q is named twice", n)
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		return nil, errors.New("no column is named")
	}
	return out, nil
}

// Numbers returns the named columns as numbers, row by row.
func (t *Table) Numbers(names []string) ([][]float64, error) {
	idx := make([]int, len(names))
	for i, n := range names {
		idx[i] = -1
		for j, h := range t.Names {
			if h != strings.TrimSpace(n) {
				continue
			}
			if idx[i] >= 0 {
				return nil, fmt.Errorf("two columns are called %q", h)
			}
			idx[i] = j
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
				return nil, fmt.Errorf("line %d, column %s: %q is not a number", t.lines[i], t.Names[j], r[j])
			}
			out[i][k] = v
		}
	}
	return out, nil
}

// FormatNumber writes a number so that it reads back exactly.
func FormatNumber(v float64) string { return strconv.FormatFloat(v, 'g', -1, 64) }
