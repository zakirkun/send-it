"use client";

import { useCallback, useEffect, useState } from "react";
import {
  APIKeyMeta,
  createAPIKey,
  createWebhook,
  deleteWebhook,
  listAPIKeys,
  listWebhookDeliveries,
  listWebhooks,
  replayWebhookDelivery,
  revokeAPIKey,
  WebhookDelivery,
  WebhookEndpoint,
} from "@/lib/api";

export function WebhooksKeysTab({ apiKey }: { apiKey: string }) {
  const [endpoints, setEndpoints] = useState<WebhookEndpoint[]>([]);
  const [deliveries, setDeliveries] = useState<WebhookDelivery[]>([]);
  const [keys, setKeys] = useState<APIKeyMeta[]>([]);

  const [whUrl, setWhUrl] = useState("");
  const [newWhSecret, setNewWhSecret] = useState<string | null>(null);

  const [keyName, setKeyName] = useState("");
  const [keyType, setKeyType] = useState("api");
  const [keyScopes, setKeyScopes] = useState("emails:send,guard:check,emails:read");
  const [newKeyPlaintext, setNewKeyPlaintext] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const [whRes, delRes, keyRes] = await Promise.all([
        listWebhooks(apiKey),
        listWebhookDeliveries(apiKey),
        listAPIKeys(apiKey),
      ]);
      setEndpoints(whRes.items ?? []);
      setDeliveries(delRes.items ?? []);
      setKeys(keyRes.items ?? []);
      setErr(null);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load webhooks/keys");
    }
  }, [apiKey]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onCreateWebhook(e: React.FormEvent) {
    e.preventDefault();
    if (!whUrl.trim()) return;
    try {
      const res = await createWebhook(apiKey, whUrl.trim(), ["*"]);
      setNewWhSecret(res.signing_secret);
      setWhUrl("");
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Webhook registration failed");
    }
  }

  async function onCreateKey(e: React.FormEvent) {
    e.preventDefault();
    if (!keyName.trim()) return;
    try {
      const scopes = keyScopes.split(",").map((s) => s.trim()).filter(Boolean);
      const res = await createAPIKey(apiKey, {
        name: keyName.trim(),
        key_type: keyType,
        env: "live",
        scopes,
      });
      setNewKeyPlaintext(res.plaintext);
      setKeyName("");
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "API key creation failed");
    }
  }

  return (
    <div className="space-y-6">
      {err && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">
          {err}
        </div>
      )}

      {/* Signed Webhooks */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Signed Webhooks (HMAC-SHA256 + Exponential Retry &amp; Replay)
        </h3>
        <form onSubmit={onCreateWebhook} className="mb-4 flex flex-wrap gap-2">
          <input
            value={whUrl}
            onChange={(e) => setWhUrl(e.target.value)}
            placeholder="https://api.yourapp.com/webhooks/send-it"
            className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
          />
          <button
            type="submit"
            className="rounded-lg bg-emerald-500 px-3.5 py-1.5 text-xs font-medium text-zinc-950 hover:bg-emerald-400"
          >
            Add Endpoint
          </button>
        </form>

        {newWhSecret && (
          <div className="mb-4 rounded-lg border border-amber-500/40 bg-amber-500/10 p-3 font-mono text-xs text-amber-200">
            Save signing secret (shown once): <strong>{newWhSecret}</strong>
          </div>
        )}

        <div className="divide-y divide-zinc-800/70 font-mono text-xs">
          {endpoints.map((ep) => (
            <div key={ep.id} className="flex items-center justify-between py-2">
              <div>
                <span className="text-zinc-200">{ep.url}</span>
                <span className="ml-2 text-zinc-500">({ep.secret_prefix})</span>
              </div>
              <button
                type="button"
                onClick={async () => {
                  setErr(null);
                  try {
                    await deleteWebhook(apiKey, ep.id);
                    await load();
                  } catch (ex) {
                    setErr(ex instanceof Error ? ex.message : "Failed to delete webhook");
                  }
                }}
                className="text-zinc-500 hover:text-rose-300"
              >
                Delete
              </button>
            </div>
          ))}
        </div>

        {deliveries.length > 0 && (
          <div className="mt-4 border-t border-zinc-800 pt-4">
            <div className="mb-2 text-xs font-semibold text-zinc-400">Recent Webhook Deliveries</div>
            <div className="space-y-1.5 font-mono text-xs">
              {deliveries.map((d) => (
                <div
                  key={d.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded bg-zinc-950 px-3 py-2"
                >
                  <div>
                    <span className="text-emerald-400">{d.event_type}</span> →{" "}
                    <span className="text-zinc-400">{d.endpoint_url}</span>
                  </div>
                  <div className="flex items-center gap-3">
                    <span className={d.status === "delivered" ? "text-emerald-300" : "text-rose-300"}>
                      {d.status} (HTTP {d.http_status_code}, {d.attempts}x)
                    </span>
                    <button
                      type="button"
                      onClick={async () => {
                        setErr(null);
                        try {
                          await replayWebhookDelivery(apiKey, d.id);
                          await load();
                        } catch (ex) {
                          setErr(ex instanceof Error ? ex.message : "Replay failed");
                        }
                      }}
                      className="rounded border border-zinc-700 px-2 py-0.5 text-[11px] text-zinc-300 hover:bg-zinc-800"
                    >
                      Replay
                    </button>
                  </div>
                </div>
              ))}
            </div>
          </div>
        )}
      </section>

      {/* Scoped API & SMTP Keys */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Scoped API &amp; SMTP Keys (Salted SHA-256 Storage)
        </h3>
        <form onSubmit={onCreateKey} className="mb-4 grid grid-cols-1 gap-2 sm:grid-cols-4">
          <input
            value={keyName}
            onChange={(e) => setKeyName(e.target.value)}
            placeholder="Key Name (e.g. Laravel SMTP)"
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs text-zinc-100"
          />
          <select
            value={keyType}
            onChange={(e) => setKeyType(e.target.value)}
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs text-zinc-200"
          >
            <option value="api">REST API Key</option>
            <option value="smtp">SMTP Relay Key</option>
          </select>
          <input
            value={keyScopes}
            onChange={(e) => setKeyScopes(e.target.value)}
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-200"
          />
          <button
            type="submit"
            className="rounded-lg bg-zinc-100 px-3 py-1.5 text-xs font-medium text-zinc-950 hover:bg-white"
          >
            Issue Key
          </button>
        </form>

        {newKeyPlaintext && (
          <div className="mb-4 rounded-lg border border-amber-500/40 bg-amber-500/10 p-3 font-mono text-xs text-amber-200">
            Copy API/SMTP key now (never stored in plaintext): <strong>{newKeyPlaintext}</strong>
          </div>
        )}

        <div className="divide-y divide-zinc-800/70 font-mono text-xs">
          {keys.map((k) => (
            <div key={k.id} className="flex flex-wrap items-center justify-between gap-2 py-2">
              <div>
                <span className="font-sans font-medium text-zinc-200">{k.name}</span>{" "}
                <span className="text-zinc-500">({k.key_prefix}...)</span>{" "}
                <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[11px] text-zinc-300">
                  {k.key_type}
                </span>{" "}
                <span className="text-zinc-500">[{k.scopes.join(", ")}]</span>
              </div>
              {k.revoked_at ? (
                <span className="text-rose-400">revoked</span>
              ) : (
                <button
                  type="button"
                  onClick={async () => {
                    setErr(null);
                    try {
                      await revokeAPIKey(apiKey, k.id);
                      await load();
                    } catch (ex) {
                      setErr(ex instanceof Error ? ex.message : "Revoke failed");
                    }
                  }}
                  className="text-zinc-500 hover:text-rose-300"
                >
                  Revoke
                </button>
              )}
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}
