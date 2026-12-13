#!/bin/bash
# Obhut yedeği (DD-306). Repo kökünde çift tıklanır; SSH ile sunucudaki `obhut yedek` / `obhut geri-yukle`'yi
# çalıştırır. Yedek şifrelidir (parolayı sunucu sorar); Mac'te yalnız kurulum/yedek/ altına iner ve SHA-256'sı
# sunucununkiyle karşılaştırılır. kurulum/kurulum.env'den yalnız SSH_HOST okunur. Büyük dosya (Git verisi) SSH
# üzerinden akar: sunucuda root olarak ya da parolasız sudo ile bağlanılmalıdır. Taşımada yedek doğrudan eski
# sunucudan yeni sunucuya da kopyalanabilir (scp), sonra yeni sunucuda: sudo obhut geri-yukle DOSYA.
# Finder bu dosyayı macOS /bin/bash 3.2 ile çalıştırır.
# Uzak komutlar burada kurulup sunucuda açılır (SC2016, SC2029); yedek adları kendi biçimimizdedir (SC2012).
# shellcheck disable=SC2016,SC2029,SC2012
set -Eeuo pipefail

ROOT="$(cd -- "$(dirname -- "$0")" && pwd)"
INPUT_FILE="$ROOT/kurulum/kurulum.env"
DEFAULTS_FILE="$ROOT/Data/config/defaults.env"
LOCAL_DIR="$ROOT/kurulum/yedek"
SSH_OPTS=(-o ConnectTimeout=20 -o ServerAliveInterval=15 -o ServerAliveCountMax=3)

pause_exit() {
    echo
    read -r -p "Pencereyi kapatmak için Enter..." || true
    exit "${1:-0}"
}

fail() {
    printf 'HATA: %s\n' "$*" >&2
    pause_exit 1
}

default_of() {
    awk -F= -v k="$1" '$1 == k {v = substr($0, length(k) + 2); gsub(/^"|"$/, "", v); print v; exit}' "$DEFAULTS_FILE"
}

[[ -f "$DEFAULTS_FILE" ]] || fail "Data/ bulunamadı; betiği repo kökünden çalıştırın."
[[ -f "$INPUT_FILE" ]] || fail "girdi dosyası yok: $INPUT_FILE"
HOST="$(awk 'index($0, "SSH_HOST=") == 1 {print substr($0, 10); exit}' "$INPUT_FILE")"
[[ "$HOST" =~ ^[A-Za-z0-9._@-]+$ ]] || fail "kurulum.env içinde SSH_HOST boş ya da geçersiz"
SBIN_DIR="$(default_of SBIN_DIR)"
YEDEK_DIR="$(default_of YEDEK_DIR)"
[[ "$SBIN_DIR" =~ ^/[A-Za-z0-9/._-]+$ && "$YEDEK_DIR" =~ ^/[A-Za-z0-9/._-]+$ ]] ||
    fail "defaults.env içinde SBIN_DIR ya da YEDEK_DIR okunamadı"
OBHUT="$(printf '%q' "$SBIN_DIR/obhut")"

# Sunucuda root değilse: etkileşimli komutlarda sudo parola sorabilir, dosya akışında parolasız sudo gerekir.
as_root() { printf 'if [ "$(id -u)" -eq 0 ]; then %s; else sudo %s %s; fi' "$2" "$1" "$2"; }

take_backup() {
    local log remote rc=0 path digest name local_file got
    log="$(mktemp)"
    remote="$(as_root "" "$OBHUT yedek")"
    ssh -tt "${SSH_OPTS[@]}" "$HOST" "$remote" | tee "$log" || rc=$?
    path="$(tr -d '\r' <"$log" | awk 'index($0, "Yedek: ") == 1 {print $2; exit}')"
    digest="$(tr -d '\r' <"$log" | awk 'index($0, "SHA-256: ") == 1 {print $2; exit}')"
    rm -f "$log"
    [[ "$rc" -eq 0 && "$path" =~ ^/[A-Za-z0-9/._-]+$ && "$digest" =~ ^[0-9a-f]{64}$ ]] ||
        fail "yedek alınamadı (yukarıdaki satırlara bakın)"
    name="${path##*/}"
    mkdir -p "$LOCAL_DIR"
    chmod 700 "$LOCAL_DIR"
    local_file="$LOCAL_DIR/$name"
    echo "İndiriliyor: $name"
    (umask 077; ssh "${SSH_OPTS[@]}" "$HOST" "$(as_root -n "cat -- $(printf '%q' "$path")")" >"$local_file.part") ||
        { rm -f "$local_file.part"; fail "indirilemedi (sunucuda root ya da parolasız sudo gerekir)"; }
    got="$(shasum -a 256 "$local_file.part" | awk '{print $1}')"
    [[ "$got" == "$digest" ]] || { rm -f "$local_file.part"; fail "indirilen dosyanın SHA-256'sı sunucununkiyle aynı değil"; }
    mv -f "$local_file.part" "$local_file"
    echo "Tamam: $local_file (SHA-256 sunucununkiyle aynı)"
}

restore_backup() {
    local file name target remote rc=0
    echo "Mac'teki yedekler:"
    ls -1t "$LOCAL_DIR"/obhut-yedek-*.tar.zst.gpg 2>/dev/null | sed 's|.*/|  |' || true
    read -r -p "Yüklenecek dosyanın adı (boş: en yenisi): " name || true
    if [[ -z "${name:-}" ]]; then
        file="$(ls -1t "$LOCAL_DIR"/obhut-yedek-*.tar.zst.gpg 2>/dev/null | head -n 1 || true)"
    else
        file="$LOCAL_DIR/${name##*/}"
    fi
    [[ -n "$file" && -f "$file" ]] || fail "yedek dosyası bulunamadı"
    name="${file##*/}"
    [[ "$name" =~ ^[A-Za-z0-9._-]+$ ]] || fail "dosya adı geçersiz: $name"
    target="$YEDEK_DIR/$name"
    echo "Sunucuya yükleniyor: $name"
    ssh "${SSH_OPTS[@]}" "$HOST" "$(as_root -n "sh -c 'umask 077; mkdir -p $YEDEK_DIR && cat > $target'")" <"$file" ||
        fail "yüklenemedi (sunucuda root ya da parolasız sudo gerekir)"
    remote="$(as_root "" "$OBHUT geri-yukle $(printf '%q' "$target")")"
    ssh -t "${SSH_OPTS[@]}" "$HOST" "$remote" || rc=$?
    [[ "$rc" -eq 0 ]] && echo "Tamam: yedek yüklendi." || echo "Geri yükleme tamamlanmadı (yukarıdaki satırlara bakın)."
    return "$rc"
}

printf '\n--- %s · yedek ---\n' "$HOST"
echo "1) Yedek al ve Mac'e indir"
echo "2) Mac'teki bir yedeği bu sunucuya yükle (yalnız temiz kurulum)"
echo "3) Çık"
read -r -p "Seçim [1]: " choice || true
case "${choice:-1}" in
    1) take_backup ;;
    2) restore_backup || pause_exit 1 ;;
    *) exit 0 ;;
esac
pause_exit 0
