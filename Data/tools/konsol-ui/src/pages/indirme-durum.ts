// The download service's state in words (systemd's ActiveState, or "bilinmiyor"): İndirme and Genel (DD-298) say
// the same thing.
import type { Tone } from "../components/ui/types";

export interface ServiceState {
  text: string;
  tone: Tone;
  line: string;
}

export const STATES: Record<string, ServiceState> = {
  active: { text: "Çalışıyor", tone: "ok", line: "qBittorrent çalışıyor." },
  inactive: { text: "Durdu", tone: "neutral", line: "qBittorrent durduruldu; indirmeler bekliyor." },
  failed: { text: "Hata verdi", tone: "danger", line: "qBittorrent hata verip durdu. Günlüğe bakıp yeniden başlatın." },
  activating: { text: "Başlıyor", tone: "accent", line: "qBittorrent başlıyor…" },
  deactivating: { text: "Duruyor", tone: "warning", line: "qBittorrent duruyor…" },
  reloading: { text: "Yenileniyor", tone: "accent", line: "qBittorrent yenileniyor…" },
};

export const UNKNOWN_STATE: ServiceState = { text: "Bilinmiyor", tone: "warning", line: "Servisin durumu okunamadı." };
