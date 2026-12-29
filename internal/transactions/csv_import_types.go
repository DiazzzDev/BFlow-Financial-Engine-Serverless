package transactions

// CSVImportSummary reports row outcomes from a CSV import request.
type CSVImportSummary struct {
	TotalRows    int               `json:"totalRows"`
	SuccessCount int               `json:"successCount"`
	FailureCount int               `json:"failureCount"`
	Results      []CSVImportResult `json:"results"`
}

// CSVImportResult reports the outcome for one CSV row.
type CSVImportResult struct {
	Row           int     `json:"row"`
	Success       bool    `json:"success"`
	Type          *string `json:"type"`
	TransactionID *string `json:"transactionId"`
	Message       *string `json:"message"`
}

type parsedCSVRow struct {
	rowNumber   int
	kind        string
	title       string
	description *string
	amount      string
	date        string
	walletID    string
	categoryID  string
}

type csvRowInput struct {
	record    []string
	rowNumber int
	mapping   map[csvField]int
}

type resolvedCSVCategory struct {
	id       string
	typeName string
}
