// The pending settings change in words (rebuild phase 5): what waits for its confirmation, for the banner on every
// page and İşlemler. The server names the change's subject (BekleyenDegisiklik): the local domain or a WireGuard
// action; anything else is the local names.
import type { BekleyenDegisiklik, WireGuardEylemi } from "./api/sema";

const WIREGUARD: Record<WireGuardEylemi, (iface: string) => string> = {
  baslat: () => "WireGuard'ı aç",
  durdur: () => "WireGuard'ı kapat",
  "ag-ekle": () => "WireGuard ağı ekle",
  "ag-kaldir": (iface) => `${iface} ağını kaldır`,
  "ag-ac": (iface) => `${iface} ağını aç`,
  "ag-kapat": (iface) => `${iface} ağını kapat`,
  "yeniden-uret": (iface) => `${iface} anahtarını yeniden üret`,
};

/** "WireGuard'ı aç", "Yerel alan adı · ev → evim", … */
export function pendingTitle(change: BekleyenDegisiklik): string {
  if (change.domain) return `Yerel alan adı · ${change.domain.old} → ${change.domain.new}`;
  if (change.wireguard) return (WIREGUARD[change.wireguard.eylem] ?? (() => "WireGuard değişikliği"))(change.wireguard.iface ?? "WireGuard");
  return "Yerel adlar";
}
