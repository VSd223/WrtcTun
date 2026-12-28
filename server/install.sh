#!/usr/bin/env bash
set -euo pipefail

REPO_RAW="https://raw.githubusercontent.com/VSd223/WrtcTun/main"
REPO_GIT="https://github.com/VSd223/WrtcTun.git"
RELEASE_LATEST="https://github.com/VSd223/WrtcTun/releases/latest/download"
BIN_PATH="/usr/local/bin/wrtctun-server"
SERVICE_NAME="wrtctun-server"
SERVICE_FILE="/etc/systemd/system/${SERVICE_NAME}.service"

RED='\033[0;31m'
GREEN='\033[0;32m'
YELLOW='\033[1;33m'
CYAN='\033[0;36m'
NC='\033[0m'

log_info() { echo -e "${CYAN}[INFO]${NC} $*"; }
log_ok()   { echo -e "${GREEN}[OK]${NC} $*"; }
log_warn() { echo -e "${YELLOW}[WARN]${NC} $*"; }
log_err()  { echo -e "${RED}[ERR]${NC} $*"; }

if [[ "${EUID}" -ne 0 ]]; then
  log_err "Запустите скрипт от root (например: sudo bash <(curl -sL ${REPO_RAW}/server/install.sh))"
  exit 1
fi

prompt_read() {
  local prompt_text="$1"
  local var_name="$2"
  local default_val="${3:-}"
  local input=""
  if [[ -r /dev/tty ]]; then
    read -r -p "${prompt_text}" input </dev/tty
  else
    read -r -p "${prompt_text}" input
  fi
  if [[ -z "${input}" && -n "${default_val}" ]]; then
    input="${default_val}"
  fi
  printf -v "${var_name}" '%s' "${input}"
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64) echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    *) echo "unknown" ;;
  esac
}

detect_public_ip() {
  local ip=""
  for url in "https://api.ipify.org" "https://ifconfig.me/ip" "https://icanhazip.com"; do
    ip=$(curl -sS -4 -m 5 "${url}" 2>/dev/null | tr -d '[:space:]' || true)
    if [[ "${ip}" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
      echo "${ip}"
      return 0
    fi
  done
  ip=$(ip -4 route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="src") print $(i+1)}' | head -n1 || true)
  echo "${ip:-YOUR_SERVER_IP}"
}

gen_password() {
  tr -dc 'A-Za-z0-9' </dev/urandom 2>/dev/null | head -c 16 || date +%s%N | sha256sum | head -c 16
}

gen_hex8() {
  tr -dc 'a-f0-9' </dev/urandom 2>/dev/null | head -c 8 || printf '%08x' "$((RANDOM * RANDOM))"
}

ensure_pkgs() {
  local missing=()
  for cmd in "$@"; do
    command -v "${cmd}" >/dev/null 2>&1 || missing+=("${cmd}")
  done
  if [[ ${#missing[@]} -gt 0 ]]; then
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -qq >/dev/null 2>&1 || true
    apt-get install -y -qq "${missing[@]}" >/dev/null 2>&1 || true
  fi
}

cleanup_old_installation() {
  log_info "Проверяю старую установку WrtcTun..."
  for svc in wrtctun-server wrtctun webrtcvpn-node webrtcvpn; do
    if systemctl list-unit-files 2>/dev/null | grep -q "^${svc}\.service"; then
      systemctl stop "${svc}" 2>/dev/null || true
      systemctl disable "${svc}" 2>/dev/null || true
      rm -f "/etc/systemd/system/${svc}.service" "/lib/systemd/system/${svc}.service"
      log_warn "Остановлен и удалён старый сервис: ${svc}.service"
    fi
  done
  if pgrep -x wrtctun-server >/dev/null 2>&1; then
    pkill -TERM -x wrtctun-server 2>/dev/null || true
    sleep 1
    pkill -KILL -x wrtctun-server 2>/dev/null || true
  fi
  rm -f "${BIN_PATH}"
  systemctl daemon-reload 2>/dev/null || true
  log_ok "Предыдущие сервисы очищены (база /etc/wrtctun/clients.json сохранена)."
}

ensure_swap_if_low_ram() {
  local mem_mb
  mem_mb=$(awk '/MemTotal/ {printf "%d", $2/1024}' /proc/meminfo 2>/dev/null || echo "2048")
  if [[ "${mem_mb}" -lt 1400 ]] && ! swapon --show | grep -q '/'; then
    log_info "Мало RAM (${mem_mb} MB) — создаю временный swap 1 GB для стабильной сборки..."
    fallocate -l 1G /swapfile 2>/dev/null || dd if=/dev/zero of=/swapfile bs=1M count=1024 status=none
    chmod 600 /swapfile && mkswap /swapfile >/dev/null && swapon /swapfile >/dev/null || true
  fi
}

install_binary() {
  local arch
  arch=$(detect_arch)
  [[ "${arch}" == "unknown" ]] && arch="amd64"

  ensure_pkgs curl ca-certificates iptables iproute2

  local bin_url="${RELEASE_LATEST}/wrtctun-server-linux-${arch}"
  log_info "Скачиваю готовое ядро wrtctun-server (${arch}) с GitHub Releases..."
  if curl -fSL --connect-timeout 10 --max-time 60 --retry 2 "${bin_url}" -o "${BIN_PATH}.tmp" 2>/dev/null; then
    chmod +x "${BIN_PATH}.tmp"
    if "${BIN_PATH}.tmp" -h >/dev/null 2>&1 || [[ -s "${BIN_PATH}.tmp" ]]; then
      mv "${BIN_PATH}.tmp" "${BIN_PATH}"
      log_ok "Ядро быстро установлено из релиза: ${BIN_PATH}"
      return 0
    fi
    rm -f "${BIN_PATH}.tmp"
  fi

  log_warn "Готовый бинарник недоступен, собираю из исходников GitHub (${arch})..."
  ensure_pkgs git tar
  ensure_swap_if_low_ram

  export PATH="/usr/local/go/bin:${PATH}"
  local need_go=1
  if command -v go >/dev/null 2>&1; then
    local gv
    gv=$(go version 2>/dev/null | sed -n 's/.*go\([0-9]*\.[0-9]*\).*/\1/p' || true)
    if [[ -n "${gv}" ]] && [[ "$(printf '%s\n1.27\n' "${gv}" | sort -V | head -n1)" == "1.27" ]]; then
      need_go=0
    fi
  fi
  if [[ "${need_go}" == "1" ]]; then
    local go_ver="1.27.2"
    log_info "Устанавливаю Go ${go_ver} (${arch})..."
    curl -fSL --connect-timeout 10 --max-time 120 --retry 2 "https://go.dev/dl/go${go_ver}.linux-${arch}.tar.gz" -o /tmp/go.tar.gz
    rm -rf /usr/local/go && tar -C /usr/local -xzf /tmp/go.tar.gz && rm -f /tmp/go.tar.gz
    export PATH="/usr/local/go/bin:${PATH}"
  fi

  local tmp_src="/tmp/wrtctun-src-$$"
  rm -rf "${tmp_src}"
  git clone --depth 1 "${REPO_GIT}" "${tmp_src}"
  (
    cd "${tmp_src}/core"
    GOTOOLCHAIN=auto CGO_ENABLED=0 go build -ldflags="-s -w" -o "${BIN_PATH}.tmp" ./cmd/server
  )
  chmod +x "${BIN_PATH}.tmp"
  mv "${BIN_PATH}.tmp" "${BIN_PATH}"
  rm -rf "${tmp_src}"
  log_ok "Ядро скомпилировано из исходников GitHub: ${BIN_PATH}"
}

configure_network() {
  local udp_ports_csv="$1"
  local tcp_ports_csv="$2"
  log_info "Настраиваю IP forwarding, BBR, буферы, NAT и фаервол..."

  cat >/etc/sysctl.d/99-wrtctun.conf <<EOF
net.ipv4.ip_forward=1
net.core.default_qdisc=fq
net.ipv4.tcp_congestion_control=bbr
net.core.rmem_max=16777216
net.core.wmem_max=16777216
net.core.netdev_max_backlog=25000
EOF
  sysctl -p /etc/sysctl.d/99-wrtctun.conf >/dev/null 2>&1 || sysctl -w net.ipv4.ip_forward=1 >/dev/null

  local iface
  iface=$(ip -4 route show default | awk '{print $5; exit}')
  if [[ -n "${iface}" ]]; then
    iptables -t nat -C POSTROUTING -s 172.112.224.0/24 -o "${iface}" -j MASQUERADE 2>/dev/null || \
      iptables -t nat -A POSTROUTING -s 172.112.224.0/24 -o "${iface}" -j MASQUERADE
    iptables -C FORWARD -s 172.112.224.0/24 -j ACCEPT 2>/dev/null || \
      iptables -I FORWARD -s 172.112.224.0/24 -j ACCEPT
    iptables -C FORWARD -d 172.112.224.0/24 -m state --state RELATED,ESTABLISHED -j ACCEPT 2>/dev/null || \
      iptables -I FORWARD -d 172.112.224.0/24 -m state --state RELATED,ESTABLISHED -j ACCEPT
  fi

  IFS=',' read -ra UPORTS <<<"${udp_ports_csv}"
  for p in "${UPORTS[@]}"; do
    [[ -z "${p}" ]] && continue
    iptables -C INPUT -p udp --dport "${p}" -j ACCEPT 2>/dev/null || \
      iptables -I INPUT -p udp --dport "${p}" -j ACCEPT
    if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
      ufw allow "${p}/udp" >/dev/null 2>&1 || true
    fi
  done

  IFS=',' read -ra TPORTS <<<"${tcp_ports_csv}"
  for p in "${TPORTS[@]}"; do
    [[ -z "${p}" ]] && continue
    iptables -C INPUT -p tcp --dport "${p}" -j ACCEPT 2>/dev/null || \
      iptables -I INPUT -p tcp --dport "${p}" -j ACCEPT
    if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
      ufw allow "${p}/tcp" >/dev/null 2>&1 || true
    fi
  done
  log_ok "Сеть, BBR и фаервол настроены (интерфейс: ${iface:-unknown})."
}

issue_tls_cert() {
  local domain="$1"
  log_info "Устанавливаю certbot и выпускаю SSL-сертификат для ${domain}..."
  ensure_pkgs certbot
  if ! command -v certbot >/dev/null 2>&1; then
    log_warn "Не удалось установить certbot — панель будет работать по HTTP."
    return 1
  fi
  iptables -C INPUT -p tcp --dport 80 -j ACCEPT 2>/dev/null || iptables -I INPUT -p tcp --dport 80 -j ACCEPT
  if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
    ufw allow 80/tcp >/dev/null 2>&1 || true
  fi
  if certbot certonly --standalone --non-interactive --agree-tos --register-unsafely-without-email -d "${domain}"; then
    log_ok "SSL-сертификат выпущен: /etc/letsencrypt/live/${domain}/fullchain.pem"
    return 0
  fi
  log_warn "Certbot не смог выпустить сертификат (проверьте DNS A-запись ${domain} -> IP сервера и порт 80). Панель запустится по HTTP."
  return 1
}

echo ""
echo -e "${CYAN}==================================================${NC}"
echo -e "${CYAN}     WrtcTun Server — Быстрая установка (3x-UI)   ${NC}"
echo -e "${CYAN}==================================================${NC}"
echo ""

cleanup_old_installation

echo "Выберите метод работы сервера:"
echo "  1) TURN Direct — DION (UDP :51821)          [звонки серверу НЕ нужны]"
echo "  2) TURN Direct — Jitsi / PostgresPro (:51823) [звонки серверу НЕ нужны]"
echo "  3) SFU — Контур.Толк / Jitsi SFU             [нужны ссылки на звонки]"
echo "  4) Всё сразу (all: DION + Jitsi TURN + SFU)  [нужны ссылки для SFU]"
echo ""

MODE_CHOICE=""
while true; do
  prompt_read "Ваш выбор [1-4] (по умолчанию 1): " MODE_CHOICE "1"
  case "${MODE_CHOICE}" in
    1|2|3|4) break ;;
    *) log_warn "Введите число от 1 до 4." ;;
  esac
done

MODE=""
DION_PORT="51821"
JITSI_PORT="51823"
ROOM_URLS=""
UDP_PORTS_CSV=""
TCP_PORTS_CSV=""

case "${MODE_CHOICE}" in
  1)
    MODE="turn_direct"
    prompt_read "UDP-порт для DION [51821]: " DION_PORT "51821"
    UDP_PORTS_CSV="${DION_PORT}"
    ;;
  2)
    MODE="turn_postgres"
    prompt_read "UDP-порт для Jitsi / PostgresPro [51823]: " JITSI_PORT "51823"
    UDP_PORTS_CSV="${JITSI_PORT}"
    ;;
  3)
    MODE="sfu"
    while [[ -z "${ROOM_URLS}" ]]; do
      prompt_read "Введите ссылку(и) на звонок SFU (через запятую): " ROOM_URLS ""
      [[ -z "${ROOM_URLS}" ]] && log_warn "Для режима SFU ссылка обязательна."
    done
    ;;
  4)
    MODE="all"
    prompt_read "UDP-порт для DION [51821]: " DION_PORT "51821"
    prompt_read "UDP-порт для Jitsi / PostgresPro [51823]: " JITSI_PORT "51823"
    while [[ -z "${ROOM_URLS}" ]]; do
      prompt_read "Введите ссылку(и) на звонок для SFU (через запятую): " ROOM_URLS ""
      [[ -z "${ROOM_URLS}" ]] && log_warn "Для режима all ссылка для SFU обязательна."
    done
    UDP_PORTS_CSV="${DION_PORT},${JITSI_PORT}"
    ;;
esac

PASS_INPUT=""
prompt_read "Пароль туннеля (Enter — сгенерировать автоматически): " PASS_INPUT ""
if [[ -z "${PASS_INPUT}" ]]; then
  PASS_INPUT=$(gen_password)
  log_info "Сгенерирован пароль туннеля: ${PASS_INPUT}"
fi

echo ""
ENABLE_PANEL="y"
prompt_read "Включить веб-панель управления (3x-UI)? [Y/n]: " ENABLE_PANEL "y"

PANEL_PORT="8088"
PANEL_USER="admin"
PANEL_PASS=""
PANEL_PATH=""
PANEL_DOMAIN=""
WEB_CERT=""
WEB_KEY=""
USE_TLS="n"

if [[ "${ENABLE_PANEL,,}" == "y" || "${ENABLE_PANEL,,}" == "yes" || -z "${ENABLE_PANEL}" ]]; then
  ENABLE_PANEL="y"
  prompt_read "Привязать домен и выпустить бесплатный SSL-сертификат (Let's Encrypt)? [y/N]: " USE_TLS "n"
  if [[ "${USE_TLS,,}" == "y" || "${USE_TLS,,}" == "yes" ]]; then
    prompt_read "Введите домен (A-запись на этот сервер): " PANEL_DOMAIN ""
    if [[ -n "${PANEL_DOMAIN}" ]]; then
      prompt_read "HTTPS-порт панели [8443]: " PANEL_PORT "8443"
    else
      USE_TLS="n"
      prompt_read "HTTP-порт панели [8088]: " PANEL_PORT "8088"
    fi
  else
    prompt_read "Порт веб-панели [8088]: " PANEL_PORT "8088"
  fi
  prompt_read "Логин панели [admin]: " PANEL_USER "admin"
  prompt_read "Пароль панели (Enter — сгенерировать автоматически): " PANEL_PASS ""
  if [[ -z "${PANEL_PASS}" ]]; then
    PANEL_PASS=$(gen_password)
    log_info "Сгенерирован пароль панели: ${PANEL_PASS}"
  fi
  prompt_read "Секретный путь панели (Enter — wt_<случайный>): " PANEL_PATH ""
  if [[ -z "${PANEL_PATH}" ]]; then
    PANEL_PATH="wt_$(gen_hex8)"
  fi
  PANEL_PATH="${PANEL_PATH#/}"
  TCP_PORTS_CSV="${PANEL_PORT}"
else
  ENABLE_PANEL="n"
fi

install_binary
configure_network "${UDP_PORTS_CSV}" "${TCP_PORTS_CSV}"

if [[ "${ENABLE_PANEL}" == "y" && -n "${PANEL_DOMAIN}" ]]; then
  if issue_tls_cert "${PANEL_DOMAIN}"; then
    WEB_CERT="/etc/letsencrypt/live/${PANEL_DOMAIN}/fullchain.pem"
    WEB_KEY="/etc/letsencrypt/live/${PANEL_DOMAIN}/privkey.pem"
  fi
fi

EXEC_ARGS="-mode ${MODE} -password ${PASS_INPUT} -profile direct"
if [[ "${MODE}" == "turn_direct" ]]; then
  EXEC_ARGS="${EXEC_ARGS} -udp-listen :${DION_PORT}"
elif [[ "${MODE}" == "turn_postgres" ]]; then
  EXEC_ARGS="${EXEC_ARGS} -jitsi-udp-listen :${JITSI_PORT}"
elif [[ "${MODE}" == "sfu" ]]; then
  EXEC_ARGS="${EXEC_ARGS} -room ${ROOM_URLS}"
elif [[ "${MODE}" == "all" ]]; then
  EXEC_ARGS="${EXEC_ARGS} -udp-listen :${DION_PORT} -jitsi-udp-listen :${JITSI_PORT} -room ${ROOM_URLS}"
fi

if [[ "${ENABLE_PANEL}" == "y" ]]; then
  EXEC_ARGS="${EXEC_ARGS} -web-listen :${PANEL_PORT} -panel-user ${PANEL_USER} -panel-pass ${PANEL_PASS} -panel-path ${PANEL_PATH}"
  if [[ -n "${WEB_CERT}" && -n "${WEB_KEY}" ]]; then
    EXEC_ARGS="${EXEC_ARGS} -web-cert ${WEB_CERT} -web-key ${WEB_KEY}"
  fi
else
  EXEC_ARGS="${EXEC_ARGS} -web-listen \"\""
fi

log_info "Создаю systemd-сервис ${SERVICE_NAME}..."
cat >"${SERVICE_FILE}" <<EOF
[Unit]
Description=WrtcTun Server (${MODE})
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=${BIN_PATH} ${EXEC_ARGS}
Restart=always
RestartSec=3
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
EOF

systemctl daemon-reload
systemctl enable "${SERVICE_NAME}" >/dev/null 2>&1
systemctl restart "${SERVICE_NAME}"
sleep 2

SERVER_IP=$(detect_public_ip)

echo ""
echo -e "${CYAN}=== СТАТУС СЕРВЕРА ===${NC}"
if systemctl is-active --quiet "${SERVICE_NAME}"; then
  log_ok "Сервис ${SERVICE_NAME} активен (mode=${MODE})"
else
  log_err "Сервис не запустился! Последние логи:"
  journalctl -u "${SERVICE_NAME}" -n 25 --no-pager
  exit 1
fi

if [[ -n "${UDP_PORTS_CSV}" ]]; then
  ss -ulnp | grep -E "wrtctun-server" || true
fi

if [[ "${ENABLE_PANEL}" == "y" ]]; then
  echo ""
  echo -e "${CYAN}=== ВЕБ-ПАНЕЛЬ (3x-UI) ===${NC}"
  if [[ -n "${WEB_CERT}" && -n "${PANEL_DOMAIN}" ]]; then
    echo -e "URL (HTTPS): ${GREEN}https://${PANEL_DOMAIN}:${PANEL_PORT}/${PANEL_PATH}/${NC}"
  else
    echo -e "URL (HTTP):  ${GREEN}http://${SERVER_IP}:${PANEL_PORT}/${PANEL_PATH}/${NC}"
  fi
  echo "Логин:       ${PANEL_USER}"
  echo "Пароль:      ${PANEL_PASS}"
fi

echo ""
echo -e "${GREEN}=== ГОТОВЫЙ КОНФИГ ДЛЯ КЛИЕНТА (Android / ПК) ===${NC}"
echo "IP: ${SERVER_IP} | Режим: ${MODE} | Пароль: ${PASS_INPUT}"
echo ""

if [[ "${MODE}" == "turn_direct" || "${MODE}" == "all" ]]; then
  echo -e "${YELLOW}[DION — TURN Direct (порт ${DION_PORT}/udp)]${NC}"
  echo "{\"name\":\"DION ${SERVER_IP}\",\"host\":\"${SERVER_IP}\",\"udp\":\"${SERVER_IP}:${DION_PORT}\",\"pass\":\"${PASS_INPUT}\",\"mode\":\"turn_direct\",\"workers\":4}"
  echo ""
fi

if [[ "${MODE}" == "turn_postgres" || "${MODE}" == "all" ]]; then
  echo -e "${YELLOW}[Jitsi / PostgresPro — TURN Direct (порт ${JITSI_PORT}/udp)]${NC}"
  echo "{\"name\":\"Jitsi ${SERVER_IP}\",\"host\":\"${SERVER_IP}\",\"udp\":\"${SERVER_IP}:${JITSI_PORT}\",\"pass\":\"${PASS_INPUT}\",\"mode\":\"turn_postgres\",\"workers\":4}"
  echo ""
fi

if [[ "${MODE}" == "sfu" || "${MODE}" == "all" ]]; then
  echo -e "${YELLOW}[SFU]${NC}"
  echo "{\"name\":\"SFU ${SERVER_IP}\",\"host\":\"${SERVER_IP}\",\"pass\":\"${PASS_INPUT}\",\"mode\":\"sfu\",\"workers\":4,\"room\":\"${ROOM_URLS}\"}"
  echo ""
fi

echo -e "${CYAN}Полезные команды:${NC}"
echo "  Логи:         journalctl -u ${SERVICE_NAME} -f"
echo "  Перезапуск:   systemctl restart ${SERVICE_NAME}"
echo "  Остановить:   systemctl stop ${SERVICE_NAME}"
