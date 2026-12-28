# Roadmap histórico de migración (alcances 2–5)

Este documento conserva el plan de slices original y algunas secciones quedaron
obsoletas tras trabajo posterior. Para el estado actual de módulos y los
bloqueos para operar sin ECS, usa
[`docs/migration-independence.md`](migration-independence.md). CI valida la
calidad interna serverless; la comparación con el monolito es una herramienta
local aparte y no es requisito del workflow CI.

## Estado local del Alcance 2

Implementados los seis handlers de dominio, las 20 rutas GET, autorización
reutilizable, Terraform HTTP API/Cognito y pruebas de paridad local en Compose.
El estado **no es despliegue completo**: Lambda→Supabase desde la región real,
issuer/audiences de Cognito, authorizer/CORS/throttle en AWS y mediciones de
stage siguen pendientes. No empezar Alcance 3 hasta completar esas
verificaciones y revisar la propuesta de throttling de ADR-0003.

## Alcance 2 — API de solo lectura (GET) tras API Gateway

**Entra**

- Solo GET de dashboard (`balance`, `averages`, `recent-activity`,
  `budgets-health`), wallets (colección, detalle, info, gastos, ingresos,
  miembros), transacciones (global e historial por wallet), budgets (colección,
  detalle, wallet, status, resumen), categorías y notificaciones (lista y
  unread-count). No se implementan POST/PUT/PATCH/DELETE.
- Seis Lambdas alineadas a los dominios ya aceptados por ADR-0001:
  `dashboard`, `wallets`, `transactions`, `budgets`, `categories` y
  `notifications`.
- API Gateway HTTP API con JWT authorizer nativo Cognito. Go consume claims
  verificados y resuelve `sub` a `users.id`; la autorización de wallet/budget
  se centraliza y refleja el código del monolito.
- Consultas SQL explícitas con `pgx`, acceso al mismo PostgreSQL gobernado por
  Flyway, mínimo privilegio IAM, logs con retención de siete días y endpoint
  `execute-api` predeterminado. Sin DNS, Cloudflare ni migraciones.
- Conservar envelope, rutas, filtros, orden, paginación, errores, CORS,
  `Accept-Language` y comportamiento de auditoría de las lecturas.
- Pruebas de paridad por endpoint contra el monolito y handler Go; denegaciones
  de autorización incluidas. El pipeline valida Go, Postgres local y Terraform.
- Medición reproducible en un stage de cold starts, latencias por endpoint,
  conexiones a Postgres bajo concurrencia y memoria.

**Terminado cuando**

- El OpenAPI desplegado, pruebas de contrato por endpoint y casos negativos
  verifican método, path, filtros, payload, status y envelope contra el
  monolito.
- Se verifica conexión Lambda→pooler Supabase con TLS y el protocolo pgx
  elegido, además de límites reales de conexiones.
- Terraform valida y el stage reporta mediciones reales; cualquier medición no
  ejecutada queda declarada explícitamente como no realizada.

**Riesgos**

- Un fallo de aislamiento de wallet/budget expone datos financieros; cada
  consulta debe incorporar la identidad/autorización como predicado SQL.
- El OpenAPI del checkout se genera en runtime y el pooler/limites Supabase
  siguen pendientes de verificación.
- La limitación por ruta en API Gateway no replica las buckets en memoria por
  usuario del monolito; documentar el alcance de esa divergencia.
- No declarar paridad de stage sin despliegue y credenciales/principales de
  prueba disponibles.

## Alcance 3 — Escrituras financieras y módulos restantes

**Entra**

- Endpoints de escritura de wallets, gastos, ingresos, transferencias y
  budgets, además de funciones restantes de reporting/recurrencia que no
  quedaron cubiertas por el alcance 2.
- `internal/idempotency` queda conservado pero sin consumidores hasta este
  alcance; no agregar wiring o dependencias anticipadas durante el refactor
  de lecturas.
- Solo comenzar cuando se cierre la paridad de lectura; seguir ADR-0003 de
  idempotencia y locking financiero.

**Terminado cuando**

- Cada operación conserva autorización, payload y efectos financieros del
  monolito y dispone de pruebas de contrato/concurrencia.
- Transfers bloquean wallets pesimísticamente en orden determinista de UUID
  dentro de una transacción; no hay saldo parcial ni deadlock.
- Se verifica compatibilidad con el pooler compartido sin migraciones Go.

**Riesgos**

- Diferencias de redondeo, reglas de acceso compartido o lock ordering pueden
  corromper saldos.
- Doble escritura si se enruta tráfico a ambas implementaciones; no replicar
  peticiones con efectos.

## Alcance 4 — Receipts y procesamiento asíncrono

**Entra**

- Módulo `receipts`: carga/estado y procesamiento existente con S3, SQS, SNS y Textract.
- Módulo `gmail-imports`: Gmail API/OAuth, importación de adjuntos y procesamiento async compartido donde sea compatible.
- IAM limitado por bucket, colas, tópico y acciones exactas requeridas; no añadir workers permanentes.

**Terminado cuando**

- Pruebas de integración verifican callbacks duplicados, reintentos, DLQ/errores, limpieza de objetos temporales y transiciones de estado.
- El flujo conserva el resultado observable de OCR y su relación con incomes/expenses.
- Pruebas de permisos prueban que cada Lambda solo accede a sus recursos.

**Riesgos**

- Textract/S3/SQS/SNS generan cargos variables; hay que fijar límites y alarmas antes del rollout.
- Una falla entre efectos externos y DB puede dejar trabajos pendientes; definir recuperación antes de migrar.
- Gmail OAuth y tokens existentes requieren continuidad segura y pruebas con cuentas reales de staging.

## Alcance 5 — Suscripciones restantes, jobs y retiro del monolito

**Entra**

- Completar `subscription-webhooks` solo para proveedores aprobados y migrar operaciones restantes de suscripción/pagos.
- Sustituir `@Scheduled` por EventBridge Scheduler y/o Lambda invocada por eventos, con idempotencia y límites de concurrencia.
- Revisar auth, notificaciones, archivos, observabilidad y retirar rutas del monolito solo al cerrar la paridad. Legal y Contacto ya tienen handlers e infraestructura en el slice de `docs/legal-contact-parity.md`; su equivalencia de stage sigue pendiente.

**Terminado cuando**

- Todos los endpoints/jobs en el inventario tienen destino y owner; los jobs muestran ejecución única lógica, reintento y recuperación.
- No quedan rutas activas en el monolito fuera de una lista aprobada; se verifican métricas, rollback y retención de logs.
- Flyway continúa siendo la única fuente de cambios de esquema mientras exista convivencia.

**Riesgos**

- Jobs y pagos poseen efectos externos y ventanas temporales difíciles de reproducir.
- EventBridge, observabilidad y almacenamiento pueden añadir costes; estimar antes de habilitarlos.
- Apagar el monolito antes de completar callbacks, sesiones y tareas programadas puede dejar cuentas o pagos en estados inconsistentes.

