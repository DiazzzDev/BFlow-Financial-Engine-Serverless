package transactions

import (
	"context"
	"encoding/csv"
	"io"
	"strings"
)

const csvMaxRows = 2000

type csvCategoryLookup func(context.Context, string) (resolvedCSVCategory, bool, error)

func parseCSV(ctx context.Context, content []byte, language string, lookup csvCategoryLookup) ([]*CSVImportResult, []parsedCSVRow, error) {
	delimiter, err := sniffCSV(content)
	if err != nil {
		return nil, nil, err
	}
	reader := csv.NewReader(strings.NewReader(decodeCSVText(content)))
	reader.Comma = delimiter
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	headers, err := reader.Read()
	if err != nil && err != io.EOF {
		return nil, nil, badCSV("Unable to read CSV file: " + err.Error())
	}
	mapping, err := mapCSVHeaders(headers)
	if err != nil {
		return nil, nil, err
	}
	rows := make([]*CSVImportResult, 0)
	pending := make([]parsedCSVRow, 0)
	for rowNumber := 1; ; rowNumber++ {
		record, readErr := reader.Read()
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return nil, nil, badCSV("Unable to read CSV file: " + readErr.Error())
		}
		for index := range record {
			record[index] = strings.TrimSpace(record[index])
		}
		if rowNumber > csvMaxRows {
			message := "Row skipped: file exceeds the maximum of 2000 rows"
			rows = append(rows, &CSVImportResult{Row: rowNumber, Success: false, Message: &message})
			continue
		}
		input := csvRowInput{record: record, rowNumber: rowNumber, mapping: mapping}
		parsed, rawType, rowErr, fatalErr := parseCSVRow(ctx, input, language, lookup)
		if fatalErr != nil {
			return nil, nil, fatalErr
		}
		if rowErr != nil {
			message := rowErr.Error()
			rows = append(rows, &CSVImportResult{Row: rowNumber, Success: false, Type: rawType, Message: &message})
			continue
		}
		rows = append(rows, nil)
		pending = append(pending, parsed)
	}
	return rows, pending, nil
}
