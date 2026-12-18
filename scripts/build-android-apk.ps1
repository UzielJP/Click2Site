# Compila el instalador APK de Android (arm64-v8a) con el motor Go empaquetado (libfischglas.so).
# Requisitos: Go 1.27+, Node.js, JDK 17+, Android SDK/NDK (ANDROID_NDK_HOME) y Gradle.
$ErrorActionPreference = "Stop"

node mobile/scripts/sync-shared-web.js
node mobile/scripts/sync-shared-web.js --check

$ndk = $env:ANDROID_NDK_HOME
if (-not $ndk -and $env:ANDROID_HOME -and (Test-Path (Join-Path $env:ANDROID_HOME "ndk"))) {
  $ndk = (Get-ChildItem (Join-Path $env:ANDROID_HOME "ndk") -Directory | Sort-Object Name | Select-Object -Last 1).FullName
}
if (-not $ndk) {
  Write-Error "Falta Android NDK (ANDROID_NDK_HOME). Instalá Android SDK + NDK r27+ o descargá el APK compilado desde GitHub Actions (artifact Fischglas-android-apk)."
  exit 1
}
$cc = Join-Path $ndk "toolchains\llvm\prebuilt\windows-x86_64\bin\aarch64-linux-android24-clang.cmd"
if (-not (Test-Path $cc)) {
  Write-Error "No se encontró el compilador NDK: $cc"
  exit 1
}

$jniDir = "mobile\android-app\app\src\main\jniLibs\arm64-v8a"
New-Item -ItemType Directory -Force -Path $jniDir | Out-Null
$env:GOOS = "android"; $env:GOARCH = "arm64"; $env:CGO_ENABLED = "1"; $env:CC = $cc
go build -trimpath -ldflags="-s -w -extldflags=-Wl,-z,max-page-size=16384" `
  -o (Join-Path $jniDir "libfischglas.so") ./cmd/fischglas
Remove-Item Env:GOOS; Remove-Item Env:GOARCH; Remove-Item Env:CGO_ENABLED; Remove-Item Env:CC

Push-Location mobile\android-app
gradle assembleDebug --no-daemon
Pop-Location

New-Item -ItemType Directory -Force -Path dist | Out-Null
$apkSrc = "mobile\android-app\app\build\outputs\apk\debug\app-debug.apk"
$apkDst = "dist\Fischglas-android-arm64-debug.apk"
Copy-Item -Force $apkSrc $apkDst
$hash = (Get-FileHash $apkDst -Algorithm SHA256).Hash.ToLower()
"$hash  Fischglas-android-arm64-debug.apk" | Set-Content -Encoding Ascii "dist\android-checksums.txt"
Write-Host "APK Android listo en: $apkDst"
Write-Host "SHA-256: $hash"
