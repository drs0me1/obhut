// The shape checks every read shares: a reply without the expected shape is an error, so a page never shows half
// a value as if it were whole. Paths and shapes come from sema.ts (generated from panel/master_api.py).
import { ApiError } from "./http";

export const isObject = (v: unknown): v is Record<string, unknown> => typeof v === "object" && v !== null && !Array.isArray(v);
export const isText = (v: unknown): v is string => typeof v === "string";
export const isNumber = (v: unknown): v is number => typeof v === "number" && Number.isFinite(v);

/** The reply as T when it passes `test`; otherwise an error, so a page never shows half a value as whole. */
export function shaped<T>(data: unknown, test: (v: Record<string, unknown>) => boolean): T {
  if (!isObject(data) || !test(data)) throw new ApiError(0, "Sunucunun yanıtı beklenen biçimde değil.");
  return data as T;
}
