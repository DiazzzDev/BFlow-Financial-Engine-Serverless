package i18n

import (
	"fmt"
	"strconv"
	"strings"
)

var messages = map[string]map[string]string{
	"subscription.list.retrieved":               {"en": "Subscriptions retrieved.", "es": "Suscripciones obtenidas."},
	"subscription.current.retrieved":            {"en": "Current subscription retrieved.", "es": "Suscripción actual obtenida."},
	"subscription.checkout.created":             {"en": "Checkout created.", "es": "Checkout creado."},
	"subscription.canceled":                     {"en": "Subscription canceled.", "es": "Suscripción cancelada."},
	"subscription.portal.created":               {"en": "Current subscription retrieved.", "es": "Suscripción actual obtenida."},
	"notification.subscriptionRenewal.title":    {"en": "Your subscription is renewing soon", "es": "Próximo cobro de tu suscripción"},
	"notification.subscriptionRenewal.message":  {"en": "Your %s plan is due for renewal on %s. Review or update your subscription before then.", "es": "Tu plan %s tiene su próximo cobro el %s. Puedes revisar o actualizar tu suscripción antes de esa fecha."},
	"file.presignedUpload.generated":            {"en": "File upload URL generated.", "es": "URL de carga generada."},
	"file.upload.completed":                     {"en": "File upload completed.", "es": "Carga de archivo completada."},
	"file.presignedDownload.generated":          {"en": "Presigned download URL generated successfully.", "es": "URL de descarga prefirmada generada exitosamente."},
	"file.accessDenied":                         {"en": "File not found or access denied.", "es": "Archivo no encontrado o acceso denegado."},
	"file.download.notAvailable":                {"en": "File is not available for download (status: %s).", "es": "El archivo no está disponible para descarga (estado: %s)."},
	"receipt.registered":                        {"en": "Receipt registered; awaiting processing.", "es": "Recibo registrado; en espera de procesamiento."},
	"transactionImport.processed":               {"en": "CSV import processed", "es": "CSV import processed"},
	"receipt.status.retrieved":                  {"en": "Receipt status retrieved.", "es": "Estado del recibo obtenido."},
	"receipt.confirmed":                         {"en": "Receipt confirmed.", "es": "Recibo confirmado."},
	"receipt.discarded":                         {"en": "Receipt discarded.", "es": "Recibo descartado."},
	"legal.document.retrieved":                  {"en": "Legal document retrieved.", "es": "Documento legal obtenido."},
	"gmail.status.retrieved":                    {"en": "Gmail status retrieved.", "es": "Estado de Gmail obtenido."},
	"gmail.connect.started":                     {"en": "Gmail authorization started.", "es": "Autorización de Gmail iniciada."},
	"gmail.sync.queued":                         {"en": "Gmail search finished; attachment analysis continues in the background.", "es": "La búsqueda de Gmail terminó; el análisis sigue en segundo plano."},
	"gmail.imports.retrieved":                   {"en": "Gmail imports retrieved.", "es": "Importaciones de Gmail obtenidas."},
	"gmail.provider.unavailable":                {"en": "Gmail provider is unavailable.", "es": "El proveedor de Gmail no está disponible."},
	"gmail.expense.description":                 {"en": "Automatically imported from Gmail", "es": "Importado automáticamente desde Gmail"},
	"notification.gmailExpense.title":           {"en": "Expense registered", "es": "Gasto registrado"},
	"notification.gmailExpense.message":         {"en": "An expense was automatically registered from Gmail.", "es": "Se registró un gasto automáticamente desde Gmail."},
	"notification.gmailIncome.title":            {"en": "Income registered", "es": "Ingreso registrado"},
	"notification.gmailIncome.message":          {"en": "An income was automatically registered from Gmail.", "es": "Se registró un ingreso automáticamente desde Gmail."},
	"legal.document.notFound":                   {"en": "Legal document not found.", "es": "Documento legal no encontrado."},
	"legal.language.unsupported":                {"en": "Unsupported legal document language.", "es": "Idioma del documento legal no compatible."},
	"income.created":                            {"en": "Income created successfully.", "es": "Ingreso creado."},
	"income.updated":                            {"en": "Income updated successfully.", "es": "Ingreso actualizado."},
	"expense.created":                           {"en": "Expense created successfully.", "es": "Gasto creado."},
	"expense.updated":                           {"en": "Expense updated successfully.", "es": "Gasto actualizado."},
	"income.notFound":                           {"en": "Income not found.", "es": "Ingreso no encontrado."},
	"expense.notFound":                          {"en": "Expense not found.", "es": "Gasto no encontrado."},
	"category.notFound":                         {"en": "Category not found.", "es": "Categoría no encontrada."},
	"wallet.notFound":                           {"en": "Wallet not found.", "es": "Billetera no encontrada."},
	"noWalletFound":                             {"en": "No wallet found.", "es": "No se encontró ninguna billetera."},
	"wallet.origin.notFound":                    {"en": "Origin wallet not found.", "es": "Billetera de origen no encontrada."},
	"wallet.target.notFound":                    {"en": "Target wallet not found.", "es": "Billetera de destino no encontrada."},
	"transfer.completed":                        {"en": "Transfer completed successfully.", "es": "Transferencia completada."},
	"transfers.retrieved":                       {"en": "Transfers retrieved successfully.", "es": "Transferencias obtenidas."},
	"subscription.plan.list.retrieved":          {"en": "Available plans retrieved.", "es": "Planes disponibles obtenidos."},
	"subscription.plan.retrieved":               {"en": "Plan retrieved.", "es": "Plan obtenido."},
	"transfer.sameWallet":                       {"en": "Cannot transfer to the same wallet.", "es": "No se puede transferir a la misma billetera."},
	"transfer.currencyMismatch":                 {"en": "Origin and destination wallets must use the same currency.", "es": "Las billeteras de origen y destino deben usar la misma moneda."},
	"transfer.amount.mustBePositive":            {"en": "Amount must be greater than zero.", "es": "El monto debe ser mayor que cero."},
	"wallet.balance.insufficientForAdjustment":  {"en": "Insufficient balance for adjustment.", "es": "Saldo insuficiente para el ajuste."},
	"category.invalidType.expense":              {"en": "Category must be of type EXPENSE, but got %s.", "es": "La categoría debe ser de tipo EXPENSE, pero es %s."},
	"category.invalidType.income":               {"en": "Category must be of type INCOME, but got %s.", "es": "La categoría debe ser de tipo INCOME, pero es %s."},
	"transaction.title.required":                {"en": "Title is required.", "es": "El título es obligatorio."},
	"transaction.title.size":                    {"en": "Title must be between 1 and 50 characters.", "es": "El título debe tener entre 1 y 50 caracteres."},
	"transaction.title.invalidCharacters":       {"en": "Title contains invalid characters.", "es": "El título contiene caracteres inválidos."},
	"transaction.description.size":              {"en": "Description must not exceed 100 characters.", "es": "La descripción no puede superar los 100 caracteres."},
	"transaction.description.invalidCharacters": {"en": "Description contains invalid characters.", "es": "La descripción contiene caracteres inválidos."},
	"transaction.walletId.required":             {"en": "Wallet is required.", "es": "La billetera es obligatoria."},
	"transaction.recurrencePattern.invalid":     {"en": "Recurrence pattern must be DAILY, WEEKLY, MONTHLY, or YEARLY.", "es": "El patrón de recurrencia debe ser DAILY, WEEKLY, MONTHLY o YEARLY."},
	"transaction.date.required":                 {"en": "Date is required.", "es": "La fecha es obligatoria."},
	"transaction.date.outOfRange":               {"en": "Date must be between 50 years ago and today in the El Salvador business time zone.", "es": "La fecha debe estar entre hace 50 años y hoy, según la zona horaria de El Salvador."},
	"transaction.date.outOfRangeWithBounds":     {"en": "Date must be between {0} and {1} in the El Salvador business time zone.", "es": "La fecha debe estar entre {0} y {1}, según la zona horaria de El Salvador."},
	"recurring.recurrencePattern.required":      {"en": "recurrencePattern is required when recurring=true.", "es": "recurrencePattern es obligatorio cuando recurring=true."},
	"recurring.recurrencePattern.unsupported":   {"en": "Unsupported recurrencePattern '%s'. Supported values: DAILY, WEEKLY, MONTHLY, YEARLY.", "es": "Patrón de recurrencia no soportado '%s'. Valores permitidos: DAILY, WEEKLY, MONTHLY, YEARLY."},
	"recurring.notFound":                        {"en": "Recurring transaction not found.", "es": "Transacción recurrente no encontrada."},
	"recurring.type.required":                   {"en": "Type (EXPENSE or INCOME) is required.", "es": "El tipo (EXPENSE o INCOME) es obligatorio."},
	"recurring.frequency.required":              {"en": "Frequency is required. Allowed values: DAILY, WEEKLY, MONTHLY, YEARLY.", "es": "La frecuencia es obligatoria. Valores permitidos: DAILY, WEEKLY, MONTHLY, YEARLY."},
	"recurring.intervalValue.invalid":           {"en": "Interval must be between 1 and 365.", "es": "El intervalo debe estar entre 1 y 365."},
	"recurring.endDate.beforeStart":             {"en": "End date cannot be before the start date. Leave it empty for an indefinite recurrence.", "es": "La fecha de finalización no puede ser anterior a la fecha de inicio. Déjala vacía para una recurrencia indefinida."},
	"subscription.noActiveSubscription":         {"en": "User has no active subscription.", "es": "El usuario no tiene una suscripción activa."},
	"subscription.plan.noFeatureConfig":         {"en": "Recurring transaction feature configuration is missing.", "es": "Falta la configuración de la función de transacciones recurrentes."},
	"subscription.plan.featureNotIncluded":      {"en": "Your plan does not include %s.", "es": "Tu plan no incluye %s."},
	"subscription.plan.limitReached":            {"en": "You've reached the limit of %s %s.", "es": "Alcanzaste el límite de %s %s."},
	"budget.created":                            {"en": "Budget created successfully.", "es": "Presupuesto creado exitosamente."},
	"budget.amount.required":                    {"en": "Budget amount is required.", "es": "El monto del presupuesto es obligatorio."},
	"budget.period.required":                    {"en": "Budget period is required.", "es": "El período del presupuesto es obligatorio."},
	"budget.startDate.required":                 {"en": "Budget start date is required.", "es": "La fecha de inicio es obligatoria."},
	"budget.scope.required":                     {"en": "Budget scope is required.", "es": "El alcance del presupuesto es obligatorio."},
	"budget.currency.required":                  {"en": "Currency is required.", "es": "La moneda es obligatoria."},
	"budget.updated":                            {"en": "Budget updated successfully.", "es": "Presupuesto actualizado exitosamente."},
	"budget.deleted":                            {"en": "Budget deleted successfully.", "es": "Presupuesto eliminado exitosamente."},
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
	"notification.markedRead":          {"en": "Notification marked as read.", "es": "Notificación marcada como leída."},
	"notification.device.registered":   {"en": "Notification device registered.", "es": "Dispositivo de notificaciones registrado."},
	"notification.device.unregistered": {"en": "Notification device unregistered.", "es": "Dispositivo de notificaciones eliminado."},
	"wallet.list.retrieved": {
		"en": "Wallets retrieved successfully.",
		"es": "Billeteras obtenidas.",
	},
	"wallet.created":                    {"en": "Wallet created successfully.", "es": "Billetera creada."},
	"wallet.updated":                    {"en": "Wallet modified successfully.", "es": "Billetera modificada."},
	"wallet.openingBalance.updated":     {"en": "Opening balance updated.", "es": "Saldo inicial actualizado."},
	"wallet.member.removed":             {"en": "Member removed successfully.", "es": "Miembro eliminado."},
	"wallet.collaborators.retrieved":    {"en": "Collaborators retrieved.", "es": "Colaboradores obtenidos."},
	"wallet.invitation.sent":            {"en": "Wallet invitation sent.", "es": "Invitación de billetera enviada."},
	"wallet.invitation.accepted":        {"en": "Wallet invitation accepted.", "es": "Invitación de billetera aceptada."},
	"wallet.invitation.rejected":        {"en": "Wallet invitation rejected.", "es": "Invitación de billetera rechazada."},
	"wallet.invitation.canceled":        {"en": "Wallet invitation canceled.", "es": "Invitación de billetera cancelada."},
	"wallet.invitations.retrieved":      {"en": "Wallet invitations retrieved.", "es": "Invitaciones de billetera obtenidas."},
	"wallet.invitations.sent.retrieved": {"en": "Sent wallet invitations retrieved.", "es": "Invitaciones enviadas obtenidas."},
	"wallet.left":                       {"en": "You have left the wallet.", "es": "Has abandonado la billetera."},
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
	"auth.sync": {
		"en": "Authentication synchronized successfully.",
		"es": "Autenticación sincronizada exitosamente.",
	},
	"user.profile.retrieved": {
		"en": "User profile retrieved successfully.",
		"es": "Perfil de usuario obtenido exitosamente.",
	},
	"user.profile.updated": {
		"en": "User profile updated successfully.",
		"es": "Perfil de usuario actualizado exitosamente.",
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
