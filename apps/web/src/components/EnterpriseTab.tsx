"use client";

import { useCallback, useEffect, useState } from "react";
import {
  AuditEntry,
  AutomationRunItem,
  AutomationWorkflow,
  configureSSO,
  CoreTaxEFaktur,
  createAutomation,
  fetchAuditLogs,
  fetchEnterpriseSSO,
  fetchResidency,
  generateEFaktur,
  listAutomationRuns,
  listAutomations,
  registerBYOIP,
  ResidencyConfig,
  triggerAutomationEvent,
  updateResidency,
  verifyEnterpriseAuditLogs,
} from "@/lib/api";
import { useI18n } from "@/lib/i18n";

export function EnterpriseTab({ apiKey }: { apiKey: string }) {
  const { t } = useI18n();
  const [workflows, setWorkflows] = useState<AutomationWorkflow[]>([]);
  const [runs, setRuns] = useState<AutomationRunItem[]>([]);
  const [audits, setAudits] = useState<AuditEntry[]>([]);
  const [chainValid, setChainValid] = useState(true);
  const [residency, setResidency] = useState<ResidencyConfig | null>(null);

  const [wfName, setWfName] = useState("New User Onboarding Drip");
  const [wfEvent, setWfEvent] = useState("user.signed_up");
  const [testRecipient, setTestRecipient] = useState("rina@gmail.com");

  const [ssoProvider, setSsoProvider] = useState("okta");
  const [ssoEntity, setSsoEntity] = useState("https://okta.acme.co.id/app/send-it");
  const [ssoUrl, setSsoUrl] = useState("https://okta.acme.co.id/sso/saml");
  const [scimToken, setScimToken] = useState<string | null>(null);

  const [byoipCIDR, setByoipCIDR] = useState("203.0.113.0/24");
  const [byoipASN, setByoipASN] = useState(64512);

  const [npwp, setNpwp] = useState("0123.4567.8901.2345");
  const [buyerName, setBuyerName] = useState("PT Nusantara Digital Indonesia");
  const [hargaIDR, setHargaIDR] = useState(2299000);
  const [efaktur, setEfaktur] = useState<CoreTaxEFaktur | null>(null);

  const [notice, setNotice] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const [wfRes, runRes, audRes, resCfg, ssoRes] = await Promise.all([
        listAutomations(apiKey),
        listAutomationRuns(apiKey).catch(() => ({ count: 0, items: [] })),
        fetchAuditLogs(apiKey),
        fetchResidency(apiKey),
        fetchEnterpriseSSO(apiKey).catch(() => ({ configured: false })),
      ]);
      setWorkflows(wfRes.items ?? []);
      setRuns(runRes.items ?? []);
      setAudits(audRes.items ?? []);
      setChainValid(audRes.chain_valid);
      setResidency(resCfg);
      if ("sso" in ssoRes && ssoRes.configured && ssoRes.sso) {
        setSsoProvider(ssoRes.sso.provider || "okta");
        setSsoEntity(ssoRes.sso.entity_id || "");
        setSsoUrl(ssoRes.sso.sso_url || "");
      }
      setErr(null);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load enterprise state");
    }
  }, [apiKey]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onCreateWF(e: React.FormEvent) {
    e.preventDefault();
    try {
      await createAutomation(apiKey, {
        name: wfName,
        trigger_event: wfEvent,
        steps: [
          {
            type: "send_email",
            from: "Onboarding <hi@gmail.com>",
            subject: "Selamat datang {{first_name}}!",
            text_body: "Halo {{first_name}}, akun Send-It Anda sudah siap.",
          },
          { type: "delay", delay_minutes: 1440 },
          {
            type: "send_email",
            from: "Onboarding <hi@gmail.com>",
            subject: "Day-1 Deliverability Checklist",
            text_body: "Pastikan SPF, DKIM 2048-bit, dan DMARC sudah terverifikasi.",
          },
        ],
      });
      setNotice("Drip workflow created.");
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Workflow error");
    }
  }

  async function onFireEvent() {
    try {
      const r = await triggerAutomationEvent(apiKey, wfEvent, testRecipient, { first_name: "Rina" });
      setNotice(`Triggered ${r.triggered_runs} workflow run(s) for ${testRecipient}.`);
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Trigger failed");
    }
  }

  async function onSaveSSO(e: React.FormEvent) {
    e.preventDefault();
    try {
      const r = await configureSSO(apiKey, {
        provider: ssoProvider,
        entity_id: ssoEntity,
        sso_url: ssoUrl,
        enforce_sso: true,
        scim_enabled: true,
      });
      setScimToken(r.scim_token);
      setNotice("SAML 2.0 SSO & SCIM saved and recorded in SHA-256 Audit Chain.");
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "SSO config failed");
    }
  }

  return (
    <div className="space-y-6">
      {err && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">
          {err}
        </div>
      )}
      {notice && (
        <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">
          {notice}
        </div>
      )}

      {/* Drip Automations */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Event-Triggered Drip Automations
        </h3>
        <form onSubmit={onCreateWF} className="mb-4 flex flex-wrap gap-2">
          <input
            value={wfName}
            onChange={(e) => setWfName(e.target.value)}
            className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs text-zinc-100"
          />
          <input
            value={wfEvent}
            onChange={(e) => setWfEvent(e.target.value)}
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
          />
          <button
            type="submit"
            className="rounded-lg bg-emerald-500 px-3.5 py-1.5 text-xs font-medium text-zinc-950 hover:bg-emerald-400"
          >
            Create 2-Step Drip
          </button>
          <input
            value={testRecipient}
            onChange={(e) => setTestRecipient(e.target.value)}
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
          />
          <button
            type="button"
            onClick={onFireEvent}
            className="rounded-lg bg-zinc-100 px-3.5 py-1.5 text-xs font-medium text-zinc-950 hover:bg-white"
          >
            Fire Test Event
          </button>
        </form>
        <div className="space-y-2 font-mono text-xs">
          {workflows.map((wf) => (
            <div key={wf.id} className="flex flex-wrap justify-between rounded bg-zinc-950 px-3 py-2">
              <span>
                <strong className="font-sans text-zinc-100">{wf.name}</strong> · trigger:{" "}
                <span className="text-emerald-400">{wf.trigger_event}</span> ({(wf.steps ?? []).length} steps)
              </span>
              <span className="text-zinc-400">Runs: {wf.run_count}</span>
            </div>
          ))}
        </div>
        {runs.length > 0 && (
          <div className="mt-4 space-y-1.5 border-t border-zinc-800 pt-3 font-mono text-[11px]">
            <div className="text-zinc-400">
              {t("Recent Automation Runs", "Riwayat Eksekusi Otomasi")} ({runs.length})
            </div>
            {runs.slice(0, 5).map((run) => (
              <div key={run.id} className="rounded bg-zinc-950 px-3 py-2 text-zinc-300">
                <div className="flex flex-wrap justify-between gap-2">
                  <span>
                    <strong className="text-emerald-300">{run.workflow_name}</strong> → {run.recipient}
                  </span>
                  <span className="text-zinc-500">{run.trigger_event}</span>
                </div>
                <div className="mt-1 flex flex-wrap gap-1.5 text-[10px]">
                  {(run.steps ?? []).map((st) => (
                    <span key={`${run.id}-${st.step_order}`} className="rounded bg-zinc-900 px-1.5 py-0.5 text-zinc-400">
                      #{st.step_order} {st.type}: {st.status}
                    </span>
                  ))}
                </div>
              </div>
            ))}
          </div>
        )}
      </section>

      <div className="grid grid-cols-1 gap-6 lg:grid-cols-12">
        {/* SSO/SAML 2.0 + Multi-Region Residency & BYOIP */}
        <section className="space-y-5 rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 lg:col-span-6">
          <div>
            <h3 className="mb-2 text-sm font-semibold uppercase tracking-wider text-zinc-300">
              Enterprise SSO / SAML 2.0 &amp; SCIM
            </h3>
            <form onSubmit={onSaveSSO} className="space-y-2 text-xs">
              <div className="grid grid-cols-2 gap-2">
                <select
                  value={ssoProvider}
                  onChange={(e) => setSsoProvider(e.target.value)}
                  className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-zinc-200"
                >
                  <option value="okta">Okta</option>
                  <option value="google_workspace">Google Workspace</option>
                  <option value="entra_id">Microsoft Entra ID</option>
                </select>
                <input
                  value={ssoEntity}
                  onChange={(e) => setSsoEntity(e.target.value)}
                  className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-zinc-100"
                />
              </div>
              <input
                value={ssoUrl}
                onChange={(e) => setSsoUrl(e.target.value)}
                className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-zinc-100"
              />
              <button
                type="submit"
                className="rounded-lg bg-zinc-100 px-3.5 py-1.5 font-medium text-zinc-950 hover:bg-white"
              >
                Save SAML 2.0 &amp; Generate SCIM Token
              </button>
            </form>
            {scimToken && (
              <div className="mt-2 rounded bg-amber-500/10 p-2 font-mono text-[11px] text-amber-200">
                SCIM Token (shown once): <strong>{scimToken}</strong>
              </div>
            )}
          </div>

          {residency && (
            <div className="border-t border-zinc-800 pt-4">
              <h3 className="mb-2 text-sm font-semibold uppercase tracking-wider text-zinc-300">
                Data Residency ({residency.compliance_regime}) &amp; BGP BYOIP
              </h3>
              <div className="mb-3 flex flex-wrap gap-2 font-mono text-xs">
                {["ap-southeast-3", "ap-southeast-1", "eu-central-1", "us-east-1"].map((reg) => (
                  <button
                    key={reg}
                    type="button"
                    onClick={async () => {
                      setErr(null);
                      try {
                        await updateResidency(apiKey, reg, true);
                        setNotice(`Updated primary data residency to ${reg}.`);
                        await load();
                      } catch (ex) {
                        setErr(ex instanceof Error ? ex.message : "Failed to update residency");
                      }
                    }}
                    className={`rounded border px-2.5 py-1 ${
                      residency.primary_region === reg
                        ? "border-emerald-500 bg-emerald-500/15 text-emerald-300"
                        : "border-zinc-700 text-zinc-400"
                    }`}
                  >
                    {reg}
                  </button>
                ))}
              </div>
              <div className="flex gap-2">
                <input
                  value={byoipCIDR}
                  onChange={(e) => setByoipCIDR(e.target.value)}
                  className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-xs text-zinc-100"
                />
                <input
                  type="number"
                  value={byoipASN}
                  onChange={(e) => setByoipASN(Number(e.target.value))}
                  className="w-24 rounded-lg border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-xs text-zinc-100"
                />
                <button
                  type="button"
                  onClick={async () => {
                    setErr(null);
                    try {
                      await registerBYOIP(apiKey, byoipCIDR, byoipASN, residency.primary_region);
                      setNotice(`Registered BYOIP prefix ${byoipCIDR} (AS${byoipASN}).`);
                      await load();
                    } catch (ex) {
                      setErr(ex instanceof Error ? ex.message : "Failed to register BYOIP prefix");
                    }
                  }}
                  className="rounded-lg border border-emerald-500/40 bg-emerald-500/15 px-3 py-1.5 text-xs text-emerald-300"
                >
                  Add BYOIP
                </button>
              </div>
              {(residency.byoip_prefixes ?? []).length > 0 && (
                <div className="mt-2.5 space-y-1 font-mono text-[11px]">
                  {(residency.byoip_prefixes ?? []).map((p) => (
                    <div key={p.id} className="flex justify-between rounded bg-zinc-950 px-2.5 py-1.5 text-zinc-300">
                      <span>{p.cidr} (AS{p.asn}) · {p.region}</span>
                      <span className="text-amber-300">{p.rpki_status}</span>
                    </div>
                  ))}
                </div>
              )}
            </div>
          )}
        </section>

        {/* Indonesia Coretax e-Faktur PMK 131/2024 */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5 lg:col-span-6">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Indonesia Coretax e-Faktur Export (PMK 131/2024 — 11% Effective PPN)
          </h3>
          <div className="space-y-2 text-xs">
            <div className="grid grid-cols-2 gap-2">
              <input
                value={npwp}
                onChange={(e) => setNpwp(e.target.value)}
                placeholder="NPWP 16 Digit"
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-zinc-100"
              />
              <input
                type="number"
                value={hargaIDR}
                onChange={(e) => setHargaIDR(Number(e.target.value))}
                className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-zinc-100"
              />
            </div>
            <input
              value={buyerName}
              onChange={(e) => setBuyerName(e.target.value)}
              placeholder="Nama PKP Pembeli"
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-zinc-100"
            />
            <button
              type="button"
              onClick={async () => {
                setErr(null);
                try {
                  const res = await generateEFaktur(apiKey, npwp, buyerName, hargaIDR);
                  setEfaktur(res);
                  await load();
                } catch (ex) {
                  setErr(ex instanceof Error ? ex.message : "Failed to generate e-Faktur");
                }
              }}
              className="rounded-lg bg-emerald-500 px-3.5 py-1.5 font-medium text-zinc-950 hover:bg-emerald-400"
            >
              Generate Coretax e-Faktur (Kode 04)
            </button>
          </div>
          {efaktur && (
            <div className="mt-4 space-y-1.5 rounded-lg border border-zinc-800 bg-zinc-950 p-3.5 font-mono text-xs">
              <div className="text-zinc-200">
                {efaktur.invoice_number} · Kode {efaktur.kode_transaksi} (DPP Nilai Lain 11/12)
              </div>
              <div className="text-zinc-400">
                Harga Jual: Rp {efaktur.harga_jual_idr.toLocaleString("id-ID")} · DPP Nilai Lain: Rp{" "}
                {efaktur.dpp_nilai_lain_idr.toLocaleString("id-ID")}
              </div>
              <div className="text-emerald-400">
                PPN (12% × DPP): Rp {efaktur.ppn_terutang_idr.toLocaleString("id-ID")} · Grand Total: Rp{" "}
                {efaktur.grand_total_idr.toLocaleString("id-ID")}
              </div>
              <div className="truncate rounded bg-zinc-900 px-2 py-1 text-[11px] text-zinc-400">
                {efaktur.coretax_csv_row}
              </div>
            </div>
          )}
        </section>
      </div>

      {/* Immutable SHA-256 Hash-Chained Audit Log */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
            ISO 27001 / SOC 2 Tamper-Evident Audit Chain ({audits.length} entries)
          </h3>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={async () => {
                setErr(null);
                try {
                  const v = await verifyEnterpriseAuditLogs(apiKey);
                  setChainValid(v.valid);
                  setNotice(
                    v.valid
                      ? `Cryptographic SHA-256 verification passed across ${v.entries} entries.`
                      : "WARNING: Audit chain integrity mismatch detected!"
                  );
                } catch (ex) {
                  setErr(ex instanceof Error ? ex.message : "Verification failed");
                }
              }}
              className="rounded border border-sky-500/40 px-2.5 py-1 font-mono text-xs text-sky-300 hover:bg-sky-500/10"
            >
              {t("Verify SHA-256 Chain", "Verifikasi Rantai SHA-256")}
            </button>
            <span
              className={`rounded px-2.5 py-1 font-mono text-xs ${
                chainValid ? "bg-emerald-500/15 text-emerald-300" : "bg-rose-500/15 text-rose-300"
              }`}
            >
              SHA-256 CHAIN: {chainValid ? "VERIFIED INTACT" : "TAMPER DETECTED"}
            </span>
          </div>
        </div>
        {audits.length === 0 ? (
          <p className="text-xs text-zinc-500">No enterprise audit events recorded yet.</p>
        ) : (
          <div className="space-y-1.5 font-mono text-xs">
            {audits.slice(0, 10).map((a) => (
              <div
                key={a.sequence}
                className="flex flex-wrap items-center justify-between gap-2 rounded bg-zinc-950 px-3 py-2"
              >
                <div>
                  <span className="text-zinc-500">#{a.sequence}</span>{" "}
                  <span className="text-emerald-400">{a.action}</span> →{" "}
                  <span className="text-zinc-200">{a.resource}</span>{" "}
                  <span className="text-zinc-500">({a.detail})</span>
                </div>
                <span className="text-[11px] text-zinc-500">sha256:{a.entry_hash.slice(0, 14)}…</span>
              </div>
            ))}
          </div>
        )}
      </section>
    </div>
  );
}
