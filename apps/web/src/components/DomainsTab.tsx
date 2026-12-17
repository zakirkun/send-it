"use client";

import { useCallback, useEffect, useState } from "react";
import { createDomain, deleteDomain, listDomains, SendingDomain, verifyDomain } from "@/lib/api";

export function DomainsTab({ apiKey }: { apiKey: string }) {
  const [domains, setDomains] = useState<SendingDomain[]>([]);
  const [newDomain, setNewDomain] = useState("");
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const res = await listDomains(apiKey);
      setDomains(res.items ?? []);
      setErr(null);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load domains");
    }
  }, [apiKey]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onAdd(e: React.FormEvent) {
    e.preventDefault();
    if (!newDomain.trim()) return;
    setBusy(true);
    setErr(null);
    try {
      await createDomain(apiKey, newDomain.trim());
      setNewDomain("");
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Failed to add domain");
    } finally {
      setBusy(false);
    }
  }

  async function onVerify(id: string) {
    setBusy(true);
    try {
      await verifyDomain(apiKey, id);
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Verification failed");
    } finally {
      setBusy(false);
    }
  }

  async function onDelete(id: string) {
    setBusy(true);
    try {
      await deleteDomain(apiKey, id);
      await load();
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      <form
        onSubmit={onAdd}
        className="flex flex-wrap items-end gap-3 rounded-xl border border-zinc-800 bg-zinc-900/60 p-5"
      >
        <label className="flex-1 text-xs text-zinc-400">
          Add Sending Domain (Generates 2048-bit RSA DKIM s1 &amp; s2 + SPF/DMARC/Tracking Records)
          <input
            value={newDomain}
            onChange={(e) => setNewDomain(e.target.value)}
            placeholder="mail.acme.co.id"
            className="mt-1.5 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-sm text-zinc-100"
          />
        </label>
        <button
          type="submit"
          disabled={busy}
          className="rounded-lg bg-emerald-500 px-4 py-2 text-sm font-medium text-zinc-950 hover:bg-emerald-400 disabled:opacity-50"
        >
          Generate DKIM &amp; DNS Records
        </button>
      </form>

      {err && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">
          {err}
        </div>
      )}

      {domains.length === 0 ? (
        <div className="rounded-xl border border-dashed border-zinc-800 p-8 text-center text-xs text-zinc-500">
          No sending domains added yet. Add a domain above to generate 2048-bit DKIM keys and DNS records.
        </div>
      ) : (
        domains.map((dom) => (
          <div key={dom.id} className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
            <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
              <div>
                <h3 className="font-mono text-base font-semibold text-zinc-100">{dom.domain_name}</h3>
                <div className="mt-1 flex flex-wrap gap-3 font-mono text-xs text-zinc-400">
                  <span>SPF: {dom.spf_status}</span>
                  <span>DKIM: {dom.dkim_status}</span>
                  <span>DMARC: {dom.dmarc_status}</span>
                  <span>MX: {dom.mx_valid ? "valid" : "missing"}</span>
                </div>
              </div>
              <div className="flex gap-2">
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => onVerify(dom.id)}
                  className="rounded-lg border border-emerald-500/40 bg-emerald-500/15 px-3 py-1.5 text-xs font-medium text-emerald-300 hover:bg-emerald-500/25"
                >
                  Verify DNS Live
                </button>
                <button
                  type="button"
                  disabled={busy}
                  onClick={() => onDelete(dom.id)}
                  className="rounded-lg border border-zinc-700 px-3 py-1.5 text-xs text-zinc-400 hover:text-rose-300"
                >
                  Delete
                </button>
              </div>
            </div>

            <div className="overflow-x-auto">
              <table className="w-full text-left font-mono text-xs">
                <thead className="border-b border-zinc-800 text-zinc-500">
                  <tr>
                    <th className="py-2 pr-3">Purpose</th>
                    <th className="py-2 pr-3">Type</th>
                    <th className="py-2 pr-3">Host</th>
                    <th className="py-2 pr-3">Value</th>
                    <th className="py-2">Status</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-zinc-800/60">
                  {dom.records.map((rec) => (
                    <tr key={rec.host}>
                      <td className="py-2 pr-3 text-zinc-400">{rec.purpose}</td>
                      <td className="py-2 pr-3 text-emerald-400">{rec.type}</td>
                      <td className="py-2 pr-3 text-zinc-200">{rec.host}</td>
                      <td className="max-w-md truncate py-2 pr-3 text-zinc-400" title={rec.value}>
                        {rec.value}
                      </td>
                      <td className="py-2">
                        <span
                          className={`rounded px-2 py-0.5 text-[11px] ${
                            rec.verified
                              ? "bg-emerald-500/15 text-emerald-300"
                              : "bg-zinc-800 text-zinc-400"
                          }`}
                        >
                          {rec.verified ? "verified" : "pending"}
                        </span>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        ))
      )}
    </div>
  );
}
