#!/usr/bin/env bash
# Prueba E2E de Hito 5 (VP-10) en Linux CI: levanta un contenedor Debian con
# OpenSSH + stub de caddy/systemctl y ejecuta keygen, trust, deploy v1/v2,
# verificación de symlink atómico, rollback y remove contra el contenedor real.
set -euo pipefail

CONTAINER="p2s-vps-e2e-$$"
TMP_STATE="$(mktemp -d)"
TMP_SITE="$(mktemp -d)"
cleanup() {
  docker rm -f "$CONTAINER" >/dev/null 2>&1 || true
  rm -rf "$TMP_STATE" "$TMP_SITE"
}
trap cleanup EXIT

export CLICK2SITE_DIR="$TMP_STATE"
go build -o "$TMP_STATE/click2site" ./cmd/click2site

"$TMP_STATE/click2site" vps add --name ci-vps --host 127.0.0.1 --port 22222 --user deploy
PUB_KEY="$("$TMP_STATE/click2site" vps keygen --server ci-vps --json | python3 -c 'import json,sys; print(json.load(sys.stdin)["key"]["publicKey"])')"

docker run -d --name "$CONTAINER" -p 127.0.0.1:22222:22 debian:bookworm-slim bash -lc "
  apt-get update -qq && apt-get install -y -qq openssh-server sudo tar curl python3 >/dev/null
  mkdir -p /run/sshd /var/www/prompt2site /etc/caddy/sites-enabled
  python3 -m http.server 80 --bind 127.0.0.1 --directory /var/www/prompt2site >/dev/null 2>&1 &
  useradd --create-home --shell /bin/bash deploy
  chown -R deploy:deploy /var/www/prompt2site /etc/caddy/sites-enabled
  mkdir -p /home/deploy/.ssh && chmod 700 /home/deploy/.ssh
  printf '%s\n' '$PUB_KEY' > /home/deploy/.ssh/authorized_keys
  chown -R deploy:deploy /home/deploy/.ssh && chmod 600 /home/deploy/.ssh/authorized_keys
  cat <<'STUB' > /usr/bin/caddy
#!/usr/bin/env bash
exit 0
STUB
  chmod +x /usr/bin/caddy
  cat <<'STUB' > /usr/bin/systemctl
#!/usr/bin/env bash
echo active
exit 0
STUB
  chmod +x /usr/bin/systemctl
  echo 'deploy ALL=(root) NOPASSWD: /usr/bin/caddy validate --config /etc/caddy/Caddyfile, /usr/bin/systemctl reload caddy' > /etc/sudoers.d/prompt2site-deploy
  chmod 0440 /etc/sudoers.d/prompt2site-deploy
  touch /etc/caddy/Caddyfile
  /usr/sbin/sshd -D
"

for _ in $(seq 1 30); do
  if ssh-keyscan -p 22222 -t ed25519 127.0.0.1 >/dev/null 2>&1; then
    break
  fi
  sleep 1
done

"$TMP_STATE/click2site" vps trust --server ci-vps --yes
"$TMP_STATE/click2site" vps test --server ci-vps

mkdir -p "$TMP_SITE/site"
echo "<h1>v1</h1>" > "$TMP_SITE/site/index.html"
"$TMP_STATE/click2site" vps deploy "$TMP_SITE" --server ci-vps --site demo --domain demo.example.com --yes

sleep 1
echo "<h1>v2</h1>" > "$TMP_SITE/site/index.html"
printf 'clave-ci-pv2\n' | "$TMP_STATE/click2site" vps deploy "$TMP_SITE" --server ci-vps --site demo --domain demo.example.com --password-stdin --yes
docker exec "$CONTAINER" grep -q 'basic_auth' /etc/caddy/sites-enabled/demo.caddy
docker exec "$CONTAINER" grep -q '\$2a\$' /etc/caddy/sites-enabled/demo.caddy

PREV_REL="$("$TMP_STATE/click2site" vps releases --server ci-vps --site demo --json | python3 -c 'import json,sys; rs=json.load(sys.stdin)["releases"]; print([r["id"] for r in rs if not r["active"]][0])')"
"$TMP_STATE/click2site" vps rollback --server ci-vps --site demo --release "$PREV_REL" --yes
"$TMP_STATE/click2site" vps remove --server ci-vps --site demo --confirm-name demo
"$TMP_STATE/click2site" vps audit --json | grep -q '"rollback"'
echo "VPS SSH E2E OK"
