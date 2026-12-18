# Reality Tunnel 1.0 | ریلیتی تانل

Standalone Linux terminal manager. Uses the pinned TLS 1.3 over TCP design from RevLink 2.5. No Xray REALITY, browser service or other selectable transport. Install this build on both sides. Use fresh private RT1 codes and protect them like passwords.

## نصب روی هر دو سرور
فایل را در یک مسیر تازه باز کن. برای پیش‌نمایش منوی ترمینال بدون نصب، دستور اول را بزن. برای نصب روی لینوکس با systemd دستور دوم را با دسترسی روت اجرا کن.

```bash
bash install-local.sh preview
sha256sum -c SHA256SUMS && bash install-local.sh
```

برای اجرای مجدد منو از دستور زیر استفاده کن.

```bash
/opt/reality-tunnel/reality-tunnel menu
```

## راه‌اندازی
- ریورس را از ایران شروع کن. به ترتیب ۱، ۱، ۱ را بزن و کد را در خارج با گزینه‌های ۱، ۱، ۲ وارد کن.
- دایرکت را از خارج شروع کن. به ترتیب ۱، ۲، ۱ را بزن و کد را در ایران با گزینه‌های ۱، ۲، ۲ وارد کن.
- پورت‌های مشتری را مثل 6001,6002,443 وارد کن. در ریورس برای نگاشت متفاوت از 16009:6009 استفاده کن. سرویس خارج باید روی آدرس محلی خود در دسترس باشد. پورت‌های مشتری روی همه آدرس‌های IPv4 ایران گوش می‌دهند. برای پنل مدیریتی دسترسی را در فایروال به منابع مجاز محدود کن.
- پورت ارتباطی پنج رقمی به صورت تصادفی انتخاب می‌شود. در فایروال سمت تولیدکننده کد فقط به آی‌پی همتا اجازه اتصال TCP بده. نصب‌کننده فایروال و سرویس‌های قدیمی را تغییر نمی‌دهد.
- SNI پیش‌فرض www.digikala.com است. می‌توانی نام دیگری وارد کنی یا با وارد کردن - آن را غیرفعال کنی. ارتباط مستقیماً بین دو سرور برقرار می‌شود.
- گزینه ۲ کد خصوصی را در سمت سازنده دوباره نشان می‌دهد. گزینه ۳ وضعیت، ۴ تست سرعت، ۵ حذف مورد انتخابی با تأیید، ۶ مصرف منابع، ۷ خروج و ۸ نتایج را نشان می‌دهد.
- اولین تست خودکار روی ایران حداکثر ۳۲ مگابایت دودویی داده در هر تلاش دارد و در صورت شکست تا سه تلاش انجام می‌دهد. تست دستی روی ایران از همان تانل از طریق سوکت محلی استفاده می‌کند و پهنای باند را با مشتری‌ها شریک می‌شود. آزمون کوتاه تا ۳۲ و معمولی تا ۲۵۶ مگابایت دودویی و طولانی تا ۲ گیگابایت دودویی داده به علاوه سربار مصرف می‌کند.

## Operations
The state directory is /etc/reality-tunnel. Only reality-tunnel-* units belong to this manager. Keep existing services on separate listening ports. New links request per-socket BBR when supported. No system-wide tuning. CPU is the process lifetime average and RSS shows resident memory. Adaptive copy buffers start at 4 KiB and grow to 32 KiB with a 16 MiB per-process budget for active large copy buffers only. No fixed RSS guarantee. NO_COLOR=1 disables colors, RT_PLAIN=1 disables screen clearing and color.

## Build
Use Go 1.27.5 in src. Run go test ./... and go build -trimpath -ldflags="-s -w" . for your platform. Recompute file hashes in the installer and manifest for any rebuild.
