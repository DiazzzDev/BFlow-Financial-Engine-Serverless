data "aws_caller_identity" "current" {}
data "aws_partition" "current" {}

locals {
  log_group_name = "/aws/lambda/${var.function_name}"
  parameter_arns = [
    "arn:${data.aws_partition.current.partition}:ssm:${var.aws_region}:${data.aws_caller_identity.current.account_id}:parameter${var.database_url_parameter_name}",
    "arn:${data.aws_partition.current.partition}:ssm:${var.aws_region}:${data.aws_caller_identity.current.account_id}:parameter${var.polar_secret_parameter_name}",
  ]
}

resource "aws_cloudwatch_log_group" "subscription_webhooks" {
  name              = local.log_group_name
  retention_in_days = 7
  tags              = var.tags
}

resource "aws_iam_role" "subscription_webhooks" {
  name = "${var.function_name}-execution"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect = "Allow"
      Principal = {
        Service = "lambda.amazonaws.com"
      }
      Action = "sts:AssumeRole"
    }]
  })
  tags = var.tags
}

resource "aws_iam_role_policy" "subscription_webhooks" {
  name = "${var.function_name}-runtime"
  role = aws_iam_role.subscription_webhooks.id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid      = "WriteFunctionLogs"
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "${aws_cloudwatch_log_group.subscription_webhooks.arn}:*"
      },
      {
        Sid      = "ReadConfiguredParameters"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter"]
        Resource = local.parameter_arns
      },
      {
        Sid      = "DecryptConfiguredSecureStrings"
        Effect   = "Allow"
        Action   = ["kms:Decrypt"]
        Resource = "*"
        Condition = {
          StringEquals = {
            "kms:ViaService" = "ssm.${var.aws_region}.${data.aws_partition.current.dns_suffix}"
          }
          "ForAnyValue:StringEquals" = {
            "kms:EncryptionContext:PARAMETER_ARN" = local.parameter_arns
          }
        }
      }
    ]
  })
}

resource "aws_lambda_function" "subscription_webhooks" {
  function_name                  = var.function_name
  role                           = aws_iam_role.subscription_webhooks.arn
  filename                       = var.lambda_zip_path
  source_code_hash               = filebase64sha256(var.lambda_zip_path)
  handler                        = "bootstrap"
  runtime                        = "provided.al2023"
  architectures                  = ["arm64"]
  memory_size                    = 128
  timeout                        = 15
  reserved_concurrent_executions = var.reserved_concurrent_executions

  environment {
    variables = {
      DATABASE_URL_PARAMETER_NAME         = var.database_url_parameter_name
      POLAR_WEBHOOK_SECRET_PARAMETER_NAME = var.polar_secret_parameter_name
      DB_POOL_MAX_CONNS                   = tostring(var.db_pool_max_conns)
      LOG_LEVEL                           = "INFO"
    }
  }

  depends_on = [aws_cloudwatch_log_group.subscription_webhooks]
  tags       = var.tags
}

resource "aws_lambda_function_url" "subscription_webhooks" {
  function_name      = aws_lambda_function.subscription_webhooks.function_name
  authorization_type = "NONE"
}

resource "aws_lambda_permission" "public_function_url" {
  statement_id           = "AllowPublicFunctionURL"
  action                 = "lambda:InvokeFunctionUrl"
  function_name          = aws_lambda_function.subscription_webhooks.function_name
  principal              = "*"
  function_url_auth_type = "NONE"
}

resource "aws_lambda_permission" "public_function_url_invoke" {
  statement_id             = "AllowPublicInvokeViaFunctionURL"
  action                   = "lambda:InvokeFunction"
  function_name            = aws_lambda_function.subscription_webhooks.function_name
  principal                = "*"
  function_url_auth_type   = "NONE"
  invoked_via_function_url = true
}

locals {
  read_domains = toset([
    "dashboard",
    "wallets",
    "transactions",
    "budgets",
    "categories",
    "notifications",
    "files",
    "receipts",
  ])
  read_log_group_names = {
    for domain in local.read_domains :
    domain => "/aws/lambda/bflow-${domain}"
  }
  read_parameter_arn  = "arn:${data.aws_partition.current.partition}:ssm:${var.aws_region}:${data.aws_caller_identity.current.account_id}:parameter${var.database_url_parameter_name}"
  read_parameter_arns = [local.read_parameter_arn]
  read_routes = {
    "POST /api/v1/files/presigned-upload"           = "files"
    "POST /api/v1/files/{id}/complete"              = "files"
    "POST /api/v1/receipts"                         = "receipts"
    "GET /api/v1/receipts/{id}"                     = "receipts"
    "POST /api/v1/receipts/{id}/confirm"            = "receipts"
    "DELETE /api/v1/receipts/{id}"                  = "receipts"
    "GET /api/v1/dashboard/balance"                 = "dashboard"
    "GET /api/v1/dashboard/averages"                = "dashboard"
    "GET /api/v1/dashboard/recent-activity"         = "dashboard"
    "GET /api/v1/dashboard/budgets-health"          = "dashboard"
    "GET /api/v1/wallets"                           = "wallets"
    "GET /api/v1/wallets/{id}"                      = "wallets"
    "GET /api/v1/wallets/{id}/info"                 = "wallets"
    "GET /api/v1/wallets/{id}/expenses"             = "wallets"
    "GET /api/v1/wallets/{id}/incomes"              = "wallets"
    "GET /api/v1/wallets/{id}/members"              = "wallets"
    "GET /api/v1/transactions"                      = "transactions"
    "GET /api/v1/wallets/{walletId}/transactions"   = "transactions"
    "GET /api/v1/budgets"                           = "budgets"
    "GET /api/v1/budgets/{id}/detail"               = "budgets"
    "GET /api/v1/budgets/wallet/{walletId}"         = "budgets"
    "GET /api/v1/budgets/{id}/status"               = "budgets"
    "GET /api/v1/budgets/wallet/{walletId}/summary" = "budgets"
    "GET /api/v1/categories"                        = "categories"
    "GET /api/v1/notifications"                     = "notifications"
    "GET /api/v1/notifications/unread-count"        = "notifications"
  }
  read_routes_v2 = {
    for route, domain in local.read_routes : replace(route, "/api/v1/", "/api/v2/") => domain
  }
  all_read_routes = merge(local.read_routes, local.read_routes_v2)
  read_files_statements = [
    {
      Sid      = "ReceiptStorageObjectAccess"
      Effect   = "Allow"
      Action   = ["s3:PutObject", "s3:GetObject", "s3:DeleteObject"]
      Resource = "arn:${data.aws_partition.current.partition}:s3:::${var.receipt_storage_bucket}/users/*"
    },
    {
      Sid      = "ModerateReceiptImages"
      Effect   = "Allow"
      Action   = ["rekognition:DetectModerationLabels"]
      Resource = "*"
    }
  ]
  read_receipt_statements = [
    {
      Sid      = "PublishReceiptOCRRequest"
      Effect   = "Allow"
      Action   = ["sqs:SendMessage"]
      Resource = aws_sqs_queue.receipt_ocr_requests.arn
    },
    {
      Sid      = "ReceiptStorageObjectDelete"
      Effect   = "Allow"
      Action   = ["s3:DeleteObject"]
      Resource = "arn:${data.aws_partition.current.partition}:s3:::${var.receipt_storage_bucket}/users/*"
    },
    {
      Sid      = "SendReceiptTransactionEmail"
      Effect   = "Allow"
      Action   = ["ses:SendEmail"]
      Resource = [var.ses_from_identity_arn]
    }
  ]
  read_domain_environment = {
    users = {
      COGNITO_USER_POOL_ID = var.cognito_user_pool_id
      COGNITO_CLIENT_IDS   = join(",", [var.cognito_web_client_id, var.cognito_mobile_client_id, var.cognito_mcp_client_id])
    }
    files = { RECEIPT_STORAGE_BUCKET = var.receipt_storage_bucket }
    receipts = {
      RECEIPT_STORAGE_BUCKET         = var.receipt_storage_bucket
      RECEIPT_OCR_REQUESTS_QUEUE_URL = aws_sqs_queue.receipt_ocr_requests.url
      APP_FRONTEND_URL               = var.email_frontend_url
      APP_EMAIL_LOGO_URL             = var.email_logo_url
      SUPPORT_EMAIL                  = var.support_email
    }
  }
}

resource "aws_cloudwatch_log_group" "read_api" {
  for_each          = local.read_domains
  name              = local.read_log_group_names[each.key]
  retention_in_days = 7
  tags              = var.tags
}

resource "aws_iam_role" "read_api" {
  for_each = local.read_domains
  name     = "bflow-${each.key}-execution"
  assume_role_policy = jsonencode({
    Version = "2012-10-17"
    Statement = [{
      Effect = "Allow"
      Principal = {
        Service = "lambda.amazonaws.com"
      }
      Action = "sts:AssumeRole"
    }]
  })
  tags = var.tags
}

resource "aws_iam_role_policy" "read_api" {
  for_each = local.read_domains
  name     = "bflow-${each.key}-runtime"
  role     = aws_iam_role.read_api[each.key].id
  policy = jsonencode({
    Version = "2012-10-17"
    Statement = [
      {
        Sid      = "WriteFunctionLogs"
        Effect   = "Allow"
        Action   = ["logs:CreateLogStream", "logs:PutLogEvents"]
        Resource = "${aws_cloudwatch_log_group.read_api[each.key].arn}:*"
      },
      {
        Sid      = "ReadConfiguredDatabaseParameter"
        Effect   = "Allow"
        Action   = ["ssm:GetParameter"]
        Resource = local.read_parameter_arns
      },
      {
        Sid      = "DecryptConfiguredDatabaseParameter"
        Effect   = "Allow"
        Action   = ["kms:Decrypt"]
        Resource = "*"
        Condition = {
          StringEquals = {
            "kms:ViaService" = "ssm.${var.aws_region}.${data.aws_partition.current.dns_suffix}"
          }
          "ForAnyValue:StringEquals" = {
            "kms:EncryptionContext:PARAMETER_ARN" = local.read_parameter_arns
          }
        }
      },
      [for statement in local.read_files_statements : statement if each.key == "files"],
      [for statement in local.read_receipt_statements : statement if each.key == "receipts"],
      [for statement in local.notification_runtime_statements : statement if each.key == "receipts"]
    ]
  })
}

resource "aws_lambda_function" "read_api" {
  for_each                       = local.read_domains
  function_name                  = "bflow-${each.key}"
  role                           = aws_iam_role.read_api[each.key].arn
  filename                       = "${path.module}/${var.read_lambda_zip_paths[each.key]}"
  source_code_hash               = filebase64sha256("${path.module}/${var.read_lambda_zip_paths[each.key]}")
  handler                        = "bootstrap"
  runtime                        = "provided.al2023"
  architectures                  = ["arm64"]
  memory_size                    = var.read_lambda_memory_size
  timeout                        = 15
  reserved_concurrent_executions = -1

  environment {
    variables = merge({
      DATABASE_URL_PARAMETER_NAME = var.database_url_parameter_name
      DB_POOL_MAX_CONNS           = tostring(var.db_pool_max_conns)
      LOG_LEVEL                   = "INFO"
    }, lookup(local.read_domain_environment, each.key, {}))
  }

  depends_on = [aws_cloudwatch_log_group.read_api]
  tags       = var.tags
}

resource "aws_apigatewayv2_api" "read_api" {
  name                         = "bflow-read-api"
  protocol_type                = "HTTP"
  disable_execute_api_endpoint = false

  cors_configuration {
    allow_credentials = true
    allow_headers = [
      "Content-Type",
      "Accept",
      "Authorization",
      "X-CSRF-TOKEN",
      "Idempotency-Key",
    ]
    allow_methods = ["GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"]
    allow_origins = [
      "http://localhost:5173",
      "http://localhost:5174",
      "http://127.0.0.1:5173",
      "http://127.0.0.1:5174",
      "https://bflow-2why.onrender.com",
      "https://www.bflow-studio.com",
    ]
    expose_headers = ["Set-Cookie"]
  }
  tags = var.tags
}

resource "aws_cloudwatch_log_group" "read_api_gateway" {
  name              = "/aws/apigateway/bflow-read-api"
  retention_in_days = 7
  tags              = var.tags
}

resource "aws_apigatewayv2_authorizer" "cognito" {
  api_id           = aws_apigatewayv2_api.read_api.id
  name             = "cognito-jwt"
  authorizer_type  = "JWT"
  identity_sources = ["$request.header.Authorization"]

  jwt_configuration {
    audience = [
      var.cognito_web_client_id,
      var.cognito_mobile_client_id,
      var.cognito_mcp_client_id,
    ]
    issuer = "https://cognito-idp.${var.aws_region}.amazonaws.com/${var.cognito_user_pool_id}"
  }
}

resource "aws_apigatewayv2_integration" "read_api" {
  for_each = local.read_domains
  api_id   = aws_apigatewayv2_api.read_api.id

  integration_type       = "AWS_PROXY"
  integration_method     = "POST"
  integration_uri        = aws_lambda_function.read_api[each.key].invoke_arn
  payload_format_version = "2.0"
  timeout_milliseconds   = 30000
}

resource "aws_apigatewayv2_route" "read_api" {
  for_each  = local.all_read_routes
  api_id    = aws_apigatewayv2_api.read_api.id
  route_key = each.key
  target    = "integrations/${aws_apigatewayv2_integration.read_api[each.value].id}"

  authorization_type = "JWT"
  authorizer_id      = aws_apigatewayv2_authorizer.cognito.id
}

resource "aws_lambda_permission" "read_api" {
  for_each      = local.all_read_routes
  statement_id  = "AllowReadRoute-${substr(sha1(each.key), 0, 12)}"
  action        = "lambda:InvokeFunction"
  function_name = aws_lambda_function.read_api[each.value].function_name
  principal     = "apigateway.amazonaws.com"
  source_arn    = "${aws_apigatewayv2_api.read_api.execution_arn}/*/GET/${replace(replace(trimprefix(each.key, "GET "), "{id}", "*"), "{walletId}", "*")}"
}

resource "aws_apigatewayv2_stage" "read_api" {
  api_id      = aws_apigatewayv2_api.read_api.id
  name        = var.read_api_stage_name
  auto_deploy = true
  tags        = var.tags

  access_log_settings {
    destination_arn = aws_cloudwatch_log_group.read_api_gateway.arn
    format = jsonencode({
      requestId       = "$context.requestId"
      routeKey        = "$context.routeKey"
      status          = "$context.status"
      integration     = "$context.integration.status"
      responseLatency = "$context.responseLatency"
    })
  }

  dynamic "route_settings" {
    for_each = merge(
      { for route, domain in local.all_read_routes : route => {
        rate  = var.read_api_throttling_rate_limit
        burst = var.read_api_throttling_burst_limit
      } },
      { for route, domain in local.write_routes : route => {
        rate  = var.write_api_throttling_rate_limit
        burst = var.write_api_throttling_burst_limit
      } }
    )
    content {
      route_key                = route_settings.key
      detailed_metrics_enabled = false
      throttling_burst_limit   = route_settings.value.burst
      throttling_rate_limit    = route_settings.value.rate
    }
  }
}
