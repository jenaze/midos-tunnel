<div align="center">

<img src="docs/logo.png" width="140" alt="Midos Tunnel logo">

# Midos Tunnel

[**📚 راهنمای فارسی و اتصال دو سرور**](https://jenaze.github.io/midos-tunnel/#start) · [**English documentation**](https://jenaze.github.io/midos-tunnel/?lang=en#start)

[محاسبهٔ پورت‌ها](https://jenaze.github.io/midos-tunnel/#planner) · [طراحی شبکه](https://jenaze.github.io/midos-tunnel/#designer) · [باندینگ](https://jenaze.github.io/midos-tunnel/#bond) · [تست پروتکل‌ها](https://jenaze.github.io/midos-tunnel/#benchmark)

[متن کامل فارسی](docs/guide-fa.md) · [English manual](docs/guide-en.md)

**Fast, stealthy Iran ⇄ abroad tunnels with a complete web panel**<br>
Direct, reverse and kernel tunnels · fleet management from one "mother" server · 3D network designer

[![Midos release](https://github.com/jenaze/midos-tunnel/actions/workflows/release.yml/badge.svg)](https://github.com/jenaze/midos-tunnel/actions/workflows/release.yml)
[![Platform](https://img.shields.io/badge/platform-linux%20amd64%20%7C%20arm64-3d45aa?style=flat-square)](#requirements)
[![Go](https://img.shields.io/badge/Go-1.26-00ADD8?style=flat-square&logo=go&logoColor=white)](core/go.mod)
[![License](https://img.shields.io/badge/license-source--available-8f96f0?style=flat-square)](LICENSE)

[**English**](#english) · [**فارسی**](#فارسی)

<img src="docs/screenshots/en/dashboard.png" alt="Midos Tunnel dashboard" width="920">

</div>

## Install from this fork · نصب از همین فورک

[**GitHub Actions → Midos release**](https://github.com/jenaze/midos-tunnel/actions/workflows/release.yml) · [**Releases**](https://github.com/jenaze/midos-tunnel/releases)

<div dir="rtl">

با حساب گیت‌هاب وارد شوید. از آخرین اجرای موفق مربوط به نسخهٔ موردنظر، در بخش **Artifacts** روی **midos-linux** بزنید. فایل `midos-linux.zip` را به هر دو سرور منتقل کنید. روی هر سرور لینوکسی با دسترسی root، در یک پوشهٔ خالی حاوی فایل ZIP و با ابزار `unzip` اجرا کنید.

</div>

Sign in to GitHub and download **midos-linux** under **Artifacts** from a successful run for your chosen revision. Copy the ZIP to both Linux servers. Run as root in a fresh directory containing only the ZIP, with `unzip` installed.

```bash
unzip midos-linux.zip -d midos-linux && cd midos-linux && bash ./setup.sh
```

`setup.sh` verifies SHA-256 checksums and uses the bundled binaries. System packages may still require internet access. This works before a public release is available.

این روش پیش از انتشار عمومی هم کار می‌کند. نصب‌کننده ابتدا صحت فایل‌ها را بررسی می‌کند و باینری را از همان بسته می‌خواند. ممکن است برای نصب وابستگی‌های سیستم به اینترنت نیاز باشد.

---

<a id="english"></a>

## English

### Highlights

| | |
|---|---|
| 🧭 **Web panel** | English and Persian (switch any time; English by default), includes a bundle installer. Random port and secret path, captcha login, self-signed TLS or a free Let's Encrypt certificate from Settings. |
| 🔁 **Three tunnel types** | **Direct** (the Iran server dials out), **reverse** (the abroad server dials in — no open port needed abroad) and **kernel** tunnels (ESP / ESP over UDP / MOI / FOU / full IPsec) with up to 32 abroad servers per Iran hub. |
| 🛰️ **10 transports** | TLS with a real browser fingerprint, WebSocket and gRPC (CDN friendly), plain TCP, Stealth (random bytes on the wire), KCP + FEC and QUIC over UDP, DNS-shaped UDP, ICMP (ping only) and SSH. **Camouflage:** whoever connects without the tunnel's key is handed, before any handshake, to a real site and sees its genuine certificate; plus random padding, a split TLS hello, renewed connections and a one-click **Maximum stealth**. |
| ⚡ **Built for bad links** | Several parallel carriers per tunnel, fallback endpoints, speed presets, UDP forwarding and PROXY protocol v2 so services see the user's real IP. A user connection that stops reading is closed after two minutes, so it cannot freeze the carrier for everyone else, and multiplexer version 2 gives every user its own flow control. |
| 🖥️ **Mother server & fleet** | Add Iran and abroad servers by IP and root password (used once). Each one is updated, gets every prerequisite, the tunnel binary and a benchmark automatically, then shows live CPU / RAM / disk / network on its card. Works over routes that cut SSH after a few seconds: every step runs on the server in the background and is followed with short connections, and large files are downloaded by the server instead of pushed. When a provider changes a server's IP, **Change IP** checks it is the same server at the new address and rebuilds all of its tunnels. |
| 🗺️ **3D network designer** | Draw servers and cables (one-to-one or one-to-many) and apply them; the tunnels are built on both ends for you. A **multi-location** tunnel (one Iran server to several abroad servers, each location with its own ports and a port map showing which Iran port goes to which server) can also be built straight from the new-tunnel form, and every built tunnel has an **Edit** button to change its ports, transport or type later. |
| 📊 **Operations** | Traffic for every tunnel (kernel and server-to-server ones included) with usage limits, health checks with one-click repair, route test from any of your servers, per-country benchmark, audit log, Telegram alerts, watchdog webhook, backup / restore. |
| ⬆️ **Safe updates** | One-click update from GitHub releases with SHA-256 verification and rollback. |

### Screenshots

| Fleet (mother server) | 3D network designer |
|---|---|
| <img src="docs/screenshots/en/servers.png" alt="Servers"> | <img src="docs/screenshots/en/topology.png" alt="Network designer"> |
| **Tunnels** | **New tunnel** |
| <img src="docs/screenshots/en/tunnels.png" alt="Tunnels"> | <img src="docs/screenshots/en/new-tunnel.png" alt="New tunnel"> |
| **Per-country benchmark** | **Settings** |
| <img src="docs/screenshots/en/benchmark.png" alt="Benchmark"> | <img src="docs/screenshots/en/settings.png" alt="Settings"> |

<p align="center"><img src="docs/screenshots/en/mobile.png" alt="Mobile" width="260"></p>

<a id="requirements"></a>

### Requirements

- Linux with systemd: Ubuntu 20.04+ or Debian 11+ recommended (Rocky / Alma / CentOS work for the panel and the direct and reverse tunnels)
- amd64 or arm64, root access
- Access to system package repositories. The bundle includes Linux binaries for amd64 and arm64.

### Install, update, uninstall

Use the ZIP instructions above for a new installation or update. Keep both ends on the same build. The panel retains its existing address and credentials on update.

**After a public release is published**, run this command as root in a fresh directory to install or update from the [latest release](https://github.com/jenaze/midos-tunnel/releases/latest). Drafts and Actions artifacts do not populate this URL.

```bash
curl -fsSL https://github.com/jenaze/midos-tunnel/releases/latest/download/install.sh -o install.sh && bash ./install.sh
```

Preview removal from the extracted bundle directory. Uncomment the second line only if you intend to uninstall.

```bash
bash ./uninstall.sh --dry-run
# bash ./uninstall.sh
```

The installer installs the system packages, loads the `midos-tunnel` binary and checks its SHA-256, prepares the kernel-tunnel base (modules, BBR, forwarding) and starts the panel as the `midos-tunnel-panel` service. It opens the panel port in `ufw` / `firewalld` if one is active. It never flushes firewall tables and never touches x-ui, xray, SSH or other software.

`MIDOS_VERSION` and `MIDOS_MIRROR` only apply to online installs. Replace `vX.Y.Z` with a published tag.

| Variable | Effect |
|---|---|
| `MIDOS_VERSION=vX.Y.Z` | install a specific release instead of the latest |
| `MIDOS_MIRROR=https://…` | download the release files from a mirror |
| `MIDOS_PANEL_PORT=2053` | panel port on first install (random otherwise) |
| `MIDOS_NO_KERNEL=1` | skip the kernel-tunnel base |
| `MIDOS_RESET_PASSWORD=1` | on an update, also print a new panel password |

Example for a first installation from the extracted ZIP as root — `MIDOS_PANEL_PORT=2053 bash ./setup.sh`

Useful commands on the server:

```bash
midos-tunnel panel url       # show the panel address
midos-tunnel panel passwd    # set a new random password
systemctl status midos-tunnel-panel
Midos-tunnel.sh            # interactive kernel-tunnel menu
```

> If your provider has a cloud firewall, open the panel port there too.

### Quick start

1. **Install** on one server. It becomes the *mother server* that manages the others.
2. **Servers → Add server**: enter the IP and root password of each Iran or abroad server. The mother logs in once, installs its own SSH key and never stores the password; the server is then updated, prepared and benchmarked automatically.
3. **Network designer**: drag a cable between an Iran server and an abroad server, choose **direct**, **reverse** or **kernel**, then **Apply**.
4. Or build a single tunnel by hand from **Tunnels → New tunnel** on the Iran server; the panel prints the one command to run on the other side.

### Build an installable package

Open [Midos release](https://github.com/jenaze/midos-tunnel/actions/workflows/release.yml), choose **Run workflow**, select `main` and enter an unused version such as `3.0.1`. Leave **Create draft GitHub release** off for an artifact only. Enable it to prepare a draft. After **verify** and **package** succeed, download **midos-linux**. Artifacts expire. To make the release installer available, review and publish the draft under [Releases](https://github.com/jenaze/midos-tunnel/releases).

### Multi-IP bonding and benchmarks

In the tunnel editor or a direct software link, open **باندینگ چند IP · TCP**. Choose **Balance** to distribute TCP connections or experimental **Stripe** to split one TCP connection across paths. A slow or lost path can slow or interrupt a striped stream.

Use one transport endpoint and 2–8 unique Iran/abroad IPv4 pairs in the same order on both ends. Repeat an IP on the single-address side. The dialer binds the Iran IP in direct mode and the abroad IP in reverse mode. Assign the source IPs locally and allow the listener port on all destination addresses. Bonding uses Mux v2 and excludes ICMP and kernel tunnels.

In **مقایسهٔ واقعی تونل‌ها**, select the client tunnel with statistics enabled and start the comparison. Balance tests paths individually. Stripe adds a combined test. Check RTT, download and upload separately. Shared capacity can limit gains.

### Diagnosing latency under load

Update the panel and both endpoints before running the new protocol lab. Select the actual forwarding hosts, then try four streams with 64 MiB per direction. Compare idle RTT with upload and download P95. The lab divides the volume across streams on one carrier. Failed TCP connects, unanswered ICMP and UDP queue drops measure different events.

Select a cable in Network Design to see up to 60 recent samples. Carrier P95 describes a single snapshot. QUIC negotiates independent streams with updated peers and retains SMUX for older peers. KCP congestion control is opt-in. Leave MTU empty for defaults. Fleet stats port collision handling uses Python 3 on the node.

For a warm standby, set the primary RTT threshold in ms. Zero retains disconnect-only switching. For example, with 150 ms, three two-second samples above the threshold and a standby RTT at least 20% lower shift new streams. Recovery requires six good samples and a 30-second hold. Existing streams stay on their original path.

### Build from source

Requires Go 1.26+ and Node.js 20+.

```bash
git clone https://github.com/jenaze/midos-tunnel.git
cd midos-tunnel/core/web && npm ci && npm run build      # builds the panel into core/panelweb
cd .. && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o midos-tunnel .
go test ./...
```

### Repository layout

| Path | What it is |
|---|---|
| `core/` | the `midos-tunnel` tunnel engine and web panel (Go) |
| `core/web/` | panel front end (Vue 3 + Vite) |
| `install.sh` / `uninstall.sh` | one-line installer and surgical uninstaller |
| `Midos-tunnel.sh` | kernel-tunnel manager (also used by the panel) |
| `docs/` | logo and screenshots |

### Sponsor banner and license

The panel shows a small sponsor banner at the top; that is how this free project is funded. The code is source-available under the [LICENSE](LICENSE): you may use, modify and redistribute it, as long as the sponsor banner stays in place and visible in anything you redistribute or host for others.

### Contributors

- [@ppouria](https://github.com/ppouria) (Pouria): the stall guard that keeps one stuck user from freezing a relay tunnel's carrier, and multiplexer version 2 with per-user flow control (2.6.7)

Pull requests are welcome.

---

<a id="فارسی"></a>

<div dir="rtl">

## فارسی

### امکانات

| | |
|---|---|
| 🧭 **پنل تحت وب** | دو زبانهٔ انگلیسی و فارسی (پیش‌فرض انگلیسی؛ با یک دکمه عوض می‌شود) و نصب از بسته. پورت تصادفی و مسیر مخفی، ورود با کد امنیتی، گواهی self-signed یا گواهی رایگان Let's Encrypt از بخش تنظیمات. |
| 🔁 **سه نوع تانل** | **مستقیم** (سرور ایران به خارج وصل می‌شود)، **معکوس** (سرور خارج به ایران وصل می‌شود؛ روی خارج پورت باز لازم نیست) و **کرنلی** (ESP، ESP روی UDP، MOI، FOU، IPsec کامل) با حداکثر ۳۲ سرور خارج برای هر سرور ایران. |
| 🛰️ **۱۰ ترنسپورت** | TLS با اثرانگشت واقعی مرورگر، WebSocket و gRPC (سازگار با CDN)، TCP ساده، Stealth (روی سیم فقط بایت تصادفی)، KCP+FEC و QUIC روی UDP، UDP شبیه DNS، ICMP (جایی که فقط ping باز است) و SSH. **استتار:** هر کس بدون کلید تانل وصل شود، پیش از هر دست‌دهی به یک سایت واقعی سپرده می‌شود و گواهی اصلی آن را می‌بیند؛ همراه با پرکردن تصادفی ترافیک، شکستن ClientHello، نو کردن اتصال‌ها و دکمهٔ یک‌کلیکی **حداکثر امنیت**. |
| ⚡ **مناسب مسیرهای ضعیف** | چند حامل موازی برای هر تانل، مسیرهای پشتیبان، پریست سرعت، انتقال UDP و پروتکل PROXY v2 تا سرویس‌ها IP واقعی کاربر را ببینند. اتصال کاربری که دیگر داده نمی‌خواند بعد از دو دقیقه بسته می‌شود تا حامل را برای بقیه از کار نیندازد، و نسخهٔ ۲ مالتی‌پلکسر به هر کاربر کنترل جریان جدا می‌دهد. |
| 🖥️ **سرور مادر و ناوگان** | سرورهای ایران و خارج را با IP و رمز root (فقط یک بار) اضافه کنید. هر سرور خودکار به‌روز می‌شود، همهٔ پیش‌نیازها و باینری تانل رویش نصب و بنچمارک می‌شود و منابع زنده‌اش (CPU، RAM، دیسک، شبکه) روی کارتش دیده می‌شود. روی مسیرهایی که SSH را بعد از چند ثانیه قطع می‌کنند هم کار می‌کند: هر مرحله در پس‌زمینهٔ سرور اجرا و با اتصال‌های کوتاه دنبال می‌شود و فایل‌های بزرگ را خود سرور دانلود می‌کند. وقتی شرکت ارائه‌دهنده IP سروری را عوض کرد، **تغییر IP** بررسی می‌کند همان سرور روی آدرس تازه است و همهٔ تانل‌هایش را دوباره می‌سازد. |
| 🗺️ **طراحی شبکهٔ سه‌بعدی** | سرورها و کابل‌ها را بکشید (دو به دو یا یک به چند) و اعمال کنید؛ تانل روی هر دو طرف ساخته می‌شود. تانل **چند لوکیشن** (یک سرور ایران به چند سرور خارج، هر لوکیشن با پورت‌های خودش و نقشهٔ پورتی که نشان می‌دهد هر پورت ایران به کدام سرور می‌رود) را می‌توانید مستقیم از فرم تانل جدید هم بسازید و هر تانل ساخته‌شده دکمهٔ **ویرایش** دارد تا بعداً پورت، ترنسپورت یا نوعش را عوض کنید. |
| 📊 **مدیریت و پایش** | ترافیک همهٔ تانل‌ها (از جمله کرنلی و بین سرورها) و سقف مصرف، بررسی سلامت با تعمیر یک‌کلیکی، تست مسیر از هر کدام از سرورها، بنچمارک کشوربه‌کشور، گزارش ممیزی، هشدار تلگرام، وبهوک واچ‌داگ، پشتیبان‌گیری و بازیابی. |
| ⬆️ **به‌روزرسانی امن** | به‌روزرسانی یک‌کلیکی از ریلیزهای گیت‌هاب با بررسی SHA-256 و امکان بازگشت به نسخهٔ قبل. |

### تصاویر

| ناوگان (سرور مادر) | طراحی شبکهٔ سه‌بعدی |
|---|---|
| <img src="docs/screenshots/fa/servers.png" alt="سرورها"> | <img src="docs/screenshots/fa/topology.png" alt="طراحی شبکه"> |
| **تانل‌ها** | **تانل جدید** |
| <img src="docs/screenshots/fa/tunnels.png" alt="تانل‌ها"> | <img src="docs/screenshots/fa/new-tunnel.png" alt="تانل جدید"> |
| **بنچمارک کشوربه‌کشور** | **تنظیمات** |
| <img src="docs/screenshots/fa/benchmark.png" alt="بنچمارک"> | <img src="docs/screenshots/fa/settings.png" alt="تنظیمات"> |

<p align="center"><img src="docs/screenshots/fa/dashboard.png" alt="داشبورد" width="640"> <img src="docs/screenshots/fa/mobile.png" alt="موبایل" width="200"></p>

### نصب، به‌روزرسانی و حذف

برای نصب یا به‌روزرسانی، مراحل ابتدای صفحه را روی هر دو سرور با یک نسخه انجام دهید. هنگام به‌روزرسانی، آدرس و اطلاعات ورود پنل حفظ می‌شوند.

**پس از انتشار عمومی** می‌توانید دستور زیر را با کاربر root در پوشه‌ای خالی اجرا کنید. این دستور فایل نصب [آخرین انتشار عمومی](https://github.com/jenaze/midos-tunnel/releases/latest) را می‌گیرد. پیش‌نویس و بستهٔ Actions در این آدرس در دسترس نیستند.

```bash
curl -fsSL https://github.com/jenaze/midos-tunnel/releases/latest/download/install.sh -o install.sh && bash ./install.sh
```

برای پیش‌نمایش حذف، دستور اول را در پوشهٔ استخراج‌شدهٔ بسته اجرا کنید. فقط برای حذف واقعی، علامت `#` ابتدای دستور دوم را بردارید.

```bash
bash ./uninstall.sh --dry-run
# bash ./uninstall.sh
```

نصب‌کننده بسته‌های سیستمی را نصب می‌کند، باینری `midos-tunnel` را از بسته یا ریلیز دریافت و SHA-256 آن را بررسی می‌کند، پایهٔ تانل کرنلی (ماژول‌ها، BBR، forwarding) را آماده می‌کند و پنل را به‌صورت سرویس `midos-tunnel-panel` راه می‌اندازد. اگر `ufw` یا `firewalld` فعال باشد، پورت پنل را باز می‌کند. هرگز جدول‌های فایروال را پاک نمی‌کند و به x-ui، xray، SSH یا نرم‌افزارهای دیگر دست نمی‌زند. در پایان آدرس پنل، نام کاربری و رمز را نشان می‌دهد.

متغیرهای `MIDOS_VERSION` و `MIDOS_MIRROR` فقط برای نصب آنلاین هستند. به جای `vX.Y.Z` برچسب یک نسخهٔ منتشرشده را وارد کنید.

| متغیر | کاربرد |
|---|---|
| `MIDOS_VERSION=vX.Y.Z` | نصب یک نسخهٔ مشخص به‌جای آخرین نسخه |
| `MIDOS_MIRROR=https://…` | دانلود فایل‌های ریلیز از یک میرور |
| `MIDOS_PANEL_PORT=2053` | پورت پنل در نصب اول (در غیر این صورت تصادفی) |
| `MIDOS_NO_KERNEL=1` | آماده نکردن پایهٔ تانل کرنلی |
| `MIDOS_RESET_PASSWORD=1` | هنگام به‌روزرسانی، رمز جدید پنل هم ساخته و نمایش داده شود |

دستورهای کاربردی روی سرور:

```bash
midos-tunnel panel url       # نمایش آدرس پنل
midos-tunnel panel passwd    # ساخت رمز جدید
systemctl status midos-tunnel-panel
Midos-tunnel.sh            # منوی تانل کرنلی
```

> اگر سرویس‌دهنده‌تان فایروال ابری دارد، پورت پنل را آن‌جا هم باز کنید.

### شروع سریع

1. پنل را روی یک سرور **نصب** کنید؛ این سرور «سرور مادر» می‌شود و بقیه را مدیریت می‌کند.
2. **سرورها ← افزودن سرور**: IP و رمز root هر سرور ایران یا خارج را بدهید. سرور مادر فقط یک بار وارد می‌شود، کلید SSH خودش را نصب می‌کند و رمز را ذخیره نمی‌کند؛ بعد سرور خودکار به‌روز، آماده و بنچمارک می‌شود.
3. **طراحی شبکه**: بین یک سرور ایران و یک سرور خارج کابل بکشید، نوع **مستقیم**، **معکوس** یا **کرنلی** را انتخاب و **اعمال** کنید.
4. یا یک تانل را دستی از **تانل‌ها ← تانل جدید** روی سرور ایران بسازید؛ پنل یک دستور برای اجرا روی طرف مقابل می‌دهد.

### ساخت بستهٔ نصب و انتشار

۱. در [Midos release](https://github.com/jenaze/midos-tunnel/actions/workflows/release.yml) روی **Run workflow** بزنید و شاخهٔ `main` را انتخاب کنید.

۲. شمارهٔ نسخه‌ای استفاده‌نشده مانند `3.0.1` وارد کنید. برای ساخت بسته فقط، گزینهٔ **Create draft GitHub release** را خاموش بگذارید. برای ساخت پیش‌نویس انتشار، آن را فعال کنید.

۳. پس از موفقیت **verify** و **package**، بستهٔ **midos-linux** را از **Artifacts** دریافت کنید. بسته‌ها تاریخ انقضا دارند. برای فعال شدن نصب از آخرین ریلیز، پیش‌نویس را در [Releases](https://github.com/jenaze/midos-tunnel/releases) بررسی و منتشر کنید.

### باندینگ چند IP و مقایسهٔ مسیرها

در فرم تونل یا تنظیمات لینک نرم‌افزاری مستقیم، بخش **باندینگ چند IP · TCP** را باز کنید.

- **Balance** مسیر اتصال TCP جدید را با توجه به بار و کیفیت حامل انتخاب می‌کند. برای تست چنداتصالی از این حالت شروع کنید.
- **Stripe** داده‌های یک اتصال TCP را میان مسیرها تقسیم می‌کند. این حالت آزمایشی است و کندی یا قطع یک مسیر ممکن است جریان جاری را کند یا قطع کند.

یک مقصد با پورت حامل تعیین کنید و ۲ تا ۸ جفت IPv4 یکتا را با ترتیب و حالت یکسان در دو سمت وارد کنید. اگر فقط یک سمت چند IP دارد، آدرس سمت دیگر را در ردیف‌ها تکرار کنید. اگر هر دو سمت چند IP دارند، می‌توانید از دکمهٔ **ساخت همهٔ ترکیب‌ها** استفاده کنید.

در حالت مستقیم، IP مبدأ روی سرور ایران و در حالت معکوس روی سرور خارج تنظیم می‌شود. آدرس‌های مبدأ باید روی سرور موجود باشند و پورت شنونده روی همهٔ آدرس‌های مقصد در دسترس باشد. باندینگ از Mux v2 استفاده می‌کند و شامل ICMP و تونل‌های کرنلی نمی‌شود.

در بخش **مقایسهٔ واقعی تونل‌ها**، تونل کلاینت با آمار فعال را انتخاب کنید و **شروع مقایسه** را بزنید. در Balance هر مسیر جداگانه سنجیده می‌شود. در Stripe یک آزمون تجمیعی هم اجرا می‌شود. گزارش پینگ، دانلود و آپلود را مقایسه کنید. اگر مسیرها ظرفیت مشترک داشته باشند، افزودن IP لزوماً سرعت را بیشتر نمی‌کند.

### بررسی پینگ زیر بار

پنل و هر دو سرور را به‌روز کنید. در تست مسیر، دو سرور واقعی را انتخاب کنید و ابتدا چهار جریان با حجم ۶۴ مگابایت دودویی در هر جهت را امتحان کنید. حجم بین جریان‌های یک حامل تقسیم می‌شود. پینگ عادی را با صدک ۹۵ هنگام آپلود و دانلود مقایسه کنید. شکست اتصال TCP، بی‌پاسخ ماندن ICMP و حذف از صف UDP سه رویداد متفاوت‌اند.

با انتخاب کابل در طراحی شبکه، تا ۶۰ نمونهٔ اخیر را می‌بینید. صدک ۹۵ حامل‌ها مربوط به یک لحظه است. QUIC بین دو نسخهٔ جدید جریان‌های مستقل باز می‌کند و برای همتای قدیمی از SMUX استفاده می‌کند. کنترل ازدحام KCP اختیاری است. برای MTU پیش‌فرض کادر را خالی بگذارید. رفع تداخل پورت آمار روی سرور مدیریت‌شده به پایتون ۳ نیاز دارد.

در فالبک، صفر یعنی جابه‌جایی فقط هنگام قطع. مثلاً اگر آستانه ۱۵۰ میلی‌ثانیه باشد، پس از سه نمونهٔ متوالی با فاصلهٔ دو ثانیه بالاتر از آستانه، در صورتی که پینگ پشتیبان دست‌کم ۲۰٪ کمتر باشد، اتصال‌های جدید به پشتیبان می‌روند. بازگشت به مسیر اصلی به شش نمونهٔ مناسب و حداقل ۳۰ ثانیه زمان نیاز دارد. اتصال‌های قبلی روی مسیر خود باقی می‌مانند.

### ساخت از سورس

به Go نسخهٔ ۱.۲۶ به بالا و Node.js نسخهٔ ۲۰ به بالا نیاز است:

```bash
git clone https://github.com/jenaze/midos-tunnel.git
cd midos-tunnel/core/web && npm ci && npm run build
cd .. && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w" -o midos-tunnel .
```

### بنر حامی و لایسنس

در بالای پنل یک بنر کوچک حامی نمایش داده می‌شود؛ هزینهٔ این پروژهٔ رایگان از همین راه تأمین می‌شود. سورس طبق [LICENSE](LICENSE) در دسترس است: استفاده، تغییر و بازنشر آزاد است، به این شرط که بنر حامی در هر نسخه‌ای که منتشر می‌کنید یا برای دیگران روی سرور اجرا می‌کنید، سر جایش و قابل‌مشاهده بماند.

### مشارکت‌کنندگان

- [@ppouria](https://github.com/ppouria) (پوریا): محافظ گیر کردن جریان که نمی‌گذارد یک کاربر گیرکرده حامل یک تانل رله را از کار بیندازد، و نسخهٔ ۲ مالتی‌پلکسر با کنترل جریان جدا برای هر کاربر (۲.۶.۷)

درخواست‌های ادغام (Pull Request) با خوشحالی پذیرفته می‌شوند.

</div>
