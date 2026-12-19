# Compila el instalador APK de Android (arm64-v8a) con el motor Go empaquetado (libfischglas.so) en Windows.
# Requisitos: Go, Node.js, JDK 17+, Android SDK/NDK y Gradle.
param(
    [string]$AndroidHome = $env:ANDROID_HOME,
    [string]$NdkDir = $env:ANDROID_NDK_HOME,
    [string]$GradleBin = "",
    [string]$JavaHome = $env:JAVA_HOME
)

$ErrorActionPreference = "Stop"
$RepoRoot = (Resolve-Path (Join-Path $PSScriptRoot "..")).Path
Set-Location $RepoRoot

if (-not $AndroidHome) {
    $cand = Join-Path $env:LOCALAPPDATA "Android\Sdk"
    if (Test-Path $cand) { $AndroidHome = $cand }
}
if (-not $AndroidHome -or -not (Test-Path $AndroidHome)) {
    throw "ANDROID_HOME no encontrado. Instalá Android SDK o pasá -AndroidHome."
}
$env:ANDROID_HOME = $AndroidHome
$env:ANDROID_SDK_ROOT = $AndroidHome

if (-not $NdkDir -and (Test-Path (Join-Path $AndroidHome "ndk"))) {
    $latestNdk = Get-ChildItem (Join-Path $AndroidHome "ndk") -Directory | Sort-Object Name | Select-Object -Last 1
    if ($latestNdk) { $NdkDir = $latestNdk.FullName }
}
if (-not $NdkDir -or -not (Test-Path $NdkDir)) {
    throw "Android NDK no encontrado en $AndroidHome\ndk. Instalá un NDK con sdkmanager."
}

$CcBin = Join-Path $NdkDir "toolchains\llvm\prebuilt\windows-x86_64\bin\aarch64-linux-android24-clang.cmd"
if (-not (Test-Path $CcBin)) {
    throw "Android NDK clang no encontrado: $CcBin"
}

if (-not $JavaHome) {
    $adopt = Join-Path $env:LOCALAPPDATA "Programs\Eclipse Adoptium"
    if (Test-Path $adopt) {
        $jdk = Get-ChildItem $adopt -Directory | Sort-Object Name | Select-Object -Last 1
        if ($jdk) { $JavaHome = $jdk.FullName }
    }
}
if ($JavaHome -and (Test-Path $JavaHome)) {
    $env:JAVA_HOME = $JavaHome
    $env:PATH = (Join-Path $JavaHome "bin") + ";" + $env:PATH
}

if (-not $GradleBin) {
    $cmd = Get-Command gradle -ErrorAction SilentlyContinue
    if ($cmd) {
        $GradleBin = $cmd.Source
    } else {
        $gRoot = Join-Path $env:LOCALAPPDATA "gradle"
        if (Test-Path $gRoot) {
            $gDir = Get-ChildItem $gRoot -Directory | Sort-Object Name | Select-Object -Last 1
            if ($gDir) {
                $candGradle = Join-Path $gDir.FullName "bin\gradle.bat"
                if (Test-Path $candGradle) { $GradleBin = $candGradle }
            }
        }
    }
}
if (-not $GradleBin -or -not (Test-Path $GradleBin)) {
    throw "Gradle no encontrado. Instalalo o pasá -GradleBin."
}

Write-Host "[1/4] Sincronizando assets compartidos en mobile/www/shared..."
node mobile\scripts\sync-shared-web.js
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
node mobile\scripts\sync-shared-web.js --check
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host "[2/4] Cross-compilando motor Go arm64 (libfischglas.so) con NDK..."
$JniDir = Join-Path $RepoRoot "mobile\android-app\app\src\main\jniLibs\arm64-v8a"
New-Item -ItemType Directory -Force -Path $JniDir | Out-Null
$SoPath = Join-Path $JniDir "libfischglas.so"

$prevGOOS = $env:GOOS; $prevGOARCH = $env:GOARCH; $prevCGO = $env:CGO_ENABLED; $prevCC = $env:CC
try {
    $env:GOOS = "android"
    $env:GOARCH = "arm64"
    $env:CGO_ENABLED = "1"
    $env:CC = $CcBin
    go build -trimpath "-ldflags=-s -w -extldflags=-Wl,-z,max-page-size=16384" -o $SoPath ./cmd/suiso
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    $env:GOOS = $prevGOOS; $env:GOARCH = $prevGOARCH; $env:CGO_ENABLED = $prevCGO; $env:CC = $prevCC
}
$soInfo = Get-Item $SoPath
Write-Host ("    libfischglas.so compilado ({0:N2} MB)" -f ($soInfo.Length / 1MB))

Write-Host "[3/4] Compilando APK con Gradle (assembleDebug)..."
$AndroidProj = Join-Path $RepoRoot "mobile\android-app"
$localProps = Join-Path $AndroidProj "local.properties"
$escapedSdk = $AndroidHome.Replace('\', '/')
Set-Content -Path $localProps -Value "sdk.dir=$escapedSdk" -Encoding ASCII

Push-Location $AndroidProj
try {
    & $GradleBin assembleDebug --no-daemon
    if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
} finally {
    Pop-Location
}

Write-Host "[4/4] Copiando APK a dist/ y verificando contenido..."
$BuiltApk = Join-Path $AndroidProj "app\build\outputs\apk\debug\app-debug.apk"
if (-not (Test-Path $BuiltApk)) {
    throw "APK compilado no encontrado: $BuiltApk"
}
$DistDir = Join-Path $RepoRoot "dist"
New-Item -ItemType Directory -Force -Path $DistDir | Out-Null
$OutApk = Join-Path $DistDir "Suiso-android-arm64-debug.apk"
Copy-Item -Force $BuiltApk $OutApk

# Verificar que el APK real incluya el binario nativo Go y los assets web Suiso.
Add-Type -AssemblyName System.IO.Compression.FileSystem
$zip = [System.IO.Compression.ZipFile]::OpenRead($OutApk)
try {
    $names = $zip.Entries | ForEach-Object { $_.FullName }
    $requiredEntries = @("lib/arm64-v8a/libfischglas.so", "assets/index.html", "assets/icon-256.png", "AndroidManifest.xml", "classes.dex")
    if (Test-Path (Join-Path $RepoRoot "packs\factory-pubkey.txt")) {
        $requiredEntries += "assets/packs/factory-pubkey.txt"
    }
    foreach ($req in $requiredEntries) {
        if ($names -notcontains $req) {
            throw "El APK generado no contiene la entrada esperada: $req"
        }
    }
} finally {
    $zip.Dispose()
}

$hash = (Get-FileHash -Algorithm SHA256 $OutApk).Hash.ToLower()
$checksumFile = Join-Path $DistDir "android-checksums.txt"
Set-Content -Path $checksumFile -Value ("$hash  Suiso-android-arm64-debug.apk") -Encoding ASCII

$apkInfo = Get-Item $OutApk
Write-Host ("APK listo: {0} ({1:N2} MB)" -f $OutApk, ($apkInfo.Length / 1MB))
Write-Host ("SHA-256:   {0}" -f $hash)
