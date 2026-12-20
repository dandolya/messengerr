$ErrorActionPreference = 'Stop'
Set-Location $PSScriptRoot
if (!(Test-Path .env)) {
  $password = [guid]::NewGuid().ToString('N') + [guid]::NewGuid().ToString('N')
  Set-Content .env "POSTGRES_PASSWORD=$password" -Encoding ascii
}
docker compose up -d --wait db
if ($LASTEXITCODE) { throw 'PostgreSQL unavailable' }
$password = (Get-Content .env | Where-Object { $_ -match '^POSTGRES_PASSWORD=' }) -replace '^POSTGRES_PASSWORD=', ''
$env:DATABASE_URL = "postgres://messenger:$password@127.0.0.1:55432/messenger?sslmode=disable"
pnpm.cmd --dir frontend install --frozen-lockfile --ignore-scripts
if ($LASTEXITCODE) { throw 'pnpm install failed' }
pnpm.cmd --dir frontend build
if ($LASTEXITCODE) { throw 'Frontend build failed' }
go run .
