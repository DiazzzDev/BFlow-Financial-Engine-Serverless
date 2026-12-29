package transactions

import (
	"bytes"
	"strings"
	"unicode/utf8"
)

var windows1252Extension = [32]rune{
	'€', '\uFFFD', '‚', 'ƒ', '„', '…', '†', '‡', 'ˆ', '‰', 'Š', '‹', 'Œ', '\uFFFD', 'Ž', '\uFFFD',
	'\uFFFD', '‘', '’', '“', '”', '•', '–', '—', '˜', '™', 'š', '›', 'œ', '\uFFFD', 'ž', 'Ÿ',
}

func decodeCSVText(content []byte) string {
	if utf8.Valid(content) {
		return string(content)
	}
	var decoded strings.Builder
	decoded.Grow(len(content))
	for _, value := range content {
		if value >= 0x80 && value <= 0x9F {
			decoded.WriteRune(windows1252Extension[value-0x80])
		} else {
			decoded.WriteRune(rune(value))
		}
	}
	return decoded.String()
}

func sniffCSV(content []byte) (rune, error) {
	if bytes.HasPrefix(content, []byte{'P', 'K', 3, 4}) {
		return 0, badCSV("The uploaded file looks like an .xlsx/.docx/compressed file, not a CSV. Export it as CSV (comma or semicolon separated) and try again.")
	}
	if bytes.HasPrefix(content, []byte{0xD0, 0xCF, 0x11, 0xE0}) {
		return 0, badCSV("The uploaded file looks like a legacy .xls/.doc file, not a CSV. Export it as CSV and try again.")
	}
	if bytes.HasPrefix(content, []byte{'%', 'P', 'D', 'F'}) {
		return 0, badCSV("The uploaded file looks like a PDF, not a CSV.")
	}
	firstLine := strings.SplitN(string(content), "\n", 2)[0]
	firstLine = strings.ReplaceAll(firstLine, "\r", "")
	commas, semicolons := strings.Count(firstLine, ","), strings.Count(firstLine, ";")
	if semicolons > commas {
		return ';', nil
	}
	return ',', nil
}
