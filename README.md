# Reality Tunnel 1.1.2 | ریلیتی تانل

مدیریت تانل TCP با TLS 1.3 و بررسی اثر انگشت گواهی بر پایه RevLink 2.5. این برنامه پروتکل Xray REALITY را اجرا نمی‌کند.

## نصب روی هر دو سرور
برای لینوکس با systemd و دسترسی root. معماری پردازنده به صورت خودکار تشخیص داده می‌شود. نصب‌کننده فقط باینری معماری دستگاه را می‌گیرد و SHA256 را پیش از جایگزینی بررسی می‌کند.

```bash
bash <(curl -fsSL https://raw.githubusercontent.com/Cafe33/Reality-Tunnel/main/install.sh)
```

برای نصب محلی در پوشه استخراج‌شده از ZIP

```bash
sha256sum -c SHA256SUMS && bash install-local.sh
```

برای باز کردن داشبورد پس از نصب

```bash
/opt/reality-tunnel/reality-tunnel menu
```

## نمایش نتایج
در جدول مقایسه، ۱ دایرکت و ۲ ریورس است. D جزئیات و ۰ بازگشت است. رنگ سبز پیشنهاد برنامه است.

## ساخت
1. خارج را با عدد ۲ انتخاب کن و IPv4 عمومی ایران را بدون پورت وارد کن. این آدرس باید با آی‌پی خروجی ایران یکسان باشد. کد خصوصی RT11 برای یک اتصال و ۳۰ دقیقه معتبر است. فقط به مدیر مورد اعتماد ایران بده چون اجازه انتخاب پورت‌های محلی خارج را دارد. برای هر تانل کد جدید بساز.
2. روی ایران عدد ۱ را بزن و کد را وارد کن. نام SNI را دستی وارد کن یا با Enter زمان DNS و TCP و TLS پنج سایت را مقایسه کن. علامت - آن را غیرفعال می‌کند. این زمان معیار سرعت تانل نیست و داده مشتری از سایت انتخابی عبور نمی‌کند.
3. برنامه سرعت دریافت، ارسال و RTT هر دو مسیر را با حداکثر ۵۱۲ MiB داده به علاوه سربار می‌سنجد. ۱ برای دایرکت و ۲ برای ریورس است.
4. پورت‌های مشتری را مانند 443,6009 وارد کن. این پورت‌ها روی همه آدرس‌های IPv4 ایران عمومی می‌شوند. فقط سرویس‌های مجاز را منتشر کن. سرویس موردنظر روی همان پورت در 127.0.0.1 خارج باید برای مشتری قابل دسترسی باشد. ساخت تانل به فعال بودن سرویس مقصد وابسته نیست.
5. نصب‌کننده فایروال را تغییر نمی‌دهد. برای ساخت، ابتدا ایران به Pair خارج وصل می‌شود. در صورت شکست اتصال TCP، خارج به همان شماره پورت Pair روی ایران وصل می‌شود. هر دو سمت باید نسخهٔ جدید داشته باشند و کد جدید بسازند. تلاش برگشتی بعد از ثبت یا انقضای کد متوقف می‌شود. ویرایش بعدی از ایران به دسترسی مستقیم به Pair خارج نیاز دارد. برای تست هر دو مسیر، پورت Link دو طرف را برای همتا باز کن. پورت Link در دایرکت روی خارج و در ریورس روی ایران باید از سمت همتا قابل دسترسی باشد. دسترسی این دو پورت را به آی‌پی همتا محدود کن. پشت NAT آدرس عمومی خارج را با متغیر RT_PUBLIC_IP تعیین کن و پورت‌ها را منتقل کن.

## داشبورد
۱ ساخت، ۲ ویرایش پورت‌ها و SNI از ایران برای RT11، ۳ وضعیت و منابع، ۴ حذف یک تانل، ۵ حذف کامل روی همان دستگاه و ۶ خروج. ویرایش اتصال‌های همان تانل را قطع می‌کند. برای حذف دوطرفه روی هر دو سرور جداگانه اقدام کن. آرشیو دانلودشده و فایل‌های استخراج‌شده پاک نمی‌شوند. نصب روی نسخه قدیمی سرویس‌های در حال اجرا را خودکار ریستارت نمی‌کند.

## Publishing
Upload the extracted files at the root of the public Cafe33/Reality-Tunnel repository on main. Keep the binary names unchanged. Do not upload private codes or /etc/reality-tunnel. Verify the archive before installation.

## Operations
The state directory is /etc/reality-tunnel. Only reality-tunnel-* units belong to this manager. Keep existing services on separate listening ports. New links request per-socket BBR when supported. No system-wide tuning. CPU is the process lifetime average and RSS shows resident memory. Adaptive copy buffers start at 4 KiB and grow to 32 KiB with a 16 MiB per-process budget for active large copy buffers only. No fixed RSS guarantee. NO_COLOR=1 disables colors, RT_PLAIN=1 disables screen clearing and color.

## Build
Use Go 1.27.5 in src. Run go test ./... and go build -trimpath -ldflags="-s -w" . for your platform. Recompute file hashes in the installer and manifest for any rebuild.
