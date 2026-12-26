package deploy

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"os"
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

	logFn("[3/6] Остановка старого сервиса и загрузка wrtctun-server...")
	_, _ = runCmd(client, "systemctl stop wrtctun-server 2>/dev/null || true", nil)

	srvArch := "amd64"
	if strings.Contains(strings.ToLower(arch), "aarch64") || strings.Contains(strings.ToLower(arch), "arm64") {
		srvArch = "arm64"
	}
	ghURL := fmt.Sprintf("https://raw.githubusercontent.com/VSd223/WrtcTun/main/server/bin/wrtctun-server-linux-%s", srvArch)
	logFn("[3/6] Пробую скачать свежее ядро с GitHub (" + srvArch + ")...")
	ghCmd := fmt.Sprintf(
		"(curl -fsSL --connect-timeout 8 --max-time 45 %q -o /usr/local/bin/wrtctun-server.tmp || wget -qT 15 -O /usr/local/bin/wrtctun-server.tmp %q) && "+
			"[ -s /usr/local/bin/wrtctun-server.tmp ] && chmod +x /usr/local/bin/wrtctun-server.tmp && "+
			"mv /usr/local/bin/wrtctun-server.tmp /usr/local/bin/wrtctun-server && echo GH_OK",
		ghURL, ghURL,
	)
	ghOut, ghErr := runCmd(client, ghCmd, nil)
	if ghErr == nil && strings.Contains(ghOut, "GH_OK") {
		logFn("[3/6] Свежее ядро скачано с GitHub в /usr/local/bin/wrtctun-server")
	} else {
		_, _ = runCmd(client, "rm -f /usr/local/bin/wrtctun-server.tmp", nil)
		logFn("[3/6] GitHub недоступен с VPS, загружаю встроенный бинарник из приложения...")
		if err := uploadLocalServerBinary(client, cfg.BinPath, logFn); err != nil {
			return err
		}
		logFn("[3/6] Бинарник загружен в /usr/local/bin/wrtctun-server")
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
		existingCreds, _ := runCmd(client, `sed -n 's/.*-panel-user "\([^"]*\)" -panel-pass "\([^"]*\)".*/\1|\2/p' /etc/systemd/system/wrtctun-server.service 2>/dev/null | head -n 1`, nil)
		parts := strings.SplitN(strings.TrimSpace(existingCreds), "|", 2)
		if len(parts) == 2 && strings.TrimSpace(parts[0]) != "" && strings.TrimSpace(parts[1]) != "" {
			panelUser = strings.TrimSpace(parts[0])
			panelPass = strings.TrimSpace(parts[1])
			logFn("[PANEL] Сохранены текущие учётные данные панели")
		} else {
			var ub [2]byte
			_, _ = rand.Read(ub[:])
			panelUser = "admin_" + hex.EncodeToString(ub[:])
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
			var sp [6]byte
			_, _ = rand.Read(sp[:])
			panelPath = "wt_" + hex.EncodeToString(sp[:])
		}
		panelArgs = fmt.Sprintf(" -panel-user %q -panel-pass %q -panel-path %q", panelUser, panelPass, panelPath)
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
`, srvMode, strings.Join(strings.FieldsFunc(cfg.RoomURL, func(r rune) bool { return r == ',' || r == '\n' || r == '\r' || r == ';' || r == ' ' || r == '\t' }), ","), cfg.TunnelPassword, prof, mtu, func() string { if cfg.DeployPanel { return ":8088" }; return "" }(), panelArgs)

	unitCmd := fmt.Sprintf("cat <<'EOF' > /etc/systemd/system/wrtctun-server.service\n%sEOF\nsystemctl daemon-reload && systemctl enable --now wrtctun-server", unit)
	if _, err := runCmd(client, unitCmd, logFn); err != nil {
		return fmt.Errorf("systemd setup failed: %w", err)
	}

	logFn("[6/6] Проверка запуска и первых логов сервиса...")
	if cfg.DeployPanel {
		logFn(fmt.Sprintf("[PANEL] Веб-панель: http://%s:8088/%s/", cfg.Host, panelPath))
		logFn(fmt.Sprintf("[PANEL] Логин: %s | Пароль: %s (хранится 30 дней)", panelUser, panelPass))
	} else {
		logFn("[PANEL] Веб-панель отключена (не устанавливалась)")
	}
	time.Sleep(1500 * time.Millisecond)
	status, err := runCmd(client, "systemctl is-active wrtctun-server", logFn)
	_, _ = runCmd(client, "journalctl -u wrtctun-server -n 12 --no-pager", logFn)
	if err != nil || strings.TrimSpace(status) != "active" {
		return fmt.Errorf("сервис wrtctun-server не активен (%s)", status)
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


func uploadLocalServerBinary(client *ssh.Client, binPath string, logFn func(string)) error {
	f, err := os.Open(binPath)
	if err != nil {
		return fmt.Errorf("open local server binary %s: %w", binPath, err)
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	total := st.Size()

	sess, err := client.NewSession()
	if err != nil {
		return err
	}
	stdin, err := sess.StdinPipe()
	if err != nil {
		sess.Close()
		return err
	}
	if err := sess.Start("cat > /usr/local/bin/wrtctun-server.tmp && chmod +x /usr/local/bin/wrtctun-server.tmp && mv /usr/local/bin/wrtctun-server.tmp /usr/local/bin/wrtctun-server"); err != nil {
		sess.Close()
		return fmt.Errorf("remote upload start: %w", err)
	}

	buf := make([]byte, 64*1024)
	var sent int64
	lastPct := -1
	for {
		n, rerr := f.Read(buf)
		if n > 0 {
			if _, werr := stdin.Write(buf[:n]); werr != nil {
				stdin.Close()
				sess.Close()
				return fmt.Errorf("upload write: %w", werr)
			}
			sent += int64(n)
			if total > 0 {
				pct := int((sent * 100) / total)
				if pct/20 > lastPct/20 {
					lastPct = pct
					logFn(fmt.Sprintf("[3/6] Загружено %d%% (%.1f / %.1f MB)", pct, float64(sent)/(1024*1024), float64(total)/(1024*1024)))
				}
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			stdin.Close()
			sess.Close()
			return rerr
		}
	}
	_ = stdin.Close()
	if err := sess.Wait(); err != nil {
		sess.Close()
		return fmt.Errorf("upload finish: %w", err)
	}
	sess.Close()
	return nil
}
