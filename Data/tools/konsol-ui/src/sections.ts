// The five sections of Konsol (generation 3, docs/nesil-3.md, DD-298, DD-302): Genel (the overview), Servisler (the
// download service and the Git server, in tabs), Dosyalar, Bağlantı (Tailscale, WireGuard, the local names and the
// tunnels) and Sistem; each section's tabs.
import type { IconName } from "./components/icons";

export type SectionId = "genel" | "servisler" | "dosyalar" | "baglanti" | "sistem";

export interface Section {
  id: SectionId;
  title: string;
  /** The label under the icon in the phone's bottom bar. */
  short: string;
  description: string;
  icon: IconName;
  /** Extra words the command palette matches. */
  keywords: string;
}

export const SECTIONS: readonly Section[] = [
  {
    id: "genel",
    title: "Genel",
    short: "Genel",
    description: "Sunucunun bir bakışta durumu: dikkat isteyenler, indirme, paylaşımlar, bağlantılar.",
    icon: "home",
    keywords: "genel bakış özet durum dikkat sorun kaynak işlemci bellek disk",
  },
  {
    id: "servisler",
    title: "Servisler",
    short: "Servisler",
    description: "İndirme ve Git: sunucuda çalışan iki servis.",
    icon: "apps",
    // İndirme is the section's own page in the palette (the first tab), so its words are the section's too.
    keywords: "servis indirme qbittorrent torrent indir port gitea git depo başlat durdur yeniden başlat imaj güncelle günlük",
  },
  {
    id: "dosyalar",
    title: "Dosyalar",
    short: "Dosyalar",
    description: "Sunucunun klasörleri ve paylaşımları.",
    icon: "folder",
    keywords: "klasör dosya depolama disk paylaşım çöp kutusu",
  },
  {
    id: "baglanti",
    title: "Bağlantı",
    short: "Bağlantı",
    description: "Tailscale, WireGuard, yerel adlar, genel ad ve tüneller.",
    icon: "shield",
    keywords: "vpn tailscale wireguard ağ cihaz peer qr profil anahtar dns yerel ad alan adı tünel transmitter",
  },
  {
    id: "sistem",
    title: "Sistem",
    short: "Sistem",
    description: "Obhut'un kendisi: sağlık, sürüm, sunucu ve yedek.",
    icon: "server",
    keywords: "sağlık onarım kaydı güncelleme sürüm sunucu yeniden başlat",
  },
];

export const sectionById = (id: unknown): Section =>
  SECTIONS.find((s) => s.id === id) ?? (SECTIONS[0] as Section);

/** Servisler' tabs (DD-302), in the address as ?sekme=; the palette lists each one. */
export const SERVISLER_TABS = [
  { id: "indirme", label: "İndirme", keywords: "qbittorrent torrent indir başlat durdur yeniden başlat port imaj güncelle günlük" },
  { id: "git", label: "Git", keywords: "gitea git depo repo kod versiyon kontrolü lfs paket başlat durdur yeniden başlat" },
] as const;

export type ServislerTab = (typeof SERVISLER_TABS)[number]["id"];

/** The address of a Servisler tab. */
export function servislerRoute(tab: ServislerTab = "indirme"): string {
  return tab === "indirme" ? "/servisler" : "/servisler?sekme=" + tab;
}

/** Bağlantı's tabs, in the address as ?sekme=; the palette lists each one. */
export const BAGLANTI_TABS = [
  { id: "tailscale", label: "Tailscale", keywords: "tailscale cihaz çıkış düğümü exit node tailnet adres" },
  { id: "wireguard", label: "WireGuard", keywords: "wireguard vpn ağ cihaz peer qr profil anahtar" },
  { id: "adlar", label: "Yerel adlar", keywords: "yerel ad dns dnsmasq kayıt yönlendirme üst dns yerel alan adı" },
  { id: "genel-ad", label: "Genel ad", keywords: "genel ad alan adı domain internet dns a kaydı tünel adresi wireguard uç nokta endpoint" },
  { id: "tuneller", label: "Tüneller", keywords: "tünel transmitter ajan makine port yönlendirme ssh uzak masaüstü kurulum" },
] as const;

export type BaglantiTab = (typeof BAGLANTI_TABS)[number]["id"];

/** The address of a Bağlantı tab. */
export function baglantiRoute(tab: BaglantiTab = "tailscale"): string {
  return tab === "tailscale" ? "/baglanti" : "/baglanti?sekme=" + tab;
}

/** Sistem's tabs (A7), in the address as ?sekme=; the palette lists each one. The theme is the top bar's and the
    palette's, not a tab's. */
export const SYSTEM_TABS = [
  { id: "saglik", label: "Sağlık", keywords: "sağlık denetim onarım denetle onar master-onar onarım kaydı" },
  { id: "guncellemeler", label: "Güncellemeler", keywords: "güncelleme sürüm yeni sürüm github yükselt" },
  { id: "sunucu", label: "Sunucu", keywords: "sunucu çekirdek işletim sistemi yeniden başlat reboot açık kalma" },
  { id: "yedek", label: "Yedek", keywords: "yedek yedekle yedek al geri yükle şifreli parola" },
] as const;

export type SystemTab = (typeof SYSTEM_TABS)[number]["id"];

/** The address of a Sistem tab. */
export function systemRoute(tab: SystemTab = "saglik"): string {
  return tab === "saglik" ? "/sistem" : "/sistem?sekme=" + tab;
}

/** Dosyalar's tabs (phase 4b), in the address as ?sekme=. */
export const FILES_TABS = [
  { id: "srv", label: "Sunucu klasörleri", keywords: "dosya klasör yükle indir yeni klasör ad taşı srv kullanıcı alanı düzenle rar çıkar" },
  { id: "cop", label: "Çöp kutusu", keywords: "çöp geri yükle kalıcı sil boşalt" },
  { id: "paylasimlar", label: "Paylaşımlar", keywords: "paylaşım webdav klasör paylaş infuse finder süre" },
  { id: "depolama", label: "Depolama", keywords: "depolama disk alan klasör kullanan" },
] as const;

export type FilesTab = (typeof FILES_TABS)[number]["id"];

/** The address of a Dosyalar tab, with extra query values (a folder: yol=). */
export function filesRoute(tab: FilesTab = "srv", extra: Record<string, string> = {}): string {
  const query = new URLSearchParams(tab === "srv" ? extra : { sekme: tab, ...extra }).toString();
  return "/dosyalar" + (query ? "?" + query : "");
}

/** Each section's tabs for the command palette (its first tab is the section itself). */
export const SECTION_TABS: Partial<Record<SectionId, readonly { id: string; label: string; keywords: string; to: string }[]>> = {
  servisler: SERVISLER_TABS.map((t) => ({ ...t, to: servislerRoute(t.id) })),
  dosyalar: FILES_TABS.map((t) => ({ ...t, to: filesRoute(t.id) })),
  baglanti: BAGLANTI_TABS.map((t) => ({ ...t, to: baglantiRoute(t.id) })),
  sistem: SYSTEM_TABS.map((t) => ({ ...t, to: systemRoute(t.id) })),
};
