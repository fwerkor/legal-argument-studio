param([switch]$Demo,[string]$Address="127.0.0.1:8765",[string]$Database="data/studio.db")
$ErrorActionPreference="Stop"
Set-Location $PSScriptRoot
if (-not (Get-Command go -ErrorAction SilentlyContinue)) { throw "请先安装 Go 1.25+：https://go.dev/dl/" }
go mod download
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
$argsList=@("run",".","-addr",$Address,"-db",$Database)
if ($Demo) { $argsList += "-demo" }
& go @argsList
exit $LASTEXITCODE
