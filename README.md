# WrtcTun — WebRTC & ASTP Transport Framework

[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg)](LICENSE)
[![Go](https://img.shields.io/badge/Core-Go%201.27-00ADD8.svg)](core/go.mod)
[![Android](https://img.shields.io/badge/Android-API%2024%2B%20(7.0%E2%80%9315)-3DDC84.svg)](android/app/build.gradle.kts)

**WrtcTun** — исследовательский и административный сетевой фреймворк с открытым исходным кодом для построения отказоустойчивых зашифрованных L3/TUN-туннелей поверх WebRTC (DTLS-SRTP), TURN-релеев и прямых UDP/TCP-каналов с многопоточной агрегацией (ASTP).

> [!NOTE]
> **Назначение проекта:** проект разработан исключительно для **тестирования NAT-traversal, агрегации медиа-каналов, удалённого администрирования лабораторных/корпоративных стендов и исследования протоколов WebRTC/ICE/TURN**. Проект **не предназначен** для обхода государственных блокировок или нарушения законодательства.

---

## Возможности

- **Мультипротокольное ядро (Go):**
  - `turn_direct` — агрегация до 36 параллельных TURN-воркеров (UDP/TCP) с шифрованием ASTP.
  - `tcp_direct` — низколатентный прямой TCP-канал.
  - `media_video` / `ws` / `auto` — инкапсуляция трафика в WebRTC RTP/VP8 и DataChannel/WS.
  - Встроенный локальный DNS-фильтр рекламы/телеметрии (`-adblock`) без сторонних зависимостей.
- **Серверная 3x-UI веб-панель (`:8088`):**
  - Мониторинг CPU %, RAM (MB / %), аптайма и стабильности соединений в реальном времени.
  - Живой график скорости Uplink/Downlink (KB/s, Mbps), счётчик активных клиентов и воркеров.
  - Управление NAT/Port-Hopping, перенаправлением выхода (WARP / Xray JSON) и логами ядра.
- **Android-клиент (Jetpack Compose, Android 7.0+ / API 24+):**
  - Поддержка как новых (`arm64-v8a`, `x86_64`), так и старых устройств (`armeabi-v7a`, `x86`), плюс универсальный APK.
  - Управление профилями (импорт/экспорт URI и JSON), реальный HTTP-пинг через фоновый туннель.
  - Раздельное туннелирование (Blacklist / Whitelist приложений, локальные подсети, автообновляемые списки).
  - Экспорт логов в `.txt` и встроенный SSH-деплой серверного ядра.

---

## Структура репозитория

```text
WrtcTun/
├── core/                  # Исходный код ядра на Go
│   ├── cmd/client/        # Клиентское ядро (Android libclient.so / Desktop CLI)
│   ├── cmd/server/        # Серверное ядро + 3x-UI веб-панель (:8088)
│   └── pkg/               # Пакеты: config, deploy, proto, providers, tunnel, wrtc, xmpp
├── android/               # Android-клиент (Kotlin + Jetpack Compose)
├── scripts/               # Скрипты сборки ядер под все платформы
│   ├── build-cores.ps1    # Windows PowerShell (Linux/Win/macOS + Android 4 ABI)
│   └── build-cores.sh     # Linux/macOS Bash
├── LICENSE                # GNU General Public License v3.0 (GPLv3)
└── README.md
```

---

## Сборка ядер (Client & Server)

### 1. Сборка серверного и клиентского ядер под все платформы

Скрипт собирает бинарники в `dist/core/server/<os>-<arch>/` и `dist/core/client/<os>-<arch>/`, а также нативные библиотеки `libclient.so` для Android (`arm64-v8a`, `armeabi-v7a`, `x86_64`, `x86`):

**Windows (PowerShell):**
```powershell
.\scripts\build-cores.ps1
```

**Linux / macOS:**
```bash
chmod +x scripts/build-cores.sh
./scripts/build-cores.sh
```

Поддерживаемые серверные цели:
- `linux/amd64`, `linux/arm64`, `linux/386`
- `windows/amd64`
- `darwin/amd64`, `darwin/arm64`

### 2. Сборка Android APK (для всех архитектур + универсальный)

```bash
cd android
./gradlew assembleRelease --no-daemon
```

На выходе в `android/app/build/outputs/apk/release/` формируются:
- `app-arm64-v8a-release.apk` — современные 64-битные ARM-устройства
- `app-armeabi-v7a-release.apk` — старые 32-битные ARM-устройства
- `app-x86_64-release.apk` / `app-x86-release.apk` — x86/x86_64 планшеты и эмуляторы
- `app-universal-release.apk` — единый универсальный APK для любых устройств (Android 7.0+)

### 3. Тестирование ядра

```bash
cd core
go test -count=1 ./pkg/...
```

---

## Лицензия и политика использования (GNU GPLv3)

Этот проект распространяется под лицензией **GNU General Public License v3.0 (GPLv3)** с дополнительным требованием сохранения авторства (**Section 7b**) — см. [`LICENSE`](LICENSE) и [`NOTICE`](NOTICE).

- Любое использование, модификация или распространение исходного кода и скомпилированных бинарных файлов (включая APK, серверные бинарники и производные проекты) **обязывает** автора производной работы:
  1. Предоставить полный исходный код всех изменений в открытом доступе под лицензией **GPLv3**.
  2. Сохранить уведомления об авторских правах (`NOTICE`, `LICENSE`) в репозитории и видимое указание создателя проекта в интерфейсе (в настройках приложения и в футере веб-панели).
- Закрытое (проприетарное) распространение или удаление указания автора является **прямым нарушением условий лицензии GPLv3**.
