# Установка сервера WrtcTun через GitHub

Интерактивный установщик для Linux VPS (`Ubuntu` / `Debian`, `x86_64` / `arm64`).

## Быстрая установка одной командой

Выполните на сервере от `root`:

```bash
bash <(curl -sL https://raw.githubusercontent.com/VSd223/WrtcTun/main/server/install.sh)
```

## Что делает скрипт

1. **Очищает старую установку**: останавливает и удаляет старые `systemd`-сервисы (`wrtctun-server` и др.), старый бинарник и конфиги.
2. **Спрашивает режим работы**:
   - `1` — **TURN Direct (DION)** (`:51821/udp`) — ссылки на звонки серверу **не нужны** (их генерирует клиент).
   - `2` — **TURN Direct (Jitsi / PostgresPro)** (`:51823/udp`) — ссылки на звонки серверу **не нужны**.
   - `3` — **SFU (Контур.Толк / Jitsi SFU)** — запросит ссылку(и) на звонок.
   - `4` — **Всё сразу (`all`)** — поднимет DION, Jitsi TURN и SFU (запросит ссылки для SFU).
3. **Запрашивает пароль** (или генерирует случайный, если нажать Enter).
4. **Устанавливает ядро `wrtctun-server`** (скачивает готовый статический бинарник из `server/bin/` под вашу архитектуру, либо собирает из `core/cmd/server`).
5. **Настраивает сеть и фаервол**: включает `net.ipv4.ip_forward=1`, прописывает `iptables MASQUERADE` и открывает выбранные UDP-порты (включая `ufw`, если активен).
6. **Запускает `systemd`-сервис `wrtctun-server`** и выводит в консоль готовый JSON-конфиг для импорта в Android и ПК-клиент.

## Полезные команды на сервере

```bash
systemctl status wrtctun-server
journalctl -u wrtctun-server -f
systemctl restart wrtctun-server
```
