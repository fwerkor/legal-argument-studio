param(
  [switch]$Demo,
  [string]$Address="127.0.0.1:8765",
  [string]$Database="data/studio.db",
  [ValidateSet("sqlite","mysql","postgresql")][string]$DatabaseDriver="sqlite"
)
$ErrorActionPreference="Stop"
Set-Location $PSScriptRoot
if (-not (Get-Command go -ErrorAction SilentlyContinue)) { throw "请先安装 Go 1.25+：https://go.dev/dl/" }
go mod download
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
if ($env:LEGALSTUDIO_DB_DRIVER -and -not $PSBoundParameters.ContainsKey("DatabaseDriver")) { $DatabaseDriver=$env:LEGALSTUDIO_DB_DRIVER }
if ($env:LEGALSTUDIO_DB -and -not $PSBoundParameters.ContainsKey("Database")) { $Database=$env:LEGALSTUDIO_DB }
$argsList=@("run",".","-addr",$Address,"-db",$Database,"-db-driver",$DatabaseDriver)
if ($Demo) { $argsList += "-demo" }
& go @argsList
exit $LASTEXITCODE
