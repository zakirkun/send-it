/**
 * Resilient shared HTTP client for Send-It web console (S6-13).
 * - Uses AbortSignal.timeout (15s default) so hung gateways don't freeze UI tabs.
 * - Reads text before JSON.parse so HTML 502/504 responses and 204 No Content never crash with SyntaxError.
 * - Provides safe encodeSeg() helper for all dynamic path segments (S6-17).
 */

export const encodeSeg = (value: string): string => encodeURIComponent(value);

export class HttpClientError extends Error {
  public readonly status: number;
  public readonly code: string;
  public readonly payload?: unknown;

  constructor(status: number, code: string, message: string, payload?: unknown) {
    super(message);
    this.name = "HttpClientError";
    this.status = status;
    this.code = code;
    this.payload = payload;
  }
}

export interface SafeRequestOptions extends RequestInit {
  timeoutMs?: number;
}

export async function safeFetchJSON<T>(url: string, init?: SafeRequestOptions): Promise<T> {
  const timeoutMs = init?.timeoutMs ?? 15_000;
  const signal =
    init?.signal ??
    (typeof AbortSignal !== "undefined" && typeof AbortSignal.timeout === "function"
      ? AbortSignal.timeout(timeoutMs)
      : undefined);

  const res = await fetch(url, {
    ...init,
    cache: "no-store",
    signal,
  });

  if (res.status === 204) {
    return undefined as T;
  }

  const rawText = await res.text();
  let parsed: unknown = undefined;
  if (rawText.trim() !== "") {
    try {
      parsed = JSON.parse(rawText);
    } catch {
      parsed = undefined;
    }
  }

  if (!res.ok) {
    const obj = (parsed && typeof parsed === "object" ? parsed : {}) as Record<string, unknown>;
    const errObj = (obj.error && typeof obj.error === "object" ? obj.error : {}) as Record<string, unknown>;
    const code = typeof errObj.code === "string" ? errObj.code : `http_${res.status}`;
    const message =
      typeof errObj.message === "string"
        ? errObj.message
        : rawText.trim() && !rawText.trim().startsWith("<")
          ? rawText.trim().slice(0, 240)
          : `Request failed (HTTP ${res.status})`;
    throw new HttpClientError(res.status, code, message, parsed);
  }

  return (parsed ?? {}) as T;
}

/**
 * Prepends a strict Content-Security-Policy meta tag to HTML email previews inside sandboxed iframes
 * so remote tracking pixels, external images, and scripts never fire from the operator's browser (S6-10).
 */
export function buildSafePreviewSrcDoc(rawHtml: string, fallbackText = ""): string {
  const cspMeta =
    '<meta http-equiv="Content-Security-Policy" content="default-src \'none\'; style-src \'unsafe-inline\'; img-src data:; font-src data:;" />';
  if (rawHtml.trim()) {
    if (/<head[\s>]/i.test(rawHtml)) {
      return rawHtml.replace(/<head([^>]*)>/i, `<head$1>${cspMeta}`);
    }
    return `<!doctype html><html><head><meta charset="utf-8" />${cspMeta}</head><body>${rawHtml}</body></html>`;
  }
  const escaped = fallbackText
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
  return `<!doctype html><html><head><meta charset="utf-8" />${cspMeta}</head><body style="font-family:ui-monospace,monospace;white-space:pre-wrap;padding:16px;color:#18181b;background:#ffffff;font-size:12px;">${escaped}</body></html>`;
}

/** Formats IDR or USD (minor cents) consistently with Indonesian/US locale rules (S6-09). */
export function formatCurrencyMinor(minor: number, currency: string): string {
  const cur = (currency || "IDR").toUpperCase();
  if (cur === "USD") {
    const dollars = (minor || 0) / 100;
    return `$${dollars.toLocaleString("en-US", { minimumFractionDigits: 2, maximumFractionDigits: 2 })}`;
  }
  return `Rp ${Math.round(minor || 0).toLocaleString("id-ID")}`;
}
