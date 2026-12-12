// The Git server's state in words (systemd's ActiveState): Git and Genel say the same thing.
import type { ServiceState } from "./indirme-durum";

export const GIT_STATES: Record<string, ServiceState> = {
  active: { text: "Çalışıyor", tone: "ok", line: "Gitea çalışıyor." },
  inactive: { text: "Durdu", tone: "neutral", line: "Gitea durduruldu; depolara ulaşılamıyor." },
  failed: { text: "Hata verdi", tone: "danger", line: "Gitea hata verip durdu. Yeniden başlatın; sürerse Sistem → Sağlık'a bakın." },
  activating: { text: "Başlıyor", tone: "accent", line: "Gitea başlıyor…" },
  deactivating: { text: "Duruyor", tone: "warning", line: "Gitea duruyor…" },
  reloading: { text: "Yenileniyor", tone: "accent", line: "Gitea yenileniyor…" },
};

export const GIT_UNKNOWN: ServiceState = { text: "Bilinmiyor", tone: "warning", line: "Git sunucusunun durumu okunamadı." };
