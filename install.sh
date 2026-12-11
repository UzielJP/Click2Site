#!/usr/bin/env sh
set -e

# Script de instalación para Click2Site (Linux y macOS)
# Uso: curl -fsSL https://raw.githubusercontent.com/UzielJP/Click2Site/main/install.sh | sh

REPO="${CLICK2SITE_REPO:-${PROMPT2SITE_REPO:-UzielJP/Click2Site}}"
VERSION="${CLICK2SITE_VERSION:-${PROMPT2SITE_VERSION:-latest}}"
INSTALL_DIR="${INSTALL_DIR:-/usr/local/bin}"

# Si /usr/local/bin no es escribible sin sudo, usar ~/.local/bin
if [ ! -w "$INSTALL_DIR" ]; then
    INSTALL_DIR="$HOME/.local/bin"
    mkdir -p "$INSTALL_DIR"
fi

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
ARCH="$(uname -m)"

case "$ARCH" in
    x86_64) ARCH="amd64" ;;
    aarch64|arm64) ARCH="arm64" ;;
    *)
        echo "Error: arquitectura $ARCH no soportada." >&2
        exit 1
        ;;
esac

case "$OS" in
    linux|darwin) ;;
    *)
        echo "Error: sistema operativo $OS no soportado por este script." >&2
        exit 1
        ;;
esac

download_file() {
    url="$1"
    dest="$2"
    if command -v curl >/dev/null 2>&1; then
        curl -fsSL "$url" -o "$dest"
    elif command -v wget >/dev/null 2>&1; then
        wget -qO "$dest" "$url"
    else
        echo "Error: se requiere curl o wget." >&2
        exit 1
    fi
}

verify_sha256() {
    archive_path="$1"
    archive_name="$2"
    checksums_path="$3"

    expected="$(awk -v name="$archive_name" '$2 == name { print $1; exit }' "$checksums_path")"
    if [ -z "$expected" ]; then
        echo "Error: no se encontró el checksum SHA-256 para $archive_name en checksums.txt." >&2
        exit 1
    fi

    if command -v sha256sum >/dev/null 2>&1; then
        actual="$(sha256sum "$archive_path" | awk '{ print $1 }')"
    elif command -v shasum >/dev/null 2>&1; then
        actual="$(shasum -a 256 "$archive_path" | awk '{ print $1 }')"
    else
        echo "Error: se requiere sha256sum o shasum para verificar la integridad del paquete." >&2
        exit 1
    fi

    if [ "$actual" != "$expected" ]; then
        echo "Error: checksum SHA-256 inválido para $archive_name (esperado $expected, obtenido $actual)." >&2
        exit 1
    fi
    echo "==> Checksum SHA-256 verificado correctamente."
}

echo "==> Instalando Click2Site ($OS/$ARCH)..."

GO_BIN=""
if command -v go >/dev/null 2>&1; then
    GO_BIN="go"
elif [ -x "/usr/local/go/bin/go" ]; then
    GO_BIN="/usr/local/go/bin/go"
elif [ -x "$HOME/sdk/go/bin/go" ]; then
    GO_BIN="$HOME/sdk/go/bin/go"
fi

# Si tenemos go localmente y estamos en el árbol fuente, podemos compilar directo
if [ -f "cmd/prompt2site/main.go" ] && [ -n "$GO_BIN" ]; then
    echo "==> Compilando desde el código fuente local..."
    "$GO_BIN" build -o "$INSTALL_DIR/click2site" ./cmd/prompt2site
else
    TMP_DIR="$(mktemp -d)"
    trap 'rm -rf "$TMP_DIR"' EXIT

    ARCHIVE_NAME="click2site_${OS}_${ARCH}.tar.gz"
    if [ "$VERSION" = "latest" ]; then
        BASE_URL="https://github.com/${REPO}/releases/latest/download"
    else
        BASE_URL="https://github.com/${REPO}/releases/download/${VERSION}"
    fi
    DOWNLOAD_URL="${BASE_URL}/${ARCHIVE_NAME}"
    CHECKSUMS_URL="${BASE_URL}/checksums.txt"

    echo "==> Descargando desde $DOWNLOAD_URL..."
    download_file "$DOWNLOAD_URL" "$TMP_DIR/$ARCHIVE_NAME" || {
        echo "Aviso: No se pudo descargar la release empaquetada. Verificá que exista una etiqueta publicada en GitHub." >&2
        exit 1
    }
    echo "==> Descargando checksums SHA-256..."
    download_file "$CHECKSUMS_URL" "$TMP_DIR/checksums.txt" || {
        echo "Error: No se pudo descargar checksums.txt para verificar el paquete." >&2
        exit 1
    }

    verify_sha256 "$TMP_DIR/$ARCHIVE_NAME" "$ARCHIVE_NAME" "$TMP_DIR/checksums.txt"

    tar -xzf "$TMP_DIR/$ARCHIVE_NAME" -C "$TMP_DIR"
    install -m 755 "$TMP_DIR/click2site" "$INSTALL_DIR/click2site"
fi

echo "==> Click2Site instalado exitosamente en $INSTALL_DIR/click2site"

ask_yes_no() {
    prompt="$1"
    if [ -r /dev/tty ]; then
        printf "%s [s/N]: " "$prompt" >/dev/tty
        IFS= read -r ans </dev/tty || ans=""
        case "$ans" in
            s|S|si|SI|sí|SÍ|y|Y|yes|YES) return 0 ;;
        esac
    fi
    return 1
}

# Pasos opcionales: nunca se activan sin confirmación explícita del usuario.
if [ -x "$INSTALL_DIR/click2site" ]; then
    if ask_yes_no "¿Instalar las skills de Click2Site para agentes de IA detectados?"; then
        "$INSTALL_DIR/click2site" install-skill || true
    else
        echo "  (omitido; podés hacerlo después con: click2site install-skill)"
    fi

    if ask_yes_no "¿Descargar y verificar cloudflared ahora (click2site doctor --fix)?"; then
        "$INSTALL_DIR/click2site" doctor --fix || true
    else
        echo "  (omitido; podés hacerlo después con: click2site doctor --fix)"
    fi

    if ask_yes_no "¿Activar el arranque automático del demonio al iniciar sesión?"; then
        "$INSTALL_DIR/click2site" autostart on || true
    else
        echo "  (omitido; podés activarlo después con: click2site autostart on)"
    fi
fi

echo "==> ¡Listo! Ejecutá 'click2site --help' para comenzar."
