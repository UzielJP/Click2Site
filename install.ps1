# Script de instalación para prompt2site (Windows)
# Uso en PowerShell:
#   irm https://raw.githubusercontent.com/UzielJP/prompt2site/main/install.ps1 | iex

$ErrorActionPreference = 'Stop'

$Repo = if ($env:PROMPT2SITE_REPO) { $env:PROMPT2SITE_REPO } else { "UzielJP/prompt2site" }
$Version = if ($env:PROMPT2SITE_VERSION) { $env:PROMPT2SITE_VERSION } else { "latest" }

$Arch = switch ($env:PROCESSOR_ARCHITECTURE) {
    "AMD64" { "amd64" }
    "ARM64" { "arm64" }
    default { throw "Arquitectura no soportada: $env:PROCESSOR_ARCHITECTURE" }
}

$InstallDir = Join-Path $env:LOCALAPPDATA "Programs\prompt2site"
New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
$TargetExe = Join-Path $InstallDir "prompt2site.exe"

Write-Host "==> Instalando prompt2site para Windows ($Arch)..." -ForegroundColor Cyan

$GoBin = $null
if (Get-Command go -ErrorAction SilentlyContinue) {
    $GoBin = "go"
} elseif (Test-Path "$env:USERPROFILE\sdk\go\bin\go.exe") {
    $GoBin = "$env:USERPROFILE\sdk\go\bin\go.exe"
} elseif (Test-Path "C:\Program Files\Go\bin\go.exe") {
    $GoBin = "C:\Program Files\Go\bin\go.exe"
}

if ((Test-Path "cmd\prompt2site\main.go") -and $GoBin) {
    Write-Host "==> Compilando desde el código fuente local..." -ForegroundColor Yellow
    & $GoBin build -o $TargetExe ./cmd/prompt2site
} else {
    $TempDir = Join-Path $env:TEMP "prompt2site-install-$(Get-Random)"
    New-Item -ItemType Directory -Force -Path $TempDir | Out-Null
    try {
        $ArchiveName = "prompt2site_windows_$Arch.zip"
        $BaseUrl = if ($Version -eq "latest") {
            "https://github.com/$Repo/releases/latest/download"
        } else {
            "https://github.com/$Repo/releases/download/$Version"
        }
        $ZipUrl = "$BaseUrl/$ArchiveName"
        $ChecksumsUrl = "$BaseUrl/checksums.txt"
        $ZipPath = Join-Path $TempDir $ArchiveName
        $ChecksumsPath = Join-Path $TempDir "checksums.txt"

        Write-Host "==> Descargando $ZipUrl..." -ForegroundColor Cyan
        Invoke-WebRequest -Uri $ZipUrl -OutFile $ZipPath
        Write-Host "==> Descargando checksums SHA-256..." -ForegroundColor Cyan
        Invoke-WebRequest -Uri $ChecksumsUrl -OutFile $ChecksumsPath

        $ExpectedLine = Get-Content $ChecksumsPath | Where-Object { $_ -match "\s+$([regex]::Escape($ArchiveName))$" } | Select-Object -First 1
        if (-not $ExpectedLine) {
            throw "No se encontró el checksum SHA-256 para $ArchiveName en checksums.txt."
        }
        $ExpectedHash = ($ExpectedLine -split '\s+')[0].ToLowerInvariant()
        $ActualHash = (Get-FileHash -Path $ZipPath -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($ActualHash -ne $ExpectedHash) {
            throw "Checksum SHA-256 inválido para $ArchiveName (esperado $ExpectedHash, obtenido $ActualHash)."
        }
        Write-Host "==> Checksum SHA-256 verificado correctamente." -ForegroundColor Green

        Expand-Archive -Path $ZipPath -DestinationPath $TempDir -Force
        Copy-Item -Path (Join-Path $TempDir "prompt2site.exe") -Destination $TargetExe -Force
    } finally {
        Remove-Item -Recurse -Force $TempDir -ErrorAction SilentlyContinue
    }
}

Write-Host "==> Binario instalado en: $TargetExe" -ForegroundColor Green

# Agregar al PATH del usuario si no está presente
$UserPath = [Environment]::GetEnvironmentVariable("Path", [EnvironmentVariableTarget]::User)
if ($UserPath -notlike "*$InstallDir*") {
    Write-Host "==> Agregando $InstallDir al PATH del usuario..." -ForegroundColor Yellow
    $NewUserPath = if ([string]::IsNullOrWhiteSpace($UserPath)) { $InstallDir } else { "$($UserPath.TrimEnd(';'));$InstallDir" }
    [Environment]::SetEnvironmentVariable("Path", $NewUserPath, [EnvironmentVariableTarget]::User)
    $env:Path = "$env:Path;$InstallDir"
}

function Ask-YesNo {
    param([string]$Prompt)
    if ([Environment]::UserInteractive -and -not [Console]::IsInputRedirected) {
        $ans = Read-Host "$Prompt [s/N]"
        return ($ans -match '^(s|si|sí|y|yes)$')
    }
    return $false
}

function Invoke-OptionalStep {
    param([string]$Label, [string[]]$Arguments)
    $prevPref = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        & $TargetExe @Arguments
        if ($LASTEXITCODE -ne 0) {
            Write-Host "  Aviso: '$Label' terminó con código $LASTEXITCODE. Podés reintentarlo luego manualmente." -ForegroundColor Yellow
        }
    } catch {
        Write-Host "  Aviso: no se pudo completar '$Label': $($_.Exception.Message)" -ForegroundColor Yellow
    } finally {
        $ErrorActionPreference = $prevPref
    }
}

# Pasos opcionales: nunca se ejecutan sin confirmación explícita del usuario.
if (Ask-YesNo "¿Instalar las skills de prompt2site para agentes de IA detectados?") {
    Invoke-OptionalStep -Label "prompt2site install-skill" -Arguments @("install-skill")
} else {
    Write-Host "  (omitido; podés hacerlo después con: prompt2site install-skill)" -ForegroundColor DarkGray
}

if (Ask-YesNo "¿Descargar y verificar cloudflared ahora (prompt2site doctor --fix)?") {
    Invoke-OptionalStep -Label "prompt2site doctor --fix" -Arguments @("doctor", "--fix")
} else {
    Write-Host "  (omitido; podés hacerlo después con: prompt2site doctor --fix)" -ForegroundColor DarkGray
}

if (Ask-YesNo "¿Activar el arranque automático del demonio al iniciar sesión?") {
    Invoke-OptionalStep -Label "prompt2site autostart on" -Arguments @("autostart", "on")
} else {
    Write-Host "  (omitido; podés activarlo después con: prompt2site autostart on)" -ForegroundColor DarkGray
}

Write-Host "`n==> ¡Instalación completa! Podés ejecutar 'prompt2site --help' en tu terminal." -ForegroundColor Green
