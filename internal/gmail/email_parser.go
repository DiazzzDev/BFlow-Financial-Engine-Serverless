package gmail

import (
	"html"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var (
	amountLabelPattern    = regexp.MustCompile(`(?i)(?:total|monto|importe|amount|valor)\s*[:=]?\s*(?:USD|US\$|\$)?\s*([0-9][0-9.,]{0,16})`)
	currencyAmountPattern = regexp.MustCompile(`(?i)(?:(?:USD|US dollars?|\$)\s*([0-9][0-9.,]{0,16})|([0-9][0-9.,]{0,16})\s*(?:USD|US dollars?|\$|d[oó]lares?|dollars?))`)
	merchantLabelPattern  = regexp.MustCompile(`(?i)(?:comercio|merchant|establecimiento|producto|product)\s*[:=]\s*`)
	nextFieldPattern      = regexp.MustCompile(`(?i)\s+(?:fecha|total|monto|importe|cantidad|c[oó]digo|detalle)\s*[:=]`)
	datePattern           = regexp.MustCompile(`\b([0-9]{1,2}/[0-9]{1,2}/[0-9]{4})\b`)
	spacePattern          = regexp.MustCompile(`\s+`)
)

var incomeWords = []string{
	"recibiste", "has recibido", "dinero recibido", "pago recibido", "pago acreditado", "depósito", "deposito",
	"depósito recibido", "deposito recibido", "abono", "abono recibido", "acreditado", "acreditación", "acreditacion",
	"saldo acreditado", "transferencia recibida", "transferencia entrante", "ingreso", "ingreso recibido", "reembolso",
	"devolución", "devolucion", "cashback", "bonificación", "bonificacion", "you received", "money received",
	"payment received", "payment credited", "deposit received", "credited", "credit received", "funds received",
	"incoming transfer", "transfer received", "income received", "refund", "refund processed", "cash back", "cashback received",
	"payout", "disbursement",
}

var expenseWords = []string{
	"compra", "tu compra", "compra aprobada", "compra realizada", "pagaste", "has pagado", "pago con", "pago realizado",
	"pago aprobado", "pago exitoso", "pago confirmado", "cobro", "cobro realizado", "cargo", "cargo realizado", "cargo aprobado",
	"cargado a tu", "debitado", "débito", "debito", "consumo", "transacción exitosa", "transaccion exitosa", "orden confirmada",
	"pedido confirmado", "factura pagada", "purchase", "purchase successful", "purchase approved", "purchase confirmation", "you paid",
	"payment successful", "payment approved", "payment confirmed", "payment completed", "charge", "charged", "card charged", "debit card",
	"transaction completed", "transaction approved", "order confirmed", "order confirmation", "invoice paid",
}

// ParsedEmailTransaction contains a transaction detected in a Gmail message.
type ParsedEmailTransaction struct {
	Type, Title, Amount string
	Date                *string
}

// IsTransactionEmail reports whether the message body contains transaction details.
func IsTransactionEmail(body string) bool {
	text := plainText(body)
	return direction(text) != "" && transactionAmount(text) != ""
}

// ParseEmailTransaction extracts a supported transaction from an email body.
func ParseEmailTransaction(body string) *ParsedEmailTransaction {
	text := plainText(body)
	kind := direction(text)
	amount := transactionAmount(text)
	if kind == "" || amount == "" {
		return nil
	}
	date := transactionDate(text)
	return &ParsedEmailTransaction{Type: kind, Title: transactionTitle(text), Amount: amount, Date: date}
}

func plainText(body string) string {
	return strings.TrimSpace(spacePattern.ReplaceAllString(strings.ReplaceAll(html.UnescapeString(stripHTMLTags(body)), "\u00a0", " "), " "))
}

func stripHTMLTags(value string) string {
	var result strings.Builder
	for len(value) > 0 {
		start := strings.IndexByte(value, '<')
		if start < 0 {
			result.WriteString(value)
			break
		}
		result.WriteString(value[:start])
		end := strings.IndexByte(value[start+1:], '>')
		if end >= 1 && utf8.RuneCountInString(value[start+1:start+1+end]) <= 4096 {
			result.WriteByte(' ')
			value = value[start+2+end:]
			continue
		}
		result.WriteByte('<')
		value = value[start+1:]
	}
	return result.String()
}

func direction(text string) string {
	normalized := strings.ToLower(text)
	for _, word := range incomeWords {
		if strings.Contains(normalized, word) {
			return "INCOME"
		}
	}
	for _, word := range expenseWords {
		if strings.Contains(normalized, word) {
			return "EXPENSE"
		}
	}
	return ""
}

func transactionAmount(text string) string {
	match := amountLabelPattern.FindStringSubmatch(text)
	if len(match) == 2 {
		return normalizeAmount(match[1])
	}
	match = currencyAmountPattern.FindStringSubmatch(text)
	if len(match) < 3 {
		return ""
	}
	value := match[1]
	if value == "" {
		value = match[2]
	}
	return normalizeAmount(value)
}

func normalizeAmount(value string) string {
	lastDot, lastComma := strings.LastIndex(value, "."), strings.LastIndex(value, ",")
	normalized := strings.ReplaceAll(value, ".", "")
	normalized = strings.ReplaceAll(normalized, ",", ".")
	if lastDot > lastComma {
		normalized = strings.ReplaceAll(value, ",", "")
	}
	amount, ok := new(big.Rat).SetString(normalized)
	if !ok || amount.Sign() <= 0 {
		return ""
	}
	return amount.FloatString(2)
}

func transactionDate(text string) *string {
	match := datePattern.FindStringSubmatch(text)
	if len(match) != 2 {
		return nil
	}
	parsed, err := time.Parse("2/1/2006", match[1])
	if err != nil {
		return nil
	}
	value := parsed.Format(time.DateOnly)
	return &value
}

func transactionTitle(text string) string {
	indices := merchantLabelPattern.FindStringIndex(text)
	if indices == nil {
		return "Movimiento desde Gmail"
	}
	start := indices[1]
	end := start + 80
	if end > len(text) {
		end = len(text)
	}
	value := text[start:end]
	if next := nextFieldPattern.FindStringIndex(value); next != nil {
		value = value[:next[0]]
	}
	value = sanitizeTitle(value)
	if value == "" {
		return "Movimiento desde Gmail"
	}
	runes := []rune(value)
	if len(runes) > 50 {
		return string(runes[:50])
	}
	return value
}

func sanitizeTitle(value string) string {
	var result strings.Builder
	for _, character := range value {
		if unicode.IsLetter(character) || unicode.IsDigit(character) || strings.ContainsRune(" .,'-()!?&@#%/+:_", character) {
			result.WriteRune(character)
		} else {
			result.WriteByte(' ')
		}
	}
	value = strings.TrimSpace(spacePattern.ReplaceAllString(result.String(), " "))
	return strings.Trim(value, ".,;:")
}
