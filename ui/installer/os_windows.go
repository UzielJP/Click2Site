//go:build windows

package installer

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const uninstallRegKey = `HKCU\Software\Microsoft\Windows\CurrentVersion\Uninstall\Click2Site`

// DefaultInstallDir devuelve la ruta estándar por usuario en Windows (sin admin/UAC).
func DefaultInstallDir() string {
	local := os.Getenv("LOCALAPPDATA")
	if local == "" {
		home, _ := os.UserHomeDir()
		local = filepath.Join(home, "AppData", "Local")
	}
	return filepath.Join(local, "Click2Site")
}

func runHidden(name string, args ...string) error {
	cmd := exec.Command(name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	return cmd.Run()
}

func runHiddenPS(script string) error {
	return runHidden("powershell", "-NoProfile", "-ExecutionPolicy", "Bypass", "-Command", script)
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// StopRunningInDir cierra procesos previos de Click2Site (y de la versión anterior
// prompt2site) tanto en dir como en la copia estable de %APPDATA%\prompt2site\bin
// para que actualizar encima siempre reemplace los binarios por la versión nueva (IN-3).
func StopRunningInDir(dir string) {
	cleanDir := filepath.Clean(dir)
	stableBinDir := ""
	legacyBinDir := ""
	if cfgDir, err := os.UserConfigDir(); err == nil && cfgDir != "" {
		stableBinDir = filepath.Join(cfgDir, "fischglas", "bin")
		legacyBinDir = filepath.Join(cfgDir, "click2site", "bin")
	}
	script := fmt.Sprintf(`$d1 = %s
$d2 = %s
$d3 = %s
Get-Process -Name 'click2site-ui','prompt2site-ui' -ErrorAction SilentlyContinue | Stop-Process -Force -ErrorAction SilentlyContinue
Get-Process -Name 'fischglas','click2site','prompt2site' -ErrorAction SilentlyContinue | Where-Object {
  $_.Path -and (
    $_.Path.StartsWith($d1, [System.StringComparison]::OrdinalIgnoreCase) -or
    ($d2 -and $_.Path.StartsWith($d2, [System.StringComparison]::OrdinalIgnoreCase)) -or
    ($d3 -and $_.Path.StartsWith($d3, [System.StringComparison]::OrdinalIgnoreCase))
  )
} | Stop-Process -Force -ErrorAction SilentlyContinue`, psQuote(cleanDir), psQuote(stableBinDir), psQuote(legacyBinDir))
	_ = runHiddenPS(script)
	time.Sleep(450 * time.Millisecond)
	for _, bdir := range []string{stableBinDir, legacyBinDir} {
		if bdir != "" {
			_ = os.Remove(filepath.Join(bdir, "click2site.exe"))
			_ = os.Remove(filepath.Join(bdir, "prompt2site.exe"))
		}
	}
}

// CreateShortcuts crea los accesos directos en Escritorio y Menú Inicio con el ícono .ico real (IN-4).
func CreateShortcuts(targetDir string, opts Options) error {
	uiExe := filepath.Join(targetDir, "click2site-ui.exe")
	uninstExe := filepath.Join(targetDir, "click2site-uninstall.exe")
	icoPath := filepath.Join(targetDir, "icon.ico")
	uninstIco := filepath.Join(targetDir, "uninstall-icon.ico")
	if _, err := os.Stat(uninstIco); err != nil {
		uninstIco = icoPath
	}

	var b strings.Builder
	b.WriteString("$ErrorActionPreference = 'Stop'\n")
	b.WriteString("$wsh = New-Object -ComObject WScript.Shell\n")

	if opts.StartMenu {
		startDir := filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", "Click2Site")
		b.WriteString(fmt.Sprintf("New-Item -ItemType Directory -Force -Path %s | Out-Null\n", psQuote(startDir)))
		b.WriteString(fmt.Sprintf(`$s1 = $wsh.CreateShortcut(%s)
$s1.TargetPath = %s
$s1.WorkingDirectory = %s
$s1.IconLocation = %s
$s1.Description = 'Convertí una carpeta de tu compu en una página web'
$s1.Save()
`, psQuote(filepath.Join(startDir, "Click2Site.lnk")), psQuote(uiExe), psQuote(targetDir), psQuote(icoPath)))

		b.WriteString(fmt.Sprintf(`$s2 = $wsh.CreateShortcut(%s)
$s2.TargetPath = %s
$s2.WorkingDirectory = %s
$s2.IconLocation = %s
$s2.Description = 'Desinstalar Click2Site'
$s2.Save()
`, psQuote(filepath.Join(startDir, "Desinstalar Click2Site.lnk")), psQuote(uninstExe), psQuote(targetDir), psQuote(uninstIco)))
	}

	if opts.DesktopShortcut {
		b.WriteString(fmt.Sprintf(`$desk = [Environment]::GetFolderPath('Desktop')
$sd = $wsh.CreateShortcut((Join-Path $desk 'Click2Site.lnk'))
$sd.TargetPath = %s
$sd.WorkingDirectory = %s
$sd.IconLocation = %s
$sd.Description = 'Convertí una carpeta de tu compu en una página web'
$sd.Save()
`, psQuote(uiExe), psQuote(targetDir), psQuote(icoPath)))
	}

	if !opts.StartMenu && !opts.DesktopShortcut {
		return nil
	}
	return runHiddenPS(b.String())
}

// AddToUserPath agrega targetDir al PATH de usuario sin duplicarlo ni generar ';' inicial.
func AddToUserPath(targetDir string) error {
	script := fmt.Sprintf(`$dir = %s
$cur = [Environment]::GetEnvironmentVariable('Path', [EnvironmentVariableTarget]::User)
if ($cur -notlike "*$dir*") {
  $next = if ([string]::IsNullOrWhiteSpace($cur)) { $dir } else { "$($cur.TrimEnd(';'));$dir" }
  [Environment]::SetEnvironmentVariable('Path', $next, [EnvironmentVariableTarget]::User)
}`, psQuote(targetDir))
	return runHiddenPS(script)
}

// RegisterUninstall registra Click2Site en "Aplicaciones instaladas" de Windows (HKCU, sin admin) (IN-4).
func RegisterUninstall(targetDir, version string, sizeKB int) error {
	uninstExe := filepath.Join(targetDir, "click2site-uninstall.exe")
	icoPath := filepath.Join(targetDir, "icon.ico")
	entries := [][]string{
		{"add", uninstallRegKey, "/v", "DisplayName", "/t", "REG_SZ", "/d", "Click2Site", "/f"},
		{"add", uninstallRegKey, "/v", "DisplayVersion", "/t", "REG_SZ", "/d", version, "/f"},
		{"add", uninstallRegKey, "/v", "Publisher", "/t", "REG_SZ", "/d", "Click2Site", "/f"},
		{"add", uninstallRegKey, "/v", "InstallLocation", "/t", "REG_SZ", "/d", targetDir, "/f"},
		{"add", uninstallRegKey, "/v", "DisplayIcon", "/t", "REG_SZ", "/d", icoPath, "/f"},
		{"add", uninstallRegKey, "/v", "UninstallString", "/t", "REG_SZ", "/d", `"` + uninstExe + `"`, "/f"},
		{"add", uninstallRegKey, "/v", "EstimatedSize", "/t", "REG_DWORD", "/d", strconv.Itoa(sizeKB), "/f"},
		{"add", uninstallRegKey, "/v", "NoModify", "/t", "REG_DWORD", "/d", "1", "/f"},
		{"add", uninstallRegKey, "/v", "NoRepair", "/t", "REG_DWORD", "/d", "1", "/f"},
	}
	for _, args := range entries {
		if err := runHidden("reg.exe", args...); err != nil {
			return err
		}
	}
	return nil
}

// RunPostInstallEngine ejecuta un comando opcional del motor recién instalado sin abrir consola.
func RunPostInstallEngine(targetDir string, args ...string) error {
	engine := filepath.Join(targetDir, "click2site.exe")
	return runHidden(engine, args...)
}

// LaunchInstalledApp inicia la aplicación de escritorio recién instalada.
func LaunchInstalledApp(targetDir string, openGuide bool) error {
	uiExe := filepath.Join(targetDir, "click2site-ui.exe")
	var args []string
	if openGuide {
		args = append(args, "-guide")
	}
	cmd := exec.Command(uiExe, args...)
	cmd.Dir = targetDir
	return cmd.Start()
}

// RunUninstall desinstala Click2Site limpiamente en Windows sin tocar jamás las carpetas del usuario (IN-5).
func RunUninstall(targetDir string, removeUserData bool, skipOS bool) error {
	if targetDir == "" {
		targetDir = DefaultInstallDir()
	}
	engine := filepath.Join(targetDir, "click2site.exe")
	if _, err := os.Stat(engine); err == nil && !skipOS {
		_ = runHidden(engine, "stop", "--all")
		_ = runHidden(engine, "autostart", "off")
	}
	if !skipOS {
		StopRunningInDir(targetDir)
		// Quitar accesos directos
		startDir := filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", "Click2Site")
		_ = os.RemoveAll(startDir)
		_ = os.Remove(filepath.Join(os.Getenv("APPDATA"), "Microsoft", "Windows", "Start Menu", "Programs", "Click2Site.lnk"))
		_ = runHiddenPS(`$desk = [Environment]::GetFolderPath('Desktop'); Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path $desk 'Click2Site.lnk')`)
		// Quitar clave de "Aplicaciones instaladas" y asociaciones HKCU de "Abrir con" (Paso 4B-B)
		_ = UnregisterOpenWith(targetDir)
		_ = runHidden("reg.exe", "delete", uninstallRegKey, "/f")
		// Quitar del PATH de usuario si estaba
		_ = runHiddenPS(fmt.Sprintf(`$dir = %s
$cur = [Environment]::GetEnvironmentVariable('Path', [EnvironmentVariableTarget]::User)
if ($cur -and ($cur -like "*$dir*")) {
  $parts = $cur -split ';' | Where-Object { $_ -and (-not $_.Equals($dir, [System.StringComparison]::OrdinalIgnoreCase)) }
  [Environment]::SetEnvironmentVariable('Path', ($parts -join ';'), [EnvironmentVariableTarget]::User)
}`, psQuote(targetDir)))
		if removeUserData {
			cfgDir, err := os.UserConfigDir()
			if err == nil && cfgDir != "" {
				_ = os.RemoveAll(filepath.Join(cfgDir, "fischglas"))
				_ = os.RemoveAll(filepath.Join(cfgDir, "click2site"))
				_ = os.RemoveAll(filepath.Join(cfgDir, "prompt2site"))
			}
		}
		// Borrar lo que se pueda ahora y programar limpieza final de la carpeta tras cerrar el desinstalador.
		cleanDir := filepath.Clean(targetDir)
		cmd := exec.Command("cmd.exe", "/c", fmt.Sprintf(`ping 127.0.0.1 -n 3 >nul & rd /s /q "%s"`, cleanDir))
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = cmd.Start()
		return nil
	}
	return os.RemoveAll(targetDir)
}
