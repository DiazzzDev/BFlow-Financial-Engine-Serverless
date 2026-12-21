param(
    [int]$DurationSeconds = 180,
    [int]$IntervalSeconds = 1,
    [string]$OutputPath = (Join-Path $env:TEMP "bflow-read-api-connections.csv")
)

$required = @("PGHOST", "PGDATABASE", "PGUSER")
foreach ($name in $required) {
    if ([string]::IsNullOrWhiteSpace([Environment]::GetEnvironmentVariable($name))) {
        throw "$name must be set for the monitoring connection."
    }
}

$query = "SELECT to_char(clock_timestamp(), 'YYYY-MM-DD""T""HH24:MI:SS.MS TZH:TZM'), count(*) FROM pg_stat_activity WHERE datname = current_database() AND backend_type = 'client backend';"
"timestamp,client_connections" | Set-Content -Path $OutputPath -Encoding ascii
$deadline = (Get-Date).AddSeconds($DurationSeconds)
while ((Get-Date) -lt $deadline) {
    $sample = & psql -X -A -t -F "," -c $query
    if ($LASTEXITCODE -ne 0) {
        throw "psql failed while sampling PostgreSQL connections."
    }
    $sample.Trim() | Add-Content -Path $OutputPath -Encoding ascii
    Start-Sleep -Seconds $IntervalSeconds
}

Write-Output "Connection samples written to $OutputPath"
