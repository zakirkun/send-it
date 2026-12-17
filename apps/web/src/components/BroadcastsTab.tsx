"use client";

import { useCallback, useEffect, useState } from "react";
import {
  Audience,
  Campaign,
  Contact,
  createAudience,
  createCampaign,
  eraseContactDSAR,
  listAudiences,
  listCampaigns,
  listContacts,
  preflightCampaign,
  sendCampaign,
  upsertContact,
} from "@/lib/api";

export function BroadcastsTab({ apiKey }: { apiKey: string }) {
  const [audiences, setAudiences] = useState<Audience[]>([]);
  const [selectedAud, setSelectedAud] = useState("");
  const [contacts, setContacts] = useState<Contact[]>([]);
  const [campaigns, setCampaigns] = useState<Campaign[]>([]);

  const [audName, setAudName] = useState("");
  const [audAddr, setAudAddr] = useState("SCBD Sudirman, Jakarta 12190, Indonesia");
  const [contactEmail, setContactEmail] = useState("");
  const [contactFirst, setContactFirst] = useState("");

  const [cmpName, setCmpName] = useState("Product Update Newsletter");
  const [cmpFrom, setCmpFrom] = useState("Acme News <news@gmail.com>");
  const [cmpSubject, setCmpSubject] = useState("Halo {{first_name}}, update produk terbaru!");
  const [cmpHtml, setCmpHtml] = useState("<p>Hi <strong>{{first_name}}</strong>, cek fitur terbaru kami bulan ini.</p>");
  const [cmpText, setCmpText] = useState("Hi {{first_name}}, cek fitur terbaru kami bulan ini.");

  const [err, setErr] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const [aRes, cRes] = await Promise.all([listAudiences(apiKey), listCampaigns(apiKey)]);
      const audItems = aRes.items ?? [];
      setAudiences(audItems);
      setCampaigns(cRes.items ?? []);
      const activeId = selectedAud || audItems[0]?.id || "";
      if (activeId) {
        setSelectedAud(activeId);
        const cntRes = await listContacts(apiKey, activeId);
        setContacts(cntRes.items ?? []);
      }
      setErr(null);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load audiences/campaigns");
    }
  }, [apiKey, selectedAud]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onCreateAudience(e: React.FormEvent) {
    e.preventDefault();
    if (!audName.trim()) return;
    setBusy(true);
    try {
      const a = await createAudience(apiKey, audName.trim(), audAddr.trim());
      setAudName("");
      setSelectedAud(a.id);
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Failed to create audience");
    } finally {
      setBusy(false);
    }
  }

  async function onAddContact(e: React.FormEvent) {
    e.preventDefault();
    if (!selectedAud || !contactEmail.trim()) return;
    setBusy(true);
    try {
      await upsertContact(apiKey, selectedAud, contactEmail.trim(), contactFirst.trim());
      setContactEmail("");
      setContactFirst("");
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Failed to add contact");
    } finally {
      setBusy(false);
    }
  }

  async function onCreateCampaign(e: React.FormEvent) {
    e.preventDefault();
    if (!selectedAud) {
      setErr("Create and select an audience first.");
      return;
    }
    setBusy(true);
    try {
      await createCampaign(apiKey, {
        name: cmpName,
        audience_id: selectedAud,
        from: cmpFrom,
        subject: cmpSubject,
        html_body: cmpHtml,
        text_body: cmpText,
      });
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Failed to create campaign");
    } finally {
      setBusy(false);
    }
  }

  return (
    <div className="space-y-6">
      {err && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">
          {err}
        </div>
      )}

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
        {/* Audiences & UU PDP Contacts */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 lg:col-span-6">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Audiences &amp; UU PDP / GDPR Consent Ledger
          </h3>
          <form onSubmit={onCreateAudience} className="mb-4 grid grid-cols-1 gap-2 sm:grid-cols-3">
            <input
              value={audName}
              onChange={(e) => setAudName(e.target.value)}
              placeholder="Audience Name (e.g. Newsletter ID)"
              className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs text-zinc-100"
            />
            <input
              value={audAddr}
              onChange={(e) => setAudAddr(e.target.value)}
              placeholder="Physical Address (CAN-SPAM / UU PDP)"
              className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs text-zinc-100"
            />
            <button
              type="submit"
              disabled={busy}
              className="rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-medium text-zinc-950 hover:bg-emerald-400"
            >
              Create Audience
            </button>
          </form>

          {audiences.length > 0 && (
            <div className="mb-4 flex flex-wrap gap-2">
              {audiences.map((a) => (
                <button
                  key={a.id}
                  type="button"
                  onClick={() => setSelectedAud(a.id)}
                  className={`rounded-md border px-2.5 py-1 text-xs ${
                    selectedAud === a.id
                      ? "border-emerald-500 bg-emerald-500/15 text-emerald-300"
                      : "border-zinc-800 bg-zinc-950 text-zinc-400"
                  }`}
                >
                  {a.name} ({a.contact_count})
                </button>
              ))}
            </div>
          )}

          {selectedAud && (
            <>
              <form onSubmit={onAddContact} className="mb-3 flex flex-wrap gap-2">
                <input
                  value={contactEmail}
                  onChange={(e) => setContactEmail(e.target.value)}
                  placeholder="subscriber@example.co.id"
                  className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
                />
                <input
                  value={contactFirst}
                  onChange={(e) => setContactFirst(e.target.value)}
                  placeholder="First Name"
                  className="w-32 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs text-zinc-100"
                />
                <button
                  type="submit"
                  disabled={busy}
                  className="rounded-lg bg-zinc-100 px-3 py-1.5 text-xs font-medium text-zinc-950 hover:bg-white"
                >
                  Opt-In Contact
                </button>
              </form>

              <div className="divide-y divide-zinc-800/70 font-mono text-xs">
                {contacts.length === 0 ? (
                  <p className="py-3 text-zinc-500">No contacts in selected audience yet.</p>
                ) : (
                  contacts.map((c) => (
                    <div key={c.id} className="flex flex-wrap items-center justify-between gap-2 py-2">
                      <div>
                        <span className="text-zinc-200">{c.email}</span>
                        {c.first_name && <span className="ml-2 text-zinc-500">({c.first_name})</span>}
                        <span
                          className={`ml-2 rounded px-1.5 py-0.5 text-[11px] ${
                            c.consent_status === "subscribed"
                              ? "bg-emerald-500/15 text-emerald-300"
                              : "bg-zinc-800 text-zinc-400"
                          }`}
                        >
                          {c.consent_status}
                        </span>
                      </div>
                      {c.consent_status !== "erased" && (
                        <button
                          type="button"
                          onClick={async () => {
                            await eraseContactDSAR(apiKey, c.id);
                            await load();
                          }}
                          className="text-zinc-500 hover:text-rose-300"
                        >
                          DSAR Erase
                        </button>
                      )}
                    </div>
                  ))
                )}
              </div>
            </>
          )}
        </section>

        {/* Broadcast Campaign Builder */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 lg:col-span-6">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Broadcast Composer (Auto RFC 8058 One-Click Unsubscribe)
          </h3>
          <form onSubmit={onCreateCampaign} className="space-y-2.5 text-xs">
            <div className="grid grid-cols-2 gap-2">
              <input
                value={cmpName}
                onChange={(e) => setCmpName(e.target.value)}
                placeholder="Campaign Name"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-zinc-100"
              />
              <input
                value={cmpFrom}
                onChange={(e) => setCmpFrom(e.target.value)}
                placeholder="From Address"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-zinc-100"
              />
            </div>
            <input
              value={cmpSubject}
              onChange={(e) => setCmpSubject(e.target.value)}
              placeholder="Subject ({{first_name}} supported)"
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-zinc-100"
            />
            <textarea
              rows={3}
              value={cmpHtml}
              onChange={(e) => setCmpHtml(e.target.value)}
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 p-2 font-mono text-zinc-100"
            />
            <textarea
              rows={2}
              value={cmpText}
              onChange={(e) => setCmpText(e.target.value)}
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 p-2 font-mono text-zinc-100"
            />
            <button
              type="submit"
              disabled={busy || !selectedAud}
              className="rounded-lg bg-zinc-100 px-4 py-2 font-medium text-zinc-950 hover:bg-white disabled:opacity-50"
            >
              Save Broadcast Draft
            </button>
          </form>
        </section>
      </div>

      {/* Campaigns List & Pre-Flight Gate */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Broadcast Campaigns ({campaigns.length})
        </h3>
        {campaigns.length === 0 ? (
          <p className="text-xs text-zinc-500">No campaigns created yet.</p>
        ) : (
          <div className="space-y-3">
            {campaigns.map((cmp) => (
              <div
                key={cmp.id}
                className="flex flex-wrap items-center justify-between gap-3 rounded-lg border border-zinc-800 bg-zinc-950 p-3.5 text-xs"
              >
                <div>
                  <div className="font-medium text-zinc-100">
                    {cmp.name}{" "}
                    <span className="ml-2 rounded bg-zinc-800 px-2 py-0.5 font-mono text-[11px] text-zinc-300">
                      {cmp.status}
                    </span>
                    {cmp.preflight_grade && (
                      <span className="ml-2 font-mono text-emerald-400">
                        Pre-Flight Grade {cmp.preflight_grade} (Spam {cmp.preflight_spam_score})
                      </span>
                    )}
                  </div>
                  <div className="mt-1 font-mono text-zinc-400">
                    Queued: {cmp.stats.queued} · Skipped: {cmp.stats.skipped_suppressed} · Opens:{" "}
                    {cmp.stats.opens} · Clicks: {cmp.stats.clicks} · Unsubs: {cmp.stats.unsubscribes}
                  </div>
                </div>
                <div className="flex gap-2">
                  <button
                    type="button"
                    disabled={busy}
                    onClick={async () => {
                      await preflightCampaign(apiKey, cmp.id);
                      await load();
                    }}
                    className="rounded-md border border-emerald-500/40 bg-emerald-500/15 px-3 py-1 text-emerald-300 hover:bg-emerald-500/25"
                  >
                    Pre-Flight Guard
                  </button>
                  {cmp.status !== "completed" && (
                    <button
                      type="button"
                      disabled={busy}
                      onClick={async () => {
                        await sendCampaign(apiKey, cmp.id);
                        await load();
                      }}
                      className="rounded-md bg-zinc-100 px-3 py-1 font-medium text-zinc-950 hover:bg-white"
                    >
                      Launch Broadcast
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
