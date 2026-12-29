<div align="center">

# WrtcTun — WebRTC & ASTP Transport Framework

**Отказоустойчивый L3/TUN и Proxy транспортный фреймворк с многопоточной агрегацией каналов**

[![License: GPL v3](https://img.shields.io/badge/License-GPLv3-blue.svg?style=for-the-badge)](LICENSE)
[![Go](https://img.shields.io/badge/Core-Go%201.27-00ADD8.svg?style=for-the-badge&logo=go&logoColor=white)](core/go.mod)
[![Rust](https://img.shields.io/badge/PC%20Client-Rust%20%2B%20egui-DEA584.svg?style=for-the-badge&logo=rust&logoColor=black)](pc-client/Cargo.toml)
[![Android](https://img.shields.io/badge/Android-API%2024%2B%20(7.0%E2%80%9315)-3DDC84.svg?style=for-the-badge&logo=android&logoColor=white)](android/app/build.gradle.kts)

[Скачать релиз (Android & Windows)](https://github.com/VSd223/WrtcTun/releases/latest) • [Установка сервера (VPS)](server/README.md) • [Возможности](#-возможности) • [Скриншоты](#-скриншоты) • [Сборка](#-сборка-из-исходников) • [Лицензия](#-лицензия-gnu-gplv3)

</div>

---

**WrtcTun** — исследовательский и административный сетевой фреймворк с открытым исходным кодом для построения зашифрованных L3/TUN- и SOCKS5/HTTP-туннелей поверх WebRTC (DTLS-SRTP), TURN-релеев и прямых UDP/TCP-каналов с многопоточной агрегацией (ASTP).

> [!NOTE]
> **Назначение проекта:** проект разработан исключительно для **тестирования NAT-traversal, агрегации медиа-каналов, удалённого администрирования лабораторных/корпоративных стендов и исследования протоколов WebRTC/ICE/TURN**. Проект **не предназначен** для обхода государственных блокировок или нарушения законодательства.

---

## 📸 Скриншоты

### ПК версия (Windows — Rust UI + Go Core, все 5 вкладок)

![WrtcTun PC All Tabs](docs/screenshots/pc-all-tabs.png)

### Мобильная версия (Android — Jetpack Compose, все 5 вкладок)

![WrtcTun Android All Tabs](docs/screenshots/android-all-tabs.png)

---

## ✨ Возможности

| Компонент | Ключевые функции |
| :--- | :--- |
| **Ядро (Go)** | • `turn_direct` (**DION**, `:51821/udp`) — агрегация до **36** параллельных TURN-воркеров с шифрованием ASTP, фильтрацией облачных комнат (`is_on_cloud`), батчингом `1320/8`, буферами **8 МБ** и энергосберегающим keepalive (`8s`)<br>• `turn_postgres` (**Jitsi МСК TURN**, `:51823/udp`) — новый транспорт через BOSH + XMPP `extdisco:2` (`udp://` и `tls://` TURN-релеи) на отдельном серверном порту<br>• `media_video` / `ws` / `ws_turbo` / `split_ws` / `auto` — инкапсуляция в WebRTC RTP/VP8 и DataChannel/WS<br>• Встроенный локальный DNS-фильтр рекламы и телеметрии (`-adblock`) без сторонних зависимостей |
| **ПК-клиент (Rust)** | • Режим **TUN (Wintun)** для всего трафика и **Proxy (SOCKS5/HTTP)** с системным прокси<br>• Современный безрамочный интерфейс с 4 темами, 3D-сферой частиц, Jelly-слайдером и управлением с клавиатуры<br>• Автоопределение протокола по ссылке, генерация ссылок `DION` / `Jitsi` в редакторе, автозащита нерабочих звонков и передача модели устройства<br>• Импорт/экспорт профилей (`wrtctun://`, JSON), встроенный редактор профилей и SSH-деплой на VPS |
| **Android-клиент (Kotlin)** | • Поддержка новых (`arm64-v8a`, `x86_64`) и старых устройств (`armeabi-v7a`, `x86`), плюс универсальный APK<br>• Оптимизация батареи (кратковременный `WakeLock` + Doze-монитор) без разрывов во сне<br>• Автозащита нерабочих звонков, кнопка «Остановить» в тестах, автоопределение протокола по ссылке и передача модели устройства<br>• Раздельное туннелирование (Blacklist / Whitelist приложений, локальные подсети, автообновляемые списки), HTTP-пинг и SSH-деплой |
| **Серверная 3x-UI панель** | • Мониторинг CPU %, RAM, аптайма и стабильности соединений в реальном времени<br>• Живой график скорости Uplink/Downlink, управление профилями с лимитом трафика/дней и выходом (WARP / Xray) |

---

## 📥 Установка

Все готовые сборки доступны на странице [GitHub Releases (v1.1.5)](https://github.com/VSd223/WrtcTun/releases/latest):

### 📱 Android (7.0+ / API 24+)

**Универсальный установщик (подойдёт для любого устройства):**
- 📦 [**app-universal-release.apk**](https://github.com/VSd223/WrtcTun/releases/download/v1.1.5/app-universal-release.apk) — единый APK со всеми архитектурами внутри

**Отдельные сборки под конкретную архитектуру (меньше размер):**
| Файл | Для каких устройств |
| :--- | :--- |
| [**app-arm64-v8a-release.apk**](https://github.com/VSd223/WrtcTun/releases/download/v1.1.5/app-arm64-v8a-release.apk) | Современные 64-битные ARM-смартфоны *(рекомендуется)* |
| [**app-armeabi-v7a-release.apk**](https://github.com/VSd223/WrtcTun/releases/download/v1.1.5/app-armeabi-v7a-release.apk) | Старые 32-битные ARM-устройства |
| [**app-x86_64-release.apk**](https://github.com/VSd223/WrtcTun/releases/download/v1.1.5/app-x86_64-release.apk) | 64-битные x86_64 планшеты и эмуляторы |
| [**app-x86-release.apk**](https://github.com/VSd223/WrtcTun/releases/download/v1.1.5/app-x86-release.apk) | 32-битные x86 устройства и эмуляторы |

### 🖥 ПК версия (Windows x64)

| Вариант | Описание |
| :--- | :--- |
| 🛠 [**WrtcTun-PC-Setup-x64.exe**](https://github.com/VSd223/WrtcTun/releases/download/v1.1.5/WrtcTun-PC-Setup-x64.exe) | **Установщик Windows** — автоматическая установка в `%LOCALAPPDATA%\WrtcTun`, ярлыки на рабочий стол и в меню «Пуск», удаление через Windows |
| 📦 [**WrtcTun-PC-Windows-x64.zip**](https://github.com/VSd223/WrtcTun/releases/download/v1.1.5/WrtcTun-PC-Windows-x64.zip) | **Portable-версия** — распакуйте в любую папку и запустите `wrtctun-pc.exe` |

> [!TIP]
> На Windows для режима **TUN (весь трафик)** запускайте `wrtctun-pc.exe` от имени администратора. Режим **Proxy (SOCKS5 / HTTP)** работает без прав администратора.

---

### 🖧 Серверная часть (Linux VPS — одной командой с GitHub)

Если не хотите деплоить сервер через приложение по SSH, можно установить или полностью переустановить сервер вручную одной командой (от `root`):

```bash
bash <(curl -sL https://raw.githubusercontent.com/VSd223/WrtcTun/main/server/install.sh)
```

Скрипт сам удалит старую установку, спросит метод (`DION`, `Jitsi/PostgresPro`, `SFU` или `all`) и пароль, настроит NAT/фаервол и выведет готовый **JSON-конфиг** в консоль.
Полная инструкция (какой метод выбрать и как вставить конфиг в Android / ПК) — в [**server/README.md**](server/README.md).

---

## 📁 Структура репозитория

```text
WrtcTun/
├── core/                  # Исходный код ядра на Go
│   ├── cmd/client/        # Клиентское ядро (Android libclient.so / Desktop CLI)
│   ├── cmd/server/        # Серверное ядро + 3x-UI веб-панель (:8088)
│   └── pkg/               # Пакеты: config, deploy, proto, providers, tunnel, wrtc, xmpp
├── pc-client/             # Исходный код ПК-клиента (Rust + egui/eframe)
│   ├── src/               # Модули интерфейса, runner ядра, модели конфигов
│   └── assets/            # Иконка приложения
├── android/               # Android-клиент (Kotlin + Jetpack Compose)
├── server/                # Скрипт ручной установки и сборки сервера с GitHub (install.sh)
├── docs/screenshots/      # Скриншоты ПК и Android версий
├── scripts/               # Скрипты сборки ядер под все платформы
│   ├── build-cores.ps1    # Windows PowerShell (Linux/Win/macOS + Android 4 ABI)
│   └── build-cores.sh     # Linux/macOS Bash
├── LICENSE                # GNU General Public License v3.0 (GPLv3)
├── NOTICE                 # Уведомление об авторстве
└── README.md
```

---

## 🛠 Сборка из исходников

### 1. Сборка серверного и клиентского ядер (Go)

Скрипт собирает бинарники в `dist/core/server/<os>-<arch>/` и `dist/core/client/<os>-<arch>/`, а также нативные библиотеки `libclient.so` для Android (`arm64-v8a`, `armeabi-v7a`, `x86_64`, `x86`):

```powershell
# Windows (PowerShell)
.\scripts\build-cores.ps1
```

```bash
# Linux / macOS
chmod +x scripts/build-cores.sh
./scripts/build-cores.sh
```

### 2. Сборка ПК-клиента (Windows / Rust)

```powershell
cd core
go build -ldflags="-s -w" -o ..\pc-client\wrtctun-core.exe .\cmd\client
cd ..\pc-client
cargo build --release
```

### 3. Сборка Android APK

```bash
cd android
./gradlew assembleRelease --no-daemon
```

Готовые APK сохраняются в `android/app/build/outputs/apk/release/`.

### 4. Тестирование ядра

```bash
cd core
go test -count=1 ./pkg/...
```

---

## 🙏 Благодарности

- **[@Sidylink](https://github.com/Sidylink)** — спасибо за предоставленный список Jitsi-доменов, из которого были отобраны и добавлены новые рабочие Jitsi TURN-серверы в релизе **v1.1.9**.

---

## 📜 Лицензия (GNU GPLv3)

Этот проект распространяется под лицензией **GNU General Public License v3.0 (GPLv3)** с дополнительным требованием сохранения авторства (**Section 7b**) — см. [`LICENSE`](LICENSE) и [`NOTICE`](NOTICE).

- Любое использование, модификация или распространение исходного кода и скомпилированных бинарных файлов (включая APK, ПК-сборки, серверные бинарники и производные проекты) **обязывает** автора производной работы:
  1. Предоставить полный исходный код всех изменений в открытом доступе под лицензией **GPLv3**.
  2. Сохранить уведомления об авторских правах (`NOTICE`, `LICENSE`) в репозитории и видимое указание создателя проекта в интерфейсе (в настройках приложения и в футере веб-панели).
- Закрытое (проприетарное) распространение или удаление указания автора является **прямым нарушением условий лицензии GPLv3**.
