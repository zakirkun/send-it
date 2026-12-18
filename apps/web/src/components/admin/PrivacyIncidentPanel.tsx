"use client";

import { useCallback, useEffect, useState } from "react";
import {
  createDSARRequest,
  createLegalHold,
  declareUUPDPBreach,
  DSARRequestItem,
  fetchPrivacyOverview,
  fulfillDSARRequest,
  LegalHoldItem,
  liftLegalHold,
  publishStatusIncident,
  resolveStatusIncident,
  StatusIncidentItem,
  StepUpMFARequiredError,
  updateBreachMilestones,
  UUPDPBreachIncident,
} from "@/lib/adminApi";

export function PrivacyIncidentPanel({
  token,
  onNavRefresh,
  onStepUpRequired,
}: {
  token: string;
  onNavRefresh: () => void;
  onStepUpRequired: () => void;
}) {
  const [breaches, setBreaches] = useState<UUPDPBreachIncident[]>([]);
  const [dsars, setDsars] = useState<DSARRequestItem[]>([]);
  const [holds, setHolds] = useState<LegalHoldItem[]>([]);
  const [incidents, setIncidents] = useState<StatusIncidentItem[]>([]);
  const [expandedBreach, setExpandedBreach] = useState<string | null>(null);

  // Breach Form
  const [brTitle, setBrTitle] = useState("Unauthorized Webhook Log Export");
  const [brSev, setBrSev] = useState("critical");
  const [brWs, setBrWs] = useState("ws_dev_default");
  const [brSummary, setBrSummary] = useState("Detected unauthorized read on temporary webhook debug archive.");
  const [brMitigation, setBrMitigation] = useState("Revoked credentials, purged archive, enabled strict IP allowlist.");

  // DSAR Form
  const [dsarWs, setDsarWs] = useState("ws_dev_default");
  const [dsarEmail, setDsarEmail] = useState("budi@jakarta.co.id");
  const [dsarType, setDsarType] = useState("erasure");
  const [dsarRegime, setDsarRegime] = useState("UU_PDP");

  // Legal Hold Form
  const [holdWs, setHoldWs] = useState("ws_dev_default");
  const [holdAuth, setHoldAuth] = useState("PSE Komdigi");
  const [holdRef, setHoldRef] = useState("KOMDIGI-2026-991");
  const [holdReason, setHoldReason] = useState("Preservation order pending cybercrime investigation");

  // Status Incident Form
  const [incTitle, setIncTitle] = useState("Jakarta SMTP POP Maintenance Window");
  const [incMsg, setIncMsg] = useState("Outbound traffic temporarily routed via Singapore POP with zero mail loss.");
  const [incSev, setIncSev] = useState("maintenance");

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      const res = await fetchPrivacyOverview(token);
      setBreaches(res.breaches ?? []);
      setDsars(res.dsar_requests ?? []);
      setHolds(res.legal_holds ?? []);
      setIncidents(res.incidents ?? []);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load Privacy & Incident portal");
    }
  }, [token]);

  useEffect(() => {
    void load();
  }, [load]);

  function handleErr(e: unknown) {
    if (e instanceof StepUpMFARequiredError) {
      onStepUpRequired();
      return;
    }
    setErr(e instanceof Error ? e.message : "Compliance action failed");
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold text-zinc-100">UU PDP 3×24h Breach War Room, DSAR, Legal Hold &amp; Status Publisher</h2>
        <p className="text-xs text-zinc-400">
          Indonesia Law No. 27/2022 (UU PDP Art. 46) 72-hour breach countdown + Komdigi/BSSN drafts, SHA-256 DSAR Erasure Certificates, PSE Komdigi Legal Holds, and live Console Status Banner publisher.
        </p>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {/* 1. UU PDP Article 46: 3x24 Hour Breach War Room */}
      <section className="rounded-xl border border-rose-500/30 bg-rose-500/5 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-rose-300">
          UU PDP Article 46 — 3×24 Hour (72h) Data Breach War Room ({breaches.length})
        </h3>
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            setErr(null);
            try {
              const br = await declareUUPDPBreach(token, {
                title: brTitle,
                severity: brSev,
                affected_workspaces: brWs.split(",").map((s) => s.trim()).filter(Boolean),
                exposed_data_types: ["email_address", "recipient_metadata"],
                summary: brSummary,
                mitigation_steps: brMitigation,
              });
              setExpandedBreach(br.id);
              setNotice(`Declared breach ${br.id}. 72-hour statutory deadline: ${br.statutory_deadline}`);
              await load();
              onNavRefresh();
            } catch (ex) {
              handleErr(ex);
            }
          }}
          className="mb-4 grid gap-2 text-xs md:grid-cols-3"
        >
          <input value={brTitle} onChange={(e) => setBrTitle(e.target.value)} placeholder="Incident Title" className="rounded border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100" />
          <input value={brWs} onChange={(e) => setBrWs(e.target.value)} placeholder="Affected workspaces" className="rounded border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100" />
          <select value={brSev} onChange={(e) => setBrSev(e.target.value)} className="rounded border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100">
            <option value="critical">CRITICAL (Public + Komdigi + BSSN)</option>
            <option value="high">HIGH (Data Subjects + Komdigi)</option>
          </select>
          <input value={brSummary} onChange={(e) => setBrSummary(e.target.value)} placeholder="Breach summary" className="rounded border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100 md:col-span-3" />
          <input value={brMitigation} onChange={(e) => setBrMitigation(e.target.value)} placeholder="Containment & mitigation steps" className="rounded border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100 md:col-span-2" />
          <button type="submit" className="rounded-lg bg-rose-500 font-semibold text-zinc-950 hover:bg-rose-400">
            Start 72h Countdown &amp; Generate Notices (MFA)
          </button>
        </form>

        <div className="space-y-3 text-xs">
          {breaches.map((b) => (
            <div key={b.id} className="rounded-lg border border-zinc-800 bg-zinc-950 p-4">
              <div className="flex flex-wrap items-center justify-between gap-2 font-mono">
                <div>
                  <span className="font-semibold text-zinc-100">{b.title}</span>
                  <span className="ml-2 rounded bg-rose-500/20 px-1.5 py-0.5 text-[10px] text-rose-300">
                    Deadline 72h: {b.statutory_deadline.slice(0, 16)}Z
                  </span>
                  <span className="ml-2 rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-amber-300">{b.status}</span>
                </div>
                <div className="flex flex-wrap gap-1.5 text-[11px]">
                  <button
                    type="button"
                    onClick={() => setExpandedBreach(expandedBreach === b.id ? null : b.id)}
                    className="rounded border border-sky-500/40 px-2.5 py-1 text-sky-300"
                  >
                    {expandedBreach === b.id ? "Hide Drafts" : "Bilingual Notices (ID/EN)"}
                  </button>
                  <button
                    type="button"
                    onClick={async () => {
                      try {
                        await updateBreachMilestones(token, b.id, {
                          notified_subjects: true,
                          notified_komdigi: true,
                          notified_bssn: true,
                          status: "notified",
                        });
                        setNotice(`Marked statutory notifications sent for ${b.id}.`);
                        await load();
                        onNavRefresh();
                      } catch (ex) {
                        handleErr(ex);
                      }
                    }}
                    className="rounded bg-emerald-500 px-2.5 py-1 font-semibold text-zinc-950"
                  >
                    Mark Komdigi + Subjects Notified
                  </button>
                </div>
              </div>
              {expandedBreach === b.id && (
                <div className="mt-3 space-y-2 font-mono text-[11px]">
                  <div className="rounded border border-zinc-800 bg-zinc-900 p-2.5 text-zinc-200">
                    <div className="text-emerald-400">1. Pemberitahuan Subjek Data (Bahasa Indonesia):</div>
                    <p className="mt-1 whitespace-pre-wrap">{b.notice_data_subject_id}</p>
                  </div>
                  <div className="rounded border border-zinc-800 bg-zinc-900 p-2.5 text-zinc-200">
                    <div className="text-amber-300">2. Laporan Komdigi / Otoritas PDP &amp; BSSN:</div>
                    <p className="mt-1 whitespace-pre-wrap">{b.notice_regulator_id}</p>
                  </div>
                  <div className="rounded border border-zinc-800 bg-zinc-900 p-2.5 text-zinc-200">
                    <div className="text-sky-300">3. Enterprise Customer Data Controller DPA Notice (EN):</div>
                    <p className="mt-1 whitespace-pre-wrap">{b.notice_controller_en}</p>
                  </div>
                </div>
              )}
            </div>
          ))}
        </div>
      </section>

      <div className="grid gap-6 lg:grid-cols-2">
        {/* 2. DSAR Queue & SHA-256 Erasure Certificates */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            DSAR Queue &amp; SHA-256 Certificates ({dsars.length})
          </h3>
          <form
            onSubmit={async (e) => {
              e.preventDefault();
              setErr(null);
              try {
                await createDSARRequest(token, {
                  workspace_id: dsarWs,
                  subject_email: dsarEmail,
                  request_type: dsarType,
                  regime: dsarRegime,
                });
                setNotice(`Logged ${dsarRegime} ${dsarType} DSAR for ${dsarEmail}.`);
                await load();
              } catch (ex) {
                handleErr(ex);
              }
            }}
            className="mb-4 grid grid-cols-2 gap-2 text-xs"
          >
            <input value={dsarWs} onChange={(e) => setDsarWs(e.target.value)} placeholder="workspace_id" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            <input value={dsarEmail} onChange={(e) => setDsarEmail(e.target.value)} placeholder="subject@email" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            <select value={dsarType} onChange={(e) => setDsarType(e.target.value)} className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100">
              <option value="erasure">erasure (Right to be Forgotten)</option>
              <option value="access">access (Data Export)</option>
              <option value="portability">portability</option>
            </select>
            <select value={dsarRegime} onChange={(e) => setDsarRegime(e.target.value)} className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100">
              <option value="UU_PDP">UU_PDP (Indonesia)</option>
              <option value="GDPR">GDPR (EU)</option>
            </select>
            <button type="submit" className="col-span-2 rounded bg-emerald-500 py-1.5 font-medium text-zinc-950">
              Log DSAR Request
            </button>
          </form>

          <div className="space-y-2 font-mono text-[11px]">
            {dsars.map((d) => (
              <div key={d.id} className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
                <div className="flex items-center justify-between gap-2">
                  <div>
                    <span className="font-semibold text-zinc-100">{d.subject_email}</span>
                    <span className="ml-2 text-zinc-500">({d.workspace_id} · {d.regime}/{d.request_type})</span>
                  </div>
                  {d.status !== "fulfilled" ? (
                    <button
                      type="button"
                      onClick={async () => {
                        setErr(null);
                        try {
                          const res = await fulfillDSARRequest(token, d.id);
                          setNotice(`Fulfilled DSAR ${d.id}. Certificate: ${res.certificate_id}`);
                          await load();
                        } catch (ex) {
                          handleErr(ex);
                        }
                      }}
                      className="rounded border border-emerald-500/40 px-2 py-0.5 text-emerald-300"
                    >
                      Execute &amp; Certify (MFA)
                    </button>
                  ) : (
                    <span className="rounded bg-emerald-500/20 px-1.5 py-0.5 text-emerald-300">CERTIFIED</span>
                  )}
                </div>
                {d.certificate_id && (
                  <div className="mt-1 break-all text-[10px] text-emerald-400">
                    {d.certificate_id} · SHA-256: {d.erasure_proof_sha256}
                  </div>
                )}
              </div>
            ))}
          </div>
        </section>

        {/* 3. PSE Komdigi Legal Hold Vault */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            PSE Komdigi &amp; Legal Hold Vault ({holds.length})
          </h3>
          <form
            onSubmit={async (e) => {
              e.preventDefault();
              setErr(null);
              try {
                await createLegalHold(token, {
                  workspace_id: holdWs,
                  authority: holdAuth,
                  reference_code: holdRef,
                  reason: holdReason,
                });
                setNotice(`Placed Legal Hold on ${holdWs} (blocks automated DSAR deletion).`);
                await load();
              } catch (ex) {
                handleErr(ex);
              }
            }}
            className="mb-4 grid grid-cols-2 gap-2 text-xs"
          >
            <input value={holdWs} onChange={(e) => setHoldWs(e.target.value)} placeholder="workspace_id" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            <input value={holdAuth} onChange={(e) => setHoldAuth(e.target.value)} placeholder="Authority (PSE Komdigi/BSSN)" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
            <input value={holdRef} onChange={(e) => setHoldRef(e.target.value)} placeholder="Order / Case Ref" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            <input value={holdReason} onChange={(e) => setHoldReason(e.target.value)} placeholder="Preservation reason" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
            <button type="submit" className="col-span-2 rounded bg-amber-400 py-1.5 font-medium text-zinc-950">
              Place Legal Hold (Step-Up MFA)
            </button>
          </form>

          <div className="space-y-2 font-mono text-[11px]">
            {holds.map((h) => (
              <div key={h.id} className="flex items-center justify-between rounded-lg border border-zinc-800 bg-zinc-950 p-2.5">
                <div>
                  <span className="font-semibold text-zinc-100">{h.workspace_id}</span>
                  <span className="ml-2 text-amber-300">{h.authority} [{h.reference_code}]</span>
                  <div className="text-zinc-500">{h.reason}</div>
                </div>
                {h.active ? (
                  <button
                    type="button"
                    onClick={async () => {
                      try {
                        await liftLegalHold(token, h.id);
                        setNotice(`Lifted Legal Hold ${h.id}.`);
                        await load();
                      } catch (ex) {
                        handleErr(ex);
                      }
                    }}
                    className="rounded border border-rose-500/40 px-2 py-0.5 text-rose-300"
                  >
                    Lift Hold (MFA)
                  </button>
                ) : (
                  <span className="text-zinc-500">LIFTED</span>
                )}
              </div>
            ))}
          </div>
        </section>
      </div>

      {/* 4. Public Status Page & Customer Console Banner Publisher */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Public Status Page &amp; Customer Console Incident Banner Publisher (GET /v1/status)
        </h3>
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            setErr(null);
            try {
              await publishStatusIncident(token, {
                title: incTitle,
                message: incMsg,
                severity: incSev,
                affected_components: ["kumomta_jkt", "ingest_api"],
              });
              setNotice("Published live incident banner to /v1/status and customer console.");
              await load();
              onNavRefresh();
            } catch (ex) {
              handleErr(ex);
            }
          }}
          className="mb-4 grid gap-2 text-xs md:grid-cols-4"
        >
          <input value={incTitle} onChange={(e) => setIncTitle(e.target.value)} placeholder="Banner Title" className="rounded border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100" />
          <input value={incMsg} onChange={(e) => setIncMsg(e.target.value)} placeholder="Customer-facing status message" className="rounded border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100 md:col-span-2" />
          <div className="flex gap-2">
            <select value={incSev} onChange={(e) => setIncSev(e.target.value)} className="flex-1 rounded border border-zinc-800 bg-zinc-950 px-2 py-2 font-mono text-zinc-100">
              <option value="maintenance">maintenance</option>
              <option value="degraded">degraded</option>
              <option value="major_outage">major_outage</option>
            </select>
            <button type="submit" className="rounded bg-sky-500 px-3 font-medium text-zinc-950">Publish</button>
          </div>
        </form>

        <div className="space-y-2 font-mono text-[11px]">
          {incidents.map((inc) => (
            <div key={inc.id} className="flex items-center justify-between rounded-lg border border-zinc-800 bg-zinc-950 p-3">
              <div>
                <span className="font-semibold text-zinc-100">{inc.title}</span>
                <span className={`ml-2 rounded px-1.5 py-0.5 text-[10px] ${inc.active ? "bg-amber-500/20 text-amber-300" : "bg-zinc-800 text-zinc-500"}`}>
                  {inc.active ? `LIVE (${inc.severity})` : "RESOLVED"}
                </span>
                <div className="text-zinc-400">{inc.message}</div>
              </div>
              {inc.active && (
                <button
                  type="button"
                  onClick={async () => {
                    try {
                      await resolveStatusIncident(token, inc.id);
                      setNotice(`Resolved incident ${inc.id}; public status cleared.`);
                      await load();
                      onNavRefresh();
                    } catch (ex) {
                      handleErr(ex);
                    }
                  }}
                  className="rounded border border-emerald-500/40 px-2.5 py-1 text-emerald-300"
                >
                  Resolve Banner
                </button>
              )}
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}
