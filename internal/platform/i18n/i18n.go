package i18n

import (
	"fmt"
	"strconv"
	"strings"
)

var messages = map[string]map[string]string{
	"budget.created":            {"en": "Budget created successfully.", "es": "Presupuesto creado exitosamente."},
	"budget.amount.required":    {"en": "Budget amount is required.", "es": "El monto del presupuesto es obligatorio."},
	"budget.period.required":    {"en": "Budget period is required.", "es": "El período del presupuesto es obligatorio."},
	"budget.startDate.required": {"en": "Budget start date is required.", "es": "La fecha de inicio es obligatoria."},
	"budget.scope.required":     {"en": "Budget scope is required.", "es": "El alcance del presupuesto es obligatorio."},
	"budget.currency.required":  {"en": "Currency is required.", "es": "La moneda es obligatoria."},
	"budget.updated":            {"en": "Budget updated successfully.", "es": "Presupuesto actualizado exitosamente."},
	"budget.deleted":            {"en": "Budget deleted successfully.", "es": "Presupuesto eliminado exitosamente."},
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
	"wallet.created":                {"en": "Wallet created successfully.", "es": "Billetera creada."},
	"wallet.updated":                {"en": "Wallet modified successfully.", "es": "Billetera modificada."},
	"wallet.openingBalance.updated": {"en": "Opening balance updated.", "es": "Saldo inicial actualizado."},
	"wallet.member.removed":         {"en": "Member removed successfully.", "es": "Miembro eliminado."},
	"wallet.left":                   {"en": "You have left the wallet.", "es": "Has abandonado la billetera."},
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
	"wallet.owner.onlyUpdate": {
		"en": "Only owners can update the wallet.",
		"es": "Solo los propietarios pueden actualizar la billetera.",
	},
	"wallet.owner.onlyAction": {
		"en": "Only the wallet owner can perform this action.",
		"es": "Solo el propietario de la billetera puede realizar esta acción.",
	},
	"wallet.owner.cannotBeRemoved": {
		"en": "The wallet owner cannot be removed.",
		"es": "El propietario de la billetera no puede ser eliminado.",
	},
	"wallet.owner.cannotLeave": {
		"en": "The wallet owner cannot leave. Transfer ownership or delete the wallet instead.",
		"es": "El propietario no puede abandonar la billetera. Transfiere la propiedad o elimina la billetera en su lugar.",
	},
	"wallet.member.notFound": {
		"en": "Member not found.",
		"es": "Miembro no encontrado.",
	},
	"wallet.member.notAMember": {
		"en": "You are not a member of this wallet.",
		"es": "No eres miembro de esta billetera.",
	},
	"transaction.amount.required": {
		"en": "Amount is required.",
		"es": "El monto es obligatorio.",
	},
	"transaction.amount.tooSmall": {
		"en": "Amount must be at least 0.01.",
		"es": "El monto debe ser al menos 0.01.",
	},
	"transaction.amount.tooLarge": {
		"en": "Amount is too large.",
		"es": "El monto es demasiado grande.",
	},
	"transaction.amount.invalidFormat": {
		"en": "Invalid monetary format.",
		"es": "El formato monetario es inválido.",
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
