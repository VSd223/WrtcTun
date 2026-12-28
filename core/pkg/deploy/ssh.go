package deploy

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

type DeployConfig struct {
	Host           string
	Port           string
	User           string
	Password       string
	PrivateKey     string
	BinPath        string
	RoomURL        string
	TunnelPassword string
	Profile        string
	ServerMode     string
	DeployPanel    bool
	PanelUser      string
	PanelPass      string
	PanelPort      int
	PanelDomain    string
	MTU            int
}

func buildSSHAuth(password, privateKey string) ([]ssh.AuthMethod, error) {
	var authMethods []ssh.AuthMethod
	if strings.TrimSpace(privateKey) != "" {
		var signer ssh.Signer
		var err error
		if password != "" {
			signer, err = ssh.ParsePrivateKeyWithPassphrase([]byte(privateKey), []byte(password))
		}
		if signer == nil {
			signer, err = ssh.ParsePrivateKey([]byte(privateKey))
		}
		if err != nil {
			return nil, fmt.Errorf("SSH private key: %w", err)
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	}
	if password != "" {
		authMethods = append(authMethods, ssh.Password(password))
	}
	if len(authMethods) == 0 {
		return nil, fmt.Errorf("не указан ни SSH пароль, ни приватный ключ")
	}
	return authMethods, nil
}

func dialSSH(ctx context.Context, host, port, user, password, privateKey string) (*ssh.Client, error) {
	authMethods, err := buildSSHAuth(password, privateKey)
	if err != nil {
		return nil, err
	}
	if port == "" {
		port = "22"
	}
	if user == "" {
		user = "root"
	}
	cfg := &ssh.ClientConfig{
		User:            user,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         12 * time.Second,
	}
	d := net.Dialer{Timeout: 12 * time.Second}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, port))
	if err != nil {
		return nil, fmt.Errorf("TCP %s:%s: %w", host, port, err)
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, net.JoinHostPort(host, port), cfg)
	if err != nil {
		conn.Close()
		return nil, fmt.Errorf("SSH handshake: %w", err)
	}
	return ssh.NewClient(c, chans, reqs), nil
}

func runCmd(client *ssh.Client, cmd string, logFn func(string)) (string, error) {
	sess, err := client.NewSession()
	if err != nil {
		return "", err
	}
	defer sess.Close()
	out, err := sess.CombinedOutput(cmd)
	text := strings.TrimSpace(string(out))
	if logFn != nil && text != "" {
		sc := bufio.NewScanner(strings.NewReader(text))
		for sc.Scan() {
			logFn("  " + sc.Text())
		}
	}
	return text, err
}

// DeployAndStart uploads wrtctun-server, configures NAT/forwarding, installs systemd unit, and starts it.
func DeployAndStart(ctx context.Context, cfg DeployConfig, logFn func(string)) error {
	logFn(fmt.Sprintf("[1/6] Подключение по SSH к %s@%s:%s...", cfg.User, cfg.Host, cfg.Port))
	client, err := dialSSH(ctx, cfg.Host, cfg.Port, cfg.User, cfg.Password, cfg.PrivateKey)
	if err != nil {
		return err
	}
	defer client.Close()
	logFn("[1/6] SSH-соединение установлено.")

	logFn("[2/6] Проверка системы и сетевого интерфейса...")
	arch, err := runCmd(client, "uname -sm", logFn)
	if err != nil {
		return fmt.Errorf("uname failed: %w", err)
	}
	if !strings.Contains(strings.ToLower(arch), "x86_64") && !strings.Contains(strings.ToLower(arch), "amd64") {
		logFn("[WARN] Сервер не x86_64 (" + arch + "), встроенный бинарник собран под linux/amd64.")
	}
	iface, _ := runCmd(client, `ip route get 1.1.1.1 2>/dev/null | awk '{for(i=1;i<=NF;i++) if($i=="dev"){print $(i+1); exit}}'`, nil)
	if iface == "" {
		iface = "eth0"
	}
	logFn("[2/6] Внешний интерфейс: " + iface)
	panelPort := cfg.PanelPort
	if cfg.DeployPanel {
		if panelPort <= 0 || panelPort > 65535 {
			var prb [2]byte
			_, _ = rand.Read(prb[:])
			panelPort = 15000 + (int(prb[0])<<8|int(prb[1]))%40000
		}
		logFn(fmt.Sprintf("[2/6] Проверка порта панели :%d на занятость...", panelPort))
		chkCmd := fmt.Sprintf(`(ss -tlnp 2>/dev/null || netstat -tlnp 2>/dev/null || true) | grep -E '(:|\.)%d\b' | grep -v 'wrtctun-server' || true`, panelPort)
		busyOut, _ := runCmd(client, chkCmd, nil)
		if strings.TrimSpace(busyOut) != "" {
			return fmt.Errorf("порт панели :%d уже занят другим процессом (%s). Укажите другой порт!", panelPort, strings.TrimSpace(busyOut))
		}
		logFn(fmt.Sprintf("[2/6] Порт :%d свободен.", panelPort))
	}

	logFn("[3/6] Остановка старого сервиса и сборка wrtctun-server из исходников GitHub...")
	_, _ = runCmd(client, "systemctl stop wrtctun-server 2>/dev/null || true", nil)

	srvArch := "amd64"
	if strings.Contains(strings.ToLower(arch), "aarch64") || strings.Contains(strings.ToLower(arch), "arm64") {
		srvArch = "arm64"
	}
	logFn("[3/6] Скачивание готового ядра wrtctun-server-linux-" + srvArch + " с GitHub...")
	fastDlCmd := fmt.Sprintf(`curl -fsSL --connect-timeout 10 --max-time 60 "https://github.com/VSd223/WrtcTun/releases/latest/download/wrtctun-server-linux-%s" -o /usr/local/bin/wrtctun-server.tmp && chmod +x /usr/local/bin/wrtctun-server.tmp && mv /usr/local/bin/wrtctun-server.tmp /usr/local/bin/wrtctun-server && echo FAST_OK`, srvArch)
	fastOut, fastErr := runCmd(client, fastDlCmd, logFn)
	if fastErr == nil && strings.Contains(fastOut, "FAST_OK") {
		logFn("[3/6] Готовое ядро скачано с GitHub за секунду!")
	} else {
		logFn("[3/6] Готовый бинарник не скачался, собираем из исходников (" + srvArch + ")...")
	buildCmd := fmt.Sprintf(`set -e
export PATH="/usr/local/go/bin:$PATH"
if ! command -v git >/dev/null 2>&1 || ! command -v curl >/dev/null 2>&1 || ! command -v tar >/dev/null 2>&1; then
  export DEBIAN_FRONTEND=noninteractive
  apt-get update -qq && apt-get install -y -qq git curl tar ca-certificates >/dev/null
fi
NEED_GO=1
if command -v go >/dev/null 2>&1; then
  GV=$(go version 2>/dev/null | sed -n 's/.*go\([0-9]*\.[0-9]*\).*/\1/p')
  if [ -n "$GV" ] && [ "$(printf '%%s\n1.27\n' "$GV" | sort -V | head -n1)" = "1.27" ]; then
    NEED_GO=0
  fi
fi
if [ "$NEED_GO" = "1" ]; then
  curl -fsSL --connect-timeout 15 --max-time 120 "https://go.dev/dl/go1.27.2.linux-%s.tar.gz" -o /tmp/go.tar.gz
  rm -rf /usr/local/go && tar -C /usr/local -xzf /tmp/go.tar.gz && rm -f /tmp/go.tar.gz
  export PATH="/usr/local/go/bin:$PATH"
fi
TMP_SRC="/tmp/wrtctun-src-$$"
rm -rf "$TMP_SRC"
git clone --depth 1 https://github.com/VSd223/WrtcTun.git "$TMP_SRC"
cd "$TMP_SRC/core"
GOTOOLCHAIN=auto CGO_ENABLED=0 go build -ldflags="-s -w" -o /usr/local/bin/wrtctun-server.tmp ./cmd/server
chmod +x /usr/local/bin/wrtctun-server.tmp
mv /usr/local/bin/wrtctun-server.tmp /usr/local/bin/wrtctun-server
rm -rf "$TMP_SRC"
echo BUILD_OK`, srvArch)

	buildOut, buildErr := runCmd(client, buildCmd, logFn)
	if buildErr != nil || !strings.Contains(buildOut, "BUILD_OK") {
		return fmt.Errorf("сборка wrtctun-server на сервере не удалась: %v", buildErr)
	}
		logFn("[3/6] Ядро скомпилировано из исходников GitHub в /usr/local/bin/wrtctun-server")
	}

	logFn("[4/6] Настройка ip_forward=1 и iptables NAT (MASQUERADE)...")
	natCmd := fmt.Sprintf(
		`sysctl -w net.ipv4.ip_forward=1 >/dev/null && `+
			`printf "net.ipv4.ip_forward=1\nnet.ipv4.conf.all.rp_filter=2\nnet.ipv4.conf.default.rp_filter=2\n" > /etc/sysctl.d/99-wrtctun.conf && `+
			`sysctl --system >/dev/null 2>&1 || true; `+
			`iptables -t nat -C POSTROUTING -s 172.112.224.0/24 -o %s -j MASQUERADE 2>/dev/null || iptables -t nat -A POSTROUTING -s 172.112.224.0/24 -o %s -j MASQUERADE; `+
			`iptables -C FORWARD -i wrtctun-srv -j ACCEPT 2>/dev/null || iptables -I FORWARD 1 -i wrtctun-srv -j ACCEPT; `+
			`iptables -C FORWARD -o wrtctun-srv -m state --state RELATED,ESTABLISHED -j ACCEPT 2>/dev/null || iptables -I FORWARD 2 -o wrtctun-srv -m state --state RELATED,ESTABLISHED -j ACCEPT`,
		iface, iface,
	)
	if _, err := runCmd(client, natCmd, logFn); err != nil {
		logFn("[WARN] Ошибка части правил NAT: " + err.Error())
	}

	logFn("[5/6] Создание systemd-сервиса wrtctun-server...")
	mtu := cfg.MTU
	if mtu <= 0 {
		mtu = 1400
	}
	prof := cfg.Profile
	if prof == "" {
		prof = "direct"
	}
	srvMode := strings.ToLower(strings.TrimSpace(cfg.ServerMode))
	if srvMode == "" {
		srvMode = "all"
	}
	panelUser := ""
	panelPass := ""
	panelPath := ""
	panelArgs := ""
	if cfg.DeployPanel {
		if strings.TrimSpace(cfg.PanelUser) != "" {
			panelUser = strings.TrimSpace(cfg.PanelUser)
		}
		if strings.TrimSpace(cfg.PanelPass) != "" {
			panelPass = strings.TrimSpace(cfg.PanelPass)
		}
		if panelUser == "" || panelPass == "" {
			existingCreds, _ := runCmd(client, `sed -n 's/.*-panel-user "\([^"]*\)" -panel-pass "\([^"]*\)".*/\1|\2/p' /etc/systemd/system/wrtctun-server.service 2>/dev/null | head -n 1`, nil)
			parts := strings.SplitN(strings.TrimSpace(existingCreds), "|", 2)
			if len(parts) == 2 && strings.TrimSpace(parts[0]) != "" && strings.TrimSpace(parts[1]) != "" {
				if panelUser == "" {
					panelUser = strings.TrimSpace(parts[0])
				}
				if panelPass == "" {
					panelPass = strings.TrimSpace(parts[1])
				}
				logFn("[PANEL] Сохранены текущие учётные данные панели")
			}
		}
		if panelUser == "" {
			var ub [2]byte
			_, _ = rand.Read(ub[:])
			panelUser = "admin_" + hex.EncodeToString(ub[:])
		}
		if panelPass == "" {
			const alpha = "abcdefghjkmnpqrstuvwxyzABCDEFGHJKMNPQRSTUVWXYZ23456789"
			var pb [14]byte
			_, _ = rand.Read(pb[:])
			for i := range pb {
				pb[i] = alpha[int(pb[i])%len(alpha)]
			}
			panelPass = string(pb[:])
		}
		existingPath, _ := runCmd(client, `sed -n 's/.*-panel-path "\([^"]*\)".*/\1/p' /etc/systemd/system/wrtctun-server.service 2>/dev/null | head -n 1`, nil)
		panelPath = strings.Trim(strings.TrimSpace(existingPath), "/")
		if panelPath == "" {
			var sp [10]byte
			_, _ = rand.Read(sp[:])
			panelPath = "wt_" + hex.EncodeToString(sp[:])
		}
		panelArgs = fmt.Sprintf(" -panel-user %q -panel-pass %q -panel-path %q", panelUser, panelPass, panelPath)
		dom := sanitizeDomain(cfg.PanelDomain)
		if dom != "" {
			logFn("[SSL] Выпуск Let's Encrypt сертификата для домена " + dom + "...")
			certCmd := fmt.Sprintf(`if ! command -v certbot >/dev/null 2>&1; then DEBIAN_FRONTEND=noninteractive apt-get update -qq && apt-get install -y -qq certbot >/dev/null; fi
certbot certonly --standalone --non-interactive --agree-tos --register-unsafely-without-email -d %s && test -f /etc/letsencrypt/live/%s/fullchain.pem && echo CERT_OK`, dom, dom)
			cOut, cErr := runCmd(client, certCmd, logFn)
			if cErr == nil && strings.Contains(cOut, "CERT_OK") {
				panelArgs += fmt.Sprintf(` -web-cert "/etc/letsencrypt/live/%s/fullchain.pem" -web-key "/etc/letsencrypt/live/%s/privkey.pem"`, dom, dom)
				logFn("[SSL] Сертификат получен и привязан к панели (HTTPS)")
			} else {
				logFn("[WARN] Не удалось выпустить SSL для " + dom + " (проверьте A-запись и 80/TCP). Панель будет на HTTP.")
			}
		}
	}

	unit := fmt.Sprintf(`[Unit]
Description=WrtcTun SFU VPN Server
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=/usr/local/bin/wrtctun-server -mode %s -room %q -password %q -profile %s -mtu %d -web-listen %q%s
Restart=always
RestartSec=3
LimitNOFILE=65535

[Install]
WantedBy=multi-user.target
`, srvMode, func() string { if cfg.DeployPanel && srvMode == "all" { return "" }; return strings.Join(strings.FieldsFunc(cfg.RoomURL, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' || r == ';' || r == ' ' || r == '\t' }), ",") }(), cfg.TunnelPassword, prof, mtu, func() string { if cfg.DeployPanel { return fmt.Sprintf(":%d", panelPort) }; return "" }(), panelArgs)

	unitCmd := fmt.Sprintf("cat <<'EOF' > /etc/systemd/system/wrtctun-server.service\n%sEOF\nsystemctl daemon-reload && systemctl enable wrtctun-server && systemctl restart wrtctun-server", unit)
	if _, err := runCmd(client, unitCmd, logFn); err != nil {
		return fmt.Errorf("systemd setup failed: %w", err)
	}

	logFn("[6/6] Проверка запуска и первых логов сервиса...")
	if cfg.DeployPanel {
		dom := sanitizeDomain(cfg.PanelDomain)
		if dom != "" && strings.Contains(panelArgs, "-web-cert") {
			logFn(fmt.Sprintf("[PANEL] Веб-панель: https://%s:%d/%s/", dom, panelPort, panelPath))
		} else {
			logFn(fmt.Sprintf("[PANEL] Веб-панель: http://%s:%d/%s/", cfg.Host, panelPort, panelPath))
		}
		logFn(fmt.Sprintf("[PANEL] Логин: %s | Пароль: %s (хранится 30 дней)", panelUser, panelPass))
	} else {
		logFn("[PANEL] Веб-панель отключена (не устанавливалась)")
	}
	var status string
	for i := 0; i < 4; i++ {
		time.Sleep(2 * time.Second)
		st, _ := runCmd(client, "systemctl is-active wrtctun-server", nil)
		status = strings.TrimSpace(st)
		if status == "active" {
			break
		}
	}
	logFn("[6/6] Статус сервиса: " + status)
	jOut, _ := runCmd(client, "journalctl -u wrtctun-server -n 15 --no-pager", logFn)
	if status != "active" {
		return fmt.Errorf("сервис wrtctun-server не активен (%s): %s", status, jOut)
	}
	logFn("[ГОТОВО] Сервер WrtcTun установлен и запущен!")
	return nil
}

// ServerAction runs status / restart / stop / logs on the remote VPS.
func ServerAction(ctx context.Context, host, port, user, password, privateKey, action string, logFn func(string)) error {
	logFn(fmt.Sprintf("[SSH] Подключение к %s@%s:%s (%s)...", user, host, port, action))
	client, err := dialSSH(ctx, host, port, user, password, privateKey)
	if err != nil {
		return err
	}
	defer client.Close()

	var cmd string
	switch action {
	case "status":
		cmd = "systemctl status wrtctun-server --no-pager -l | head -n 20; echo '--- LOGS ---'; journalctl -u wrtctun-server -n 15 --no-pager"
	case "restart":
		cmd = "systemctl restart wrtctun-server && sleep 1 && systemctl is-active wrtctun-server && journalctl -u wrtctun-server -n 10 --no-pager"
	case "stop":
		cmd = "systemctl stop wrtctun-server && echo 'stopped'"
	case "logs":
		cmd = "journalctl -u wrtctun-server -n 40 --no-pager"
	case "uninstall":
		cmd = "systemctl stop wrtctun-server 2>/dev/null || true; systemctl disable wrtctun-server 2>/dev/null || true; rm -f /etc/systemd/system/wrtctun-server.service /usr/local/bin/wrtctun-server; rm -rf /etc/wrtctun; systemctl daemon-reload; echo '[UNINSTALL] Сервер и веб-панель полностью удалены с VPS'"
	default:
		return fmt.Errorf("unknown action: %s", action)
	}
	_, err = runCmd(client, cmd, logFn)
	return err
}




func sanitizeDomain(d string) string {
	d = strings.ToLower(strings.TrimSpace(d))
	d = strings.TrimPrefix(d, "https://")
	d = strings.TrimPrefix(d, "http://")
	d = strings.Split(d, "/")[0]
	d = strings.Split(d, ":")[0]
	if d == "" || !strings.Contains(d, ".") {
		return ""
	}
	for _, ch := range d {
		if !((ch >= 'a' && ch <= 'z') || (ch >= '0' && ch <= '9') || ch == '.' || ch == '-') {
			return ""
		}
	}
	return d
}

// IssuePanelCert issues a Let's Encrypt certificate on an existing VPS and updates wrtctun-server.service.
func IssuePanelCert(ctx context.Context, host, port, user, password, privateKey, domain string, logFn func(string)) error {
	dom := sanitizeDomain(domain)
	if dom == "" {
		return fmt.Errorf("укажите корректный домен (например vpn.example.com)")
	}
	logFn(fmt.Sprintf("[SSH] Подключение к %s@%s:%s для выпуска SSL (%s)...", user, host, port, dom))
	client, err := dialSSH(ctx, host, port, user, password, privateKey)
	if err != nil {
		return err
	}
	defer client.Close()
	cmd := fmt.Sprintf(`set -e
if ! command -v certbot >/dev/null 2>&1; then
  DEBIAN_FRONTEND=noninteractive apt-get update -qq && apt-get install -y -qq certbot >/dev/null
fi
certbot certonly --standalone --non-interactive --agree-tos --register-unsafely-without-email -d %s
CERT="/etc/letsencrypt/live/%s/fullchain.pem"
KEY="/etc/letsencrypt/live/%s/privkey.pem"
test -f "$CERT" && test -f "$KEY"
UNIT="/etc/systemd/system/wrtctun-server.service"
if [ -f "$UNIT" ]; then
  sed -i 's/ -web-cert "[^"]*"//g; s/ -web-key "[^"]*"//g' "$UNIT"
  sed -i "s|^ExecStart=.*|& -web-cert \"$CERT\" -web-key \"$KEY\"|" "$UNIT"
  systemctl daemon-reload && systemctl restart wrtctun-server
fi
echo CERT_ATTACHED`, dom, dom, dom)
	out, err := runCmd(client, cmd, logFn)
	if err != nil || !strings.Contains(out, "CERT_ATTACHED") {
		return fmt.Errorf("не удалось выпустить SSL для %s: %v", dom, err)
	}
	logFn("[SSL] Сертификат установлен! Панель перезапущена с HTTPS для " + dom)
	return nil
}


// UpdateServerBinary downloads the ready wrtctun-server binary from GitHub latest release and restarts wrtctun-server.
func UpdateServerBinary(ctx context.Context, host, port, user, password, privateKey string, logFn func(string)) error {
	logFn(fmt.Sprintf("[SSH] Подключение к %s@%s:%s для обновления бинарника...", user, host, port))
	client, err := dialSSH(ctx, host, port, user, password, privateKey)
	if err != nil {
		return err
	}
	defer client.Close()
	cmd := `set -e
ARCH=$(uname -m)
SRV_ARCH="amd64"
case "$ARCH" in aarch64|arm64) SRV_ARCH="arm64" ;; esac
URL="https://github.com/VSd223/WrtcTun/releases/latest/download/wrtctun-server-linux-${SRV_ARCH}"
echo "[UPDATE] Скачивание $URL..."
curl -fSL --connect-timeout 15 --max-time 120 "$URL" -o /usr/local/bin/wrtctun-server.new
chmod +x /usr/local/bin/wrtctun-server.new
systemctl stop wrtctun-server 2>/dev/null || true
mv /usr/local/bin/wrtctun-server.new /usr/local/bin/wrtctun-server
systemctl start wrtctun-server
sleep 1
systemctl is-active wrtctun-server
echo UPDATE_OK`
	out, err := runCmd(client, cmd, logFn)
	if err != nil || !strings.Contains(out, "UPDATE_OK") {
		return fmt.Errorf("обновление бинарника не удалось: %v", err)
	}
	logFn("[UPDATE] Готовый бинарник сервера скачан и запущен!")
	return nil
}
