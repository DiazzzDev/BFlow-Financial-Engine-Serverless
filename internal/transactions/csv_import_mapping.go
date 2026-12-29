package transactions

import (
	"strings"
	"unicode"
)

type csvField string

const (
	csvTitle       csvField = "title"
	csvDescription csvField = "description"
	csvAmount      csvField = "amount"
	csvDate        csvField = "date"
	csvCategory    csvField = "category"
	csvType        csvField = "type"
)

var csvAliases = map[csvField][]string{
	csvTitle:       {"title", "titulo", "concept", "concepto", "name", "nombre", "memo", "detalle", "movimiento"},
	csvDescription: {"description", "descripcion", "notes", "nota", "notas", "detail", "details", "comentario", "comentarios", "observacion", "observaciones"},
	csvAmount:      {"amount", "monto", "valor", "importe", "total", "cantidad", "price", "precio", "montotransaccion"},
	csvDate:        {"date", "fecha", "transactiondate", "fechatransaccion", "fechamovimiento"},
	csvCategory:    {"category", "categoria", "rubro", "clasificacion", "tipogasto", "tipoingreso"},
	csvType:        {"type", "tipo", "transactiontype", "tipotransaccion", "tipomovimiento"},
}

func mapCSVHeaders(headers []string) (map[csvField]int, error) {
	first := make(map[string]int, len(headers))
	for index, header := range headers {
		key := normalizeCSVHeader(header)
		if _, exists := first[key]; !exists {
			first[key] = index
		}
	}
	mapping := make(map[csvField]int, len(csvAliases))
	for field, aliases := range csvAliases {
		for _, alias := range aliases {
			if index, ok := first[alias]; ok {
				mapping[field] = index
				break
			}
		}
	}
	missing := make([]string, 0, 3)
	for _, field := range []csvField{csvTitle, csvAmount, csvCategory} {
		if _, exists := mapping[field]; !exists {
			missing = append(missing, strings.ToUpper(string(field)))
		}
	}
	if len(missing) > 0 {
		return nil, badCSV("Could not detect required column(s) [" + strings.Join(missing, ", ") + "] in the file header. Columns found: [" + strings.Join(headers, ", ") + "]. Accepted names include, e.g.: title/titulo, amount/monto, category/categoria.")
	}
	return mapping, nil
}

func normalizeCSVHeader(header string) string {
	var normalized strings.Builder
	for _, value := range strings.ToLower(strings.TrimSpace(header)) {
		switch value {
		case 'á', 'à', 'ä', 'â':
			value = 'a'
		case 'é', 'è', 'ë', 'ê':
			value = 'e'
		case 'í', 'ì', 'ï', 'î':
			value = 'i'
		case 'ó', 'ò', 'ö', 'ô':
			value = 'o'
		case 'ú', 'ù', 'ü', 'û':
			value = 'u'
		case 'ñ':
			value = 'n'
		}
		if unicode.IsLetter(value) || unicode.IsDigit(value) {
			normalized.WriteRune(value)
		}
	}
	return normalized.String()
}
