"use client";

import { useCallback, useEffect, useState } from "react";
import {
  createSubAccount,
  InboundMessage,
  issueSubAccountKey,
  listInboundMessages,
  listSubAccounts,
  parseInboundMIME,
  SubAccount,
} from "@/lib/api";

const SAMPLE_INBOUND_MIME = `From: Customer <budi@gmail.com>
To: support@inbound.acme.co.id
Subject: Re: Invoice #2026-8841
MIME-Version: 1.0
Content-Type: text/plain; charset=utf-8

Halo tim support, mohon bantu kirim ulang e-Faktur PPN 11% untuk invoice bulan ini.`;

export function AgencyInboundTab({ apiKey }: { apiKey: string }) {
  const [subs, setSubs] = useState<SubAccount[]>([]);
  const [inboundList, setInboundList] = useState<InboundMessage[]>([]);

  const [subName, setSubName] = useState("");
  const [subRegion, setSubRegion] = useState("ap-southeast-3");
  const [subCap, setSubCap] = useState(25000);
  const [issuedKey, setIssuedKey] = useState<string | null>(null);

  const [rawMime, setRawMime] = useState(SAMPLE_INBOUND_MIME);
  const [err, setErr] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const [sRes, iRes] = await Promise.all([listSubAccounts(apiKey), listInboundMessages(apiKey)]);
      setSubs(sRes.items ?? []);
      setInboundList(iRes.items ?? []);
      setErr(null);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load sub-accounts/inbound");
    }
  }, [apiKey]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onCreateSub(e: React.FormEvent) {
    e.preventDefault();
    if (!subName.trim()) return;
    try {
      await createSubAccount(apiKey, subName.trim(), subRegion, subCap);
      setSubName("");
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Sub-account creation failed");
    }
  }

  async function onParseInbound(e: React.FormEvent) {
    e.preventDefault();
    try {
      await parseInboundMIME(apiKey, rawMime);
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Inbound MIME parse failed");
    }
  }

  return (
    <div className="space-y-6">
      {err && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">
          {err}
        </div>
      )}

      {/* Agency Client Sub-Accounts */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Agency Multi-Tenancy &amp; Isolated Client Sub-Accounts
        </h3>
        <form onSubmit={onCreateSub} className="mb-4 grid grid-cols-1 gap-2 sm:grid-cols-4">
          <input
            value={subName}
            onChange={(e) => setSubName(e.target.value)}
            placeholder="Client Brand Name"
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs text-zinc-100"
          />
          <select
            value={subRegion}
            onChange={(e) => setSubRegion(e.target.value)}
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-200"
          >
            <option value="ap-southeast-3">ap-southeast-3 (Jakarta ID)</option>
            <option value="ap-southeast-1">ap-southeast-1 (Singapore)</option>
            <option value="eu-central-1">eu-central-1 (Frankfurt EU)</option>
          </select>
          <input
            type="number"
            value={subCap}
            onChange={(e) => setSubCap(Number(e.target.value))}
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
          />
          <button
            type="submit"
            className="rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-medium text-zinc-950 hover:bg-emerald-400"
          >
            Create Sub-Account
          </button>
        </form>

        {issuedKey && (
          <div className="mb-4 rounded-lg border border-amber-500/40 bg-amber-500/10 p-3 font-mono text-xs text-amber-200">
            Sub-account scoped key (shown once): <strong>{issuedKey}</strong>
          </div>
        )}

        {subs.length === 0 ? (
          <p className="text-xs text-zinc-500">No agency sub-accounts created yet.</p>
        ) : (
          <div className="divide-y divide-zinc-800/70 font-mono text-xs">
            {subs.map((s) => (
              <div key={s.id} className="flex flex-wrap items-center justify-between gap-2 py-2.5">
                <div>
                  <span className="font-sans font-medium text-zinc-100">{s.name}</span>{" "}
                  <span className="text-zinc-500">({s.id})</span> ·{" "}
                  <span className="text-emerald-400">{s.data_region}</span> · cap{" "}
                  {s.daily_quota_cap.toLocaleString()}/day
                </div>
                <button
                  type="button"
                  onClick={async () => {
                    setErr(null);
                    try {
                      const res = await issueSubAccountKey(apiKey, s.id);
                      setIssuedKey(res.plaintext);
                    } catch (ex) {
                      setErr(ex instanceof Error ? ex.message : "Failed to issue sub-account key");
                    }
                  }}
                  className="rounded border border-zinc-700 px-2.5 py-1 text-zinc-300 hover:bg-zinc-800"
                >
                  Issue Client API Key
                </button>
              </div>
            ))}
          </div>
        )}
      </section>

      {/* Inbound Email-to-Webhook MIME Parser */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Inbound Email-to-Webhook MIME Parser (Guard Protected)
        </h3>
        <form onSubmit={onParseInbound} className="space-y-3">
          <textarea
            rows={5}
            value={rawMime}
            onChange={(e) => setRawMime(e.target.value)}
            className="w-full rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-xs text-zinc-200"
          />
          <button
            type="submit"
            className="rounded-lg bg-zinc-100 px-4 py-1.5 text-xs font-medium text-zinc-950 hover:bg-white"
          >
            Parse Raw Inbound MIME &amp; Fire Webhook
          </button>
        </form>

        {inboundList.length > 0 && (
          <div className="mt-4 space-y-2 font-mono text-xs">
            {inboundList.map((m) => (
              <div key={m.id} className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
                <div className="flex justify-between">
                  <span className="font-sans font-medium text-zinc-100">{m.subject}</span>
                  <span className="text-emerald-400">
                    Guard: {m.guard_verdict} (Spam {m.spam_score} / AI {m.ai_phish_score})
                  </span>
                </div>
                <div className="mt-1 text-zinc-500">From: {m.from}</div>
                <p className="mt-1.5 font-sans text-zinc-300">{m.text_body}</p>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
