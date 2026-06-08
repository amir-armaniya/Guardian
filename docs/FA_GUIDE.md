# راهنمای فارسی Guardian

## مقدمه

Guardian یک پروکسی هوشمند مبتنی بر ریسک است که به عنوان یک لایه ایمنی بین عوامل هوش مصنوعی خودمختار و سیستم‌عامل عمل می‌کند. به جای محدود کردن دسترسی هوش مصنوعی، Guardian به صورت خودکار قبل از انجام عملیات خطرناک از فایل‌سیستم عکس‌برداری (Snapshot) می‌کند.

## پیش‌نیازها

- لینوکس با فایل‌سیستم Btrfs در پارتیشن روت
- دسترسی Root (سوپرویزر)
- Go نسخه ۱.۲۲ یا بالاتر

## نصب

### کامپایل از سورس

```bash
git clone https://github.com/your-org/guardian.git
cd guardian
go build -o guardian ./cmd/guardian
sudo cp guardian /usr/local/bin/
```

### بررسی نصب

```bash
guardian
```

خروجی مورد انتظار:
```
guardian [status|timeline|snapshot|restore|cleanup|proxy]
```

## دستورات

### guardian status
نمایش آخرین snapshot ذخیره شده.

```bash
guardian status
```

خروجی:
```
Latest Snapshot:
  ID:        20260602-143022-manual
  CreatedAt: 2026-06-02T14:30:22+03:30
  Reason:    manual
  Path:      /.guardian/snapshots/20260602-143022-manual
  ReadOnly:  true
```

### guardian timeline
نمایش لیست تمام snapshot‌ها به ترتیب زمانی.

```bash
guardian timeline
```

خروجی:
```
Snapshot Timeline:
- 2026-06-02T14:30:22+03:30 | 20260602-143022-manual | manual
- 2026-06-02T14:25:10+03:30 | 20260602-142510-auto-proxy | auto-proxy
```

### guardian snapshot [reason]
ایجاد یک snapshot دستی. دلیل اختیاری است.

```bash
# ایجاد snapshot با دلیل پیش‌فرض
guardian snapshot

# ایجاد snapshot با دلیل سفارشی
guardian snapshot "قبل از آپدیت پکیج‌ها"
```

### guardian restore <snapshot-id>
بازگرداندن سیستم به وضعیت یک snapshot مشخص. **نیاز به ریستارت دارد.**

```bash
# ابتدا لیست snapshot‌ها را ببینید
guardian timeline

# سپس snapshot مورد نظر را بازگردانید
guardian restore 20260602-143022-manual
```

خروجی:
```
Restore this snapshot?
Changes after this moment will be lost.
[Y/n]:
```

### guardian cleanup
حذف snapshot‌های قدیمی بر اساس تنظیمات retention (پیش‌فرض: ۷۲ ساعت).

```bash
guardian cleanup
```

### guardian proxy
راه‌اندازی پروکسی معکوس هوشمند. **نیاز به Root دارد.**

```bash
# راه‌اندازی با تنظیمات پیش‌فرض
sudo guardian proxy

# راه‌اندازی با آدرس و پورت سفارشی
sudo guardian proxy -listen 127.0.0.1:9090

# راه‌اندازی با تایم‌اوت سفارشی
sudo guardian proxy -timeout 60s
```

## معماری سیستم

```
درخواست عامل هوش مصنوعی
        |
  +-----v-----+
  |   پروکسی  |  ارزیابی ریسک + ارسال درخواست
  +-----+-----+
        |
  +-----v-----+
  |موتور ریسک |  تصمیم‌گیری: اجازه، مسدود، یا عکس‌برداری
  +-----+-----+
        |
  +-----v-----+
  |موتور Snapshot|  ایجاد عکس Btrfs فقط خواندنی
  +-----+-----+
        |
  +-----v-----+
  |  مقصد اصلی |  مقصد اصلی درخواست (API، سرویس، و غیره)
  +-----------+
```

## قوانین ریسک

Guardian شامل چهار قانون پیش‌فرض است:

### ۱. مسدود کردن file:// و unix://
درخواست‌هایی با scheme `file://` یا `unix://` کاملاً مسدود می‌شوند.

### ۲. مسدود کردن localhost
دسترسی به `localhost`، `127.0.0.1` و `::1` مسدود است.

### ۳. مسدود کردن شبکه‌های خصوصی
آدرس‌های IP خصوصی (RFC 1918) مانند `10.x.x.x`، `172.16.x.x`، `192.168.x.x` مسدود می‌شوند.

### ۴. عکس‌برداری در عملیات نوشتن
هر درخواستی غیر از GET و HEAD (مانند POST، PUT، DELETE، PATCH) باعث ایجاد snapshot می‌شود.

## ساختار پروژه

```
guardian/
├── cmd/guardian/main.go          # نقطه ورود CLI
├── internal/
│   ├── config/config.go          # تنظیمات پیکربندی
│   ├── logging/logging.go        # لاگ ساختاریافته
│   ├── proxy/proxy.go            # پروکسی معکوس HTTP
│   ├── risk/
│   │   ├── risk.go               # رابط ارزیابی ریسک
│   │   └── rules.go              # قوانین ریسک
│   ├── snapshot/
│   │   ├── snapshot.go           # رابط موتور Snapshot
│   │   └── btrfs.go              # پیاده‌سازی Btrfs
│   ├── store/store.go            # ذخیره‌سازی JSON
│   └── ui/ui.go                  # قالب‌بندی خروجی
├── docs/
│   └── FA_GUIDE.md               # همین راهنما
├── scripts/install.sh            # اسکریپت نصب
├── go.mod
├── LICENSE
├── README.md
└── VISION.md
```

## نکات امنیتی

- پروکسی به صورت پیش‌فرض فقط به `127.0.0.1:8080` متصل می‌شود (در معرض شبکه نیست)
- مسیر snapshot‌ها اعتبارسنجی می‌شوند تا از عبور مسیر (path traversal) جلوگیری شود
- فایل‌های store با مجوز ۰۶۰۰ (فقط خواندن/نوشتن مالک) ایجاد می‌شوند
- فایل‌های موقت با نام‌های یکتا ایجاد می‌شوند تا از حملات symlink جلوگیری شود

## مثال عملی

### سناریو: آپدیت ایمن با هوش مصنوعی

۱. عامل هوش مصنوعی درخواست نصب یک پکیج را ارسال می‌کند
۲. Guardian درخواست را ارزیابی می‌کند
۳. چون درخواست POST است، یک snapshot ایجاد می‌کند
۴. درخواست به مقصد اصلی ارسال می‌شود
۵. اگر نصب باعث مشکل شد، کاربر دستور زیر را اجرا می‌کند:

```bash
guardian timeline
guardian restore <snapshot-id>
sudo reboot
```

## عیب‌یابی

### خطا: "Guardian requires sudo/root"
برای دستورات proxy، restore و cleanup به دسترسی Root نیاز دارید.

### خطا: "path is not on btrfs"
Guardian فقط روی فایل‌سیستم Btrfs کار می‌کند. فایل‌سیستم روت خود را بررسی کنید.

### خطا: "root is not a btrfs subvolume"
پارتیشن روت باید یک Btrfs subvolume باشد، نه فقط یک پارتیشن Btrfs معمولی.
