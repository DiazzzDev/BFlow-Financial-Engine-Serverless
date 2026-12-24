package i18n

import (
	"fmt"
	"strconv"
	"strings"
)

var messages = map[string]map[string]string{
	"category.created": {
		"en": "Category created.",
		"es": "Categoría creada.",
	},
	"category.name.required": {
		"en": "Category name is required.",
		"es": "El nombre de la categoría es obligatorio.",
	},
	"category.retrieved": {
		"en": "Categories retrieved.",
		"es": "Categorías obtenidas.",
	},
	"notification.list.retrieved": {
		"en": "Notifications retrieved.",
		"es": "Notificaciones obtenidas.",
	},
	"notification.unreadCount.retrieved": {
		"en": "Unread count retrieved.",
		"es": "Conteo de no leídas obtenido.",
	},
	"wallet.list.retrieved": {
		"en": "Wallets retrieved successfully.",
		"es": "Billeteras obtenidas.",
	},
	"wallet.retrieved": {
		"en": "Wallet retrieved successfully.",
		"es": "Billetera obtenida.",
	},
	"wallet.info.retrieved": {
		"en": "Wallet info retrieved successfully.",
		"es": "Información de billetera obtenida.",
	},
	"wallet.expenses.retrieved": {
		"en": "Wallet expenses retrieved successfully.",
		"es": "Gastos de la billetera obtenidos.",
	},
	"wallet.incomes.retrieved": {
		"en": "Wallet incomes retrieved successfully.",
		"es": "Ingresos de la billetera obtenidos.",
	},
	"wallet.members.retrieved": {
		"en": "Wallet members retrieved successfully.",
		"es": "Miembros de la billetera obtenidos.",
	},
	"wallet.accessDenied": {
		"en": "You don''t have access to this wallet.",
		"es": "No tienes acceso a esta billetera.",
	},
	"transactionHistory.retrieved": {
		"en": "Transaction history retrieved successfully.",
		"es": "Historial de transacciones obtenido.",
	},
	"transactionHistory.wallet.retrieved": {
		"en": "Wallet transaction history retrieved successfully.",
		"es": "Historial de transacciones de la billetera obtenido.",
	},
	"budget.list.retrieved": {
		"en": "Budgets retrieved successfully.",
		"es": "Presupuestos obtenidos exitosamente.",
	},
	"budget.detail.retrieved": {
		"en": "Budget detail retrieved successfully.",
		"es": "Detalle de presupuesto obtenido exitosamente.",
	},
	"budget.status.retrieved": {
		"en": "Budget status retrieved successfully.",
		"es": "Estado del presupuesto obtenido exitosamente.",
	},
	"budget.summary.retrieved": {
		"en": "Budget summary retrieved successfully.",
		"es": "Resumen de presupuesto obtenido exitosamente.",
	},
	"dashboard.balance.retrieved": {
		"en": "Balance summary retrieved successfully.",
		"es": "Resumen de saldo obtenido.",
	},
	"dashboard.averages.retrieved": {
		"en": "Averages retrieved successfully.",
		"es": "Promedios obtenidos.",
	},
	"dashboard.recentActivity.retrieved": {
		"en": "Recent activity retrieved successfully.",
		"es": "Actividad reciente obtenida.",
	},
	"dashboard.budgetsHealth.retrieved": {
		"en": "Budgets health retrieved successfully.",
		"es": "Estado de presupuestos obtenido.",
	},
	"user.accountNotActive": {
		"en": "User account is not active.",
		"es": "La cuenta del usuario no está activa.",
	},
}

func Language(headers map[string]string) string {
	for key, value := range headers {
		if strings.EqualFold(key, "Accept-Language") {
			bestQuality := -1.0
			language := "es"
			for _, preference := range strings.Split(value, ",") {
				parts := strings.Split(preference, ";")
				tag := strings.ToLower(strings.TrimSpace(parts[0]))
				quality := 1.0
				for _, parameter := range parts[1:] {
					parameter = strings.TrimSpace(parameter)
					if strings.HasPrefix(parameter, "q=") {
						parsed, err := strconv.ParseFloat(strings.TrimPrefix(parameter, "q="), 64)
						if err != nil || parsed < 0 || parsed > 1 {
							quality = 0
						} else {
							quality = parsed
						}
					}
				}
				candidate := ""
				if strings.HasPrefix(tag, "en") {
					candidate = "en"
				} else if strings.HasPrefix(tag, "es") {
					candidate = "es"
				}
				if candidate != "" && quality > bestQuality {
					language = candidate
					bestQuality = quality
				}
			}
			return language
		}
	}
	return "es"
}

func Message(key, language string) (string, error) {
	if byLanguage, ok := messages[key]; ok {
		if message, ok := byLanguage[language]; ok {
			return message, nil
		}
	}
	return "", fmt.Errorf("localized message %q is unavailable for language %q", key, language)
}
