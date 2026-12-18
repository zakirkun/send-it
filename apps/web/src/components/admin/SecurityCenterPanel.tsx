"use client";

import { useCallback, useEffect, useState } from "react";
import {
  AdminSecurityPolicy,
  AdminSession,
  fetchPlatformAuditLogs,
  getAdminSecurityPolicy,
  ImpersonationRecord,
  impersonateTenant,
  listAdminPasskeys,
  listAdminSessions,
  listImpersonations,
  PasskeyCredentialItem,
  registerAdminPasskey,
  revokeAdminPasskey,
  revokeAdminSession,
  StepUpMFARequiredError,
  updateAdminSecurityPolicy,
  verifyAdminAuditLogs,
} from "@/lib/adminApi";

export function SecurityCenterPanel({
  token,
  mode,
  onStepUpRequired,
}: {
  token: string;
  mode: "security" | "tenants" | "audit";
  onStepUpRequired: () => void;
}) {
  const [sessions, setSessions] = useState<AdminSession[]>([]);
  const [passkeys, setPasskeys] = useState<PasskeyCredentialItem[]>([]);
  const [pkLabel, setPkLabel] = useState("YubiKey 5C NFC / Touch ID");
  const [policy, setPolicy] = useState<AdminSecurityPolicy | null>(null);
  const [cidrText, setCidrText] = useState("");
  const [impersonations, setImpersonations] = useState<ImpersonationRecord[]>([]);
  const [audits, setAudits] = useState<{
    chain_valid: boolean;
    count: number;
    items: Array<{ sequence: number; actor: string; action: string; resource: string; detail: string; entry_hash: string }>;
  } | null>(null);

  const [impWS, setImpWS] = useState("ws_dev_default");
  const [impTicket, setImpTicket] = useState("ZD-2026-441");
  const [impReason, setImpReason] = useState("Troubleshoot customer DKIM/DMARC alignment");
  const [impReadOnly, setImpReadOnly] = useState(true);
  const [impResult, setImpResult] = useState<{ token: string; warning: string } | null>(null);

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      if (mode === "security") {
        const [sRes, pRes, pkRes] = await Promise.all([
          listAdminSessions(token),
          getAdminSecurityPolicy(token),
          listAdminPasskeys(token),
        ]);
        setSessions(sRes.items ?? []);
        setPolicy(pRes);
        setPasskeys(pkRes.items ?? []);
        setCidrText((pRes.admin_ip_allowlist_cidrs ?? []).join(", "));
      } else if (mode === "tenants") {
        const iRes = await listImpersonations(token);
        setImpersonations(iRes.items ?? []);
      } else {
        const aRes = await fetchPlatformAuditLogs(token);
        setAudits(aRes);
      }
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load panel");
    }
  }, [token, mode]);

  useEffect(() => {
    void load();
  }, [load]);

  function handleErr(e: unknown) {
    if (e instanceof StepUpMFARequiredError) {
      onStepUpRequired();
      return;
    }
    setErr(e instanceof Error ? e.message : "Operation failed");
  }

  return (
    <div className="space-y-6">
      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {mode === "security" && (
        <>
          {policy && (
            <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
              <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
                Zero-Trust Admin Security Policy &amp; Global IP Allowlist
              </h3>
              <div className="space-y-3 text-xs">
                <div className="flex flex-wrap gap-6 text-zinc-300">
                  <label className="flex items-center gap-2">
                    <input
                      type="checkbox"
                      checked={policy.require_mfa_for_login}
                      onChange={(e) => setPolicy({ ...policy, require_mfa_for_login: e.target.checked })}
                    />
                    Enforce RFC 6238 TOTP MFA on Login
                  </label>
                  <label className="flex items-center gap-2">
                    <input
                      type="checkbox"
                      checked={policy.require_step_up_mfa}
                      onChange={(e) => setPolicy({ ...policy, require_step_up_mfa: e.target.checked })}
                    />
                    Enforce Step-Up MFA for Sensitive Actions ({policy.step_up_window_minutes}m window)
                  </label>
                </div>
                <label className="block text-zinc-400">
                  Global Admin IP / CIDR Allowlist (comma-separated, leave blank for dev)
                  <input
                    value={cidrText}
                    onChange={(e) => setCidrText(e.target.value)}
                    placeholder="e.g. 127.0.0.1/32, 10.20.0.0/16"
                    className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
                  />
                </label>
                <button
                  type="button"
                  onClick={async () => {
                    try {
                      const cidrs = cidrText.split(",").map((s) => s.trim()).filter(Boolean);
                      await updateAdminSecurityPolicy(token, { ...policy, admin_ip_allowlist_cidrs: cidrs });
                      setNotice("Global Admin Security Policy saved and SHA-256 audited.");
                      await load();
                    } catch (ex) {
                      handleErr(ex);
                    }
                  }}
                  className="rounded-lg bg-emerald-500 px-4 py-1.5 font-medium text-zinc-950 hover:bg-emerald-400"
                >
                  Save Security Policy
                </button>
              </div>
            </section>
          )}

          <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
            <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
              Active &amp; Revocable Admin Sessions ({sessions.length})
            </h3>
            <div className="space-y-2 font-mono text-xs">
              {sessions.map((s) => (
                <div
                  key={s.id}
                  className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-950 px-3.5 py-2.5"
                >
                  <div>
                    <span className="text-zinc-100">{s.admin_email}</span>{" "}
                    <span className="text-zinc-500">· IP: {s.ip_address}</span>{" "}
                    {s.mfa_verified && (
                      <span className="ml-1 rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] text-emerald-300">
                        MFA OK
                      </span>
                    )}
                    {s.revoked && (
                      <span className="ml-1 rounded bg-rose-500/20 px-1.5 py-0.5 text-[10px] text-rose-300">
                        REVOKED
                      </span>
                    )}
                  </div>
                  {!s.revoked && (
                    <button
                      type="button"
                      onClick={async () => {
                        try {
                          await revokeAdminSession(token, s.id);
                          setNotice(`Revoked session ${s.id}`);
                          await load();
                        } catch (ex) {
                          handleErr(ex);
                        }
                      }}
                      className="rounded border border-rose-500/40 bg-rose-500/15 px-2.5 py-1 text-[11px] text-rose-300"
                    >
                      Force Revoke
                    </button>
                  )}
                </div>
              ))}
            </div>
          </section>

          <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
            <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
              FIDO2 / WebAuthn Hardware Passkeys ({passkeys.length})
            </h3>
            <div className="mb-3 flex gap-2 text-xs">
              <input
                value={pkLabel}
                onChange={(e) => setPkLabel(e.target.value)}
                placeholder="Hardware key label (e.g. YubiKey 5C)"
                className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-zinc-100"
              />
              <button
                type="button"
                onClick={async () => {
                  try {
                    await registerAdminPasskey(token, { label: pkLabel, transports: ["usb", "nfc"] });
                    setNotice(`Enrolled FIDO2 Passkey "${pkLabel}" and logged to SHA-256 audit chain.`);
                    await load();
                  } catch (ex) {
                    handleErr(ex);
                  }
                }}
                className="rounded-lg bg-emerald-500 px-3.5 py-1.5 font-medium text-zinc-950 hover:bg-emerald-400"
              >
                Enroll Passkey (MFA)
              </button>
            </div>
            <div className="space-y-1.5 font-mono text-[11px]">
              {passkeys.map((pk) => (
                <div key={pk.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2">
                  <div>
                    <span className="font-semibold text-zinc-100">{pk.label}</span>
                    <span className="ml-2 text-zinc-500">{pk.admin_email} · {pk.transports.join("/")}</span>
                    <div className="text-[10px] text-zinc-500">{pk.public_key_fingerprint}</div>
                  </div>
                  {pk.revoked ? (
                    <span className="rounded bg-rose-500/20 px-1.5 py-0.5 text-rose-300">REVOKED</span>
                  ) : (
                    <button
                      type="button"
                      onClick={async () => {
                        try {
                          await revokeAdminPasskey(token, pk.id);
                          setNotice(`Revoked FIDO2 Passkey ${pk.id}.`);
                          await load();
                        } catch (ex) {
                          handleErr(ex);
                        }
                      }}
                      className="rounded border border-rose-500/40 px-2.5 py-0.5 text-rose-300"
                    >
                      Revoke (MFA)
                    </button>
                  )}
                </div>
              ))}
            </div>
          </section>
        </>
      )}

      {mode === "tenants" && (
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Controlled Just-In-Time (JIT) Tenant Impersonation (15m TTL · Dual SHA-256 Audited)
          </h3>
          <div className="grid grid-cols-1 gap-2 text-xs sm:grid-cols-4">
            <input
              value={impWS}
              onChange={(e) => setImpWS(e.target.value)}
              placeholder="Target Workspace ID"
              className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
            />
            <input
              value={impTicket}
              onChange={(e) => setImpTicket(e.target.value)}
              placeholder="Ticket Ref (e.g. ZD-9042)"
              className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
            />
            <input
              value={impReason}
              onChange={(e) => setImpReason(e.target.value)}
              placeholder="Mandatory Investigation Reason"
              className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100 sm:col-span-2"
            />
          </div>
          <div className="mt-3 flex flex-wrap items-center gap-4 text-xs">
            <label className="flex items-center gap-2 text-zinc-300">
              <input type="checkbox" checked={impReadOnly} onChange={(e) => setImpReadOnly(e.target.checked)} />
              Read-Only Ghost Session (recommended)
            </label>
            <button
              type="button"
              onClick={async () => {
                try {
                  const res = await impersonateTenant(token, impWS, {
                    ticket_ref: impTicket,
                    reason: impReason,
                    read_only: impReadOnly,
                  });
                  setImpResult({ token: res.temporary_api_key, warning: res.banner_warning });
                  await load();
                } catch (ex) {
                  handleErr(ex);
                }
              }}
              className="rounded-lg bg-amber-400 px-4 py-1.5 font-medium text-zinc-950 hover:bg-amber-300"
            >
              Launch JIT Impersonation
            </button>
          </div>

          {impResult && (
            <div className="mt-4 rounded-lg border-2 border-rose-500/60 bg-rose-500/15 p-3.5 font-mono text-xs text-rose-200">
              <div className="font-bold">{impResult.warning}</div>
              <div className="mt-1">Temporary Scoped Key: <strong>{impResult.token}</strong></div>
            </div>
          )}

          {impersonations.length > 0 && (
            <div className="mt-4 space-y-2 border-t border-zinc-800 pt-4 font-mono text-xs">
              {impersonations.map((imp) => (
                <div key={imp.id} className="rounded bg-zinc-950 px-3 py-2 text-zinc-300">
                  <span className="text-amber-300">{imp.ticket_ref}</span> · {imp.admin_email} →{" "}
                  <strong>{imp.target_workspace_id}</strong> ({imp.reason})
                </div>
              ))}
            </div>
          )}
        </section>
      )}

      {mode === "audit" && audits && (
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
            <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
              Platform Internal Admin SHA-256 Audit Chain ({audits.count} entries)
            </h3>
            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={async () => {
                  try {
                    const v = await verifyAdminAuditLogs(token);
                    setNotice(
                      v.valid
                        ? `Verified platform SHA-256 audit chain intact across ${v.entries} entries.`
                        : "WARNING: Platform audit chain integrity check FAILED!"
                    );
                  } catch (ex) {
                    handleErr(ex);
                  }
                }}
                className="rounded border border-sky-500/40 px-2.5 py-1 font-mono text-xs text-sky-300 hover:bg-sky-500/10"
              >
                Verify SHA-256 Chain
              </button>
              <span
                className={`rounded px-2.5 py-1 font-mono text-xs ${
                  audits.chain_valid ? "bg-emerald-500/15 text-emerald-300" : "bg-rose-500/20 text-rose-300"
                }`}
              >
                SHA-256 INTEGRITY: {audits.chain_valid ? "VERIFIED INTACT" : "TAMPERED"}
              </span>
            </div>
          </div>
          <div className="space-y-1.5 font-mono text-xs">
            {audits.items.map((a) => (
              <div key={a.sequence} className="flex flex-wrap justify-between gap-2 rounded bg-zinc-950 px-3 py-2">
                <div>
                  <span className="text-zinc-500">#{a.sequence}</span>{" "}
                  <span className="text-emerald-400">{a.action}</span>{" "}
                  <span className="text-zinc-200">by {a.actor}</span>{" "}
                  <span className="text-zinc-400">→ {a.resource} ({a.detail})</span>
                </div>
                <span className="text-[11px] text-zinc-500">sha256:{a.entry_hash.slice(0, 14)}…</span>
              </div>
            ))}
          </div>
        </section>
      )}
    </div>
  );
}
