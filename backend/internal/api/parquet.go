package api

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/parquet-go/parquet-go"
)

// readParquetTable pages a Parquet table using the same response shape as
// CSV/TSV tables. Values are converted to their string representation (nulls
// become empty strings) so the existing table browser and filters can be used
// without a schema-specific client. Filter comparison is exact-string.
func readParquetTable(path string, offset, limit int, filterCol, filterValue string) (*tableResponse, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	pf, err := parquet.OpenFile(file, info.Size())
	if err != nil {
		return nil, fmt.Errorf("open parquet: %w", err)
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	reader := parquet.NewReader(pf)
	defer reader.Close()

	paths := pf.Schema().Columns()
	columns := make([]string, len(paths))
	for i, p := range paths {
		columns[i] = strings.Join(p, ".")
	}
	filterIndex := -1
	if filterCol != "" {
		for i, col := range columns {
			if col == filterCol {
				filterIndex = i
				break
			}
		}
		if filterIndex < 0 {
			return nil, fmt.Errorf("unknown filter column %q", filterCol)
		}
	}

	rows := make([][]string, 0, limit)
	total := 0
	batch := make([]parquet.Row, 1)
	for {
		n, readErr := reader.ReadRows(batch)
		if n == 0 && readErr == io.EOF {
			break
		}
		if readErr != nil && readErr != io.EOF {
			return nil, fmt.Errorf("read parquet row: %w", readErr)
		}
		for i := 0; i < n; i++ {
			row := batch[i]
			needValues := filterIndex >= 0 || (total >= offset && len(rows) < limit)
			var values []string
			if needValues {
				values = make([]string, len(columns))
				indexed := false
				for _, value := range row {
					if value.Column() >= 0 && value.Column() < len(columns) {
						indexed = true
						break
					}
				}
				for j, value := range row {
					idx := value.Column()
					if !indexed {
						idx = j
					}
					if idx < 0 || idx >= len(values) {
						continue
					}
					if value.IsNull() {
						values[idx] = ""
					} else {
						values[idx] = value.String()
					}
				}
			}
			if filterIndex >= 0 {
				value := ""
				if filterIndex < len(values) {
					value = values[filterIndex]
				}
				if value != filterValue {
					continue
				}
			}
			if total >= offset && len(rows) < limit {
				rows = append(rows, values)
			}
			total++
		}
		if readErr == io.EOF {
			break
		}
	}
	return &tableResponse{
		Path:        filepath.ToSlash(path),
		Columns:     columns,
		Rows:        rows,
		Offset:      offset,
		Limit:       limit,
		Total:       total,
		FilterCol:   filterCol,
		FilterValue: filterValue,
	}, nil
}

func isParquetFile(path string) bool {
	return strings.EqualFold(filepath.Ext(path), ".parquet")
}
