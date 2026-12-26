#!/usr/bin/env bash
set -euo pipefail

REPO_RAW="https://raw.githubusercontent.com/VSd223/WrtcTun/main"
REPO_GIT="https://github.com/VSd223/WrtcTun.git"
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

cleanup_old_installation() {
  log_info "Проверяю и удаляю старую установку WrtcTun (если есть)..."
  for svc in wrtctun-server wrtctun webrtcvpn-node webrtcvpn; do
    if systemctl list-unit-files 2>/dev/null | grep -q "^${svc}\.service"; then
      systemctl stop "${svc}" 2>/dev/null || true
      systemctl disable "${svc}" 2>/dev/null || true
      rm -f "/etc/systemd/system/${svc}.service" "/lib/systemd/system/${svc}.service"
      log_warn "Удалён старый сервис: ${svc}.service"
    fi
  done
  if pgrep -x wrtctun-server >/dev/null 2>&1; then
    pkill -TERM -x wrtctun-server 2>/dev/null || true
    sleep 1
    pkill -KILL -x wrtctun-server 2>/dev/null || true
  fi
  rm -f "${BIN_PATH}"
  rm -rf /etc/wrtctun /opt/wrtctun
  systemctl daemon-reload 2>/dev/null || true
  log_ok "Старая установка очищена."
}

install_binary() {
  local arch
  arch=$(detect_arch)
  [[ "${arch}" == "unknown" ]] && arch="amd64"

  log_info "Подготовка git/Go и сборка wrtctun-server из исходников GitHub (${arch})..."
  if ! command -v curl >/dev/null 2>&1 || ! command -v git >/dev/null 2>&1 || ! command -v tar >/dev/null 2>&1; then
    export DEBIAN_FRONTEND=noninteractive
    apt-get update -qq && apt-get install -y -qq curl git tar ca-certificates >/dev/null
  fi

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
    curl -fsSL "https://go.dev/dl/go${go_ver}.linux-${arch}.tar.gz" -o /tmp/go.tar.gz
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
  local ports=("$@")
  log_info "Настраиваю IP forwarding, NAT и фаервол..."

  cat >/etc/sysctl.d/99-wrtctun.conf <<EOF
net.ipv4.ip_forward=1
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

  for p in "${ports[@]}"; do
    iptables -C INPUT -p udp --dport "${p}" -j ACCEPT 2>/dev/null || \
      iptables -I INPUT -p udp --dport "${p}" -j ACCEPT
    if command -v ufw >/dev/null 2>&1 && ufw status 2>/dev/null | grep -q "Status: active"; then
      ufw allow "${p}/udp" >/dev/null 2>&1 || true
    fi
  done
  log_ok "Сеть и фаервол настроены (интерфейс: ${iface:-unknown})."
}

echo ""
echo -e "${CYAN}==================================================${NC}"
echo -e "${CYAN}       WrtcTun Server — Установка с GitHub        ${NC}"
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
OPEN_PORTS=()

case "${MODE_CHOICE}" in
  1)
    MODE="turn_direct"
    prompt_read "UDP-порт для DION [51821]: " DION_PORT "51821"
    OPEN_PORTS=("${DION_PORT}")
    ;;
  2)
    MODE="turn_postgres"
    prompt_read "UDP-порт для Jitsi / PostgresPro [51823]: " JITSI_PORT "51823"
    OPEN_PORTS=("${JITSI_PORT}")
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
    OPEN_PORTS=("${DION_PORT}" "${JITSI_PORT}")
    ;;
esac

PASS_INPUT=""
prompt_read "Пароль туннеля (Enter — сгенерировать автоматически): " PASS_INPUT ""
if [[ -z "${PASS_INPUT}" ]]; then
  PASS_INPUT=$(gen_password)
  log_info "Сгенерирован пароль: ${PASS_INPUT}"
fi

install_binary
if [[ ${#OPEN_PORTS[@]} -gt 0 ]]; then
  configure_network "${OPEN_PORTS[@]}"
else
  configure_network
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
  journalctl -u "${SERVICE_NAME}" -n 20 --no-pager
  exit 1
fi

if [[ ${#OPEN_PORTS[@]} -gt 0 ]]; then
  ss -ulnp | grep -E "wrtctun-server" || true
fi

echo ""
echo -e "${GREEN}=== ГОТОВЫЙ КОНФИГ ДЛЯ КЛИЕНТА (Android / ПК) ===${NC}"
echo "IP: ${SERVER_IP} | Режим: ${MODE} | Пароль: ${PASS_INPUT}"
echo ""

if [[ "${MODE}" == "turn_direct" || "${MODE}" == "all" ]]; then
  echo -e "${YELLOW}[DION — TURN Direct (порт ${DION_PORT}/udp)]${NC}"
  echo "{\"name\":\"DION ${SERVER_IP}\",\"host\":\"${SERVER_IP}\",\"udp\":\"${SERVER_IP}:${DION_PORT}\",\"pass\":\"${PASS_INPUT}\",\"mode\":\"turn_direct\",\"workers\":4}"
  echo "(Ссылку DION клиент сгенерирует сам или вставьте свою в \"room\")"
  echo ""
fi

if [[ "${MODE}" == "turn_postgres" || "${MODE}" == "all" ]]; then
  echo -e "${YELLOW}[Jitsi / PostgresPro — TURN Direct (порт ${JITSI_PORT}/udp)]${NC}"
  echo "{\"name\":\"Jitsi ${SERVER_IP}\",\"host\":\"${SERVER_IP}\",\"udp\":\"${SERVER_IP}:${JITSI_PORT}\",\"pass\":\"${PASS_INPUT}\",\"mode\":\"turn_postgres\",\"workers\":4}"
  echo "(Ссылку Jitsi/PostgresPro клиент сгенерирует сам или вставьте свою в \"room\")"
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
