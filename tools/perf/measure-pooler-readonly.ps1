[CmdletBinding()]
param(
    [ValidateRange(10, 300)]
    [int]$DurationSeconds = 60
)

$ErrorActionPreference = "Stop"
$connectionString = $env:BFLOW_POOLER_TEST_URL
if ([string]::IsNullOrWhiteSpace($connectionString)) {
    throw "BFLOW_POOLER_TEST_URL must contain the approved read-only pooler URL."
}

$connection = [Uri]$connectionString
if ($connection.Scheme -notin @("postgres", "postgresql")) {
    throw "BFLOW_POOLER_TEST_URL must be a PostgreSQL URL."
}
$credentials = [Uri]::UnescapeDataString($connection.UserInfo).Split(":", 2)
if ($credentials.Length -ne 2) {
    throw "BFLOW_POOLER_TEST_URL must include its database credentials."
}
$database = [Uri]::UnescapeDataString($connection.AbsolutePath.TrimStart("/"))
if ([string]::IsNullOrWhiteSpace($database)) {
    throw "BFLOW_POOLER_TEST_URL must include a database name."
}

$env:PGHOST = $connection.DnsSafeHost
$env:PGPORT = if ($connection.Port -gt 0) { "$($connection.Port)" } else { "5432" }
$env:PGDATABASE = $database
$env:PGUSER = $credentials[0]
$env:PGPASSWORD = $credentials[1]
$env:PGSSLMODE = "require"
$env:PGCONNECT_TIMEOUT = "5"
$env:PGOPTIONS = "-c default_transaction_read_only=on"
$env:PGAPPNAME = "bflow-pooler-readonly-measurement"

$readOnlyCheck = @"
SELECT (
    current_setting('transaction_read_only') = 'on'
    AND NOT role.rolsuper
    AND NOT role.rolcreatedb
    AND NOT role.rolcreaterole
    AND NOT role.rolbypassrls
    AND NOT EXISTS (
        SELECT 1
        FROM pg_class rel
        JOIN pg_namespace ns ON ns.oid = rel.relnamespace
        WHERE ns.nspname NOT IN ('pg_catalog', 'information_schema')
          AND ns.nspname NOT LIKE 'pg_%'
          AND rel.relkind IN ('r', 'p', 'v', 'm', 'f')
          AND (
              has_table_privilege(current_user, rel.oid, 'INSERT')
              OR has_table_privilege(current_user, rel.oid, 'UPDATE')
              OR has_table_privilege(current_user, rel.oid, 'DELETE')
              OR has_table_privilege(current_user, rel.oid, 'TRUNCATE')
          )
    )
)
FROM pg_roles role
WHERE role.rolname = current_user;
"@
$preflight = & psql -X -A -t -v ON_ERROR_STOP=1 -c $readOnlyCheck
if ($LASTEXITCODE -ne 0) {
    throw "psql read-only preflight failed."
}
if ($preflight.Trim() -ne "t") {
    throw "The connected role is elevated or has DML privileges; measurement stopped."
}

Write-Output "Read-only preflight passed. Starting pgbench with a fixed maximum of 5 clients."
& pgbench -n -S -c 5 -j 5 -T $DurationSeconds
if ($LASTEXITCODE -ne 0) {
    throw "pgbench failed while measuring the read-only pooler."
}
