"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { IS_DEV_AUTH_ENABLED } from "@/lib/api";
import { useI18n } from "@/lib/i18n";
import {
  CustomerUserProfile,
  fetchOnboarding,
  fetchWorkspaceTeam,
  inviteTeamMember,
  OnboardingChecklist,
  removeTeamMember,
  TeamMemberItem,
  updateTeamMemberRole,
  userConfirmMFA,
  userEnableMFA,
  userLogin,
  userRegister,
} from "@/lib/customerPortalApi";

export function TeamOnboardingTab({
  apiKey,
  currentUser: externalUser,
  onSessionTokenChange,
  onLogout,
}: {
  apiKey: string;
  currentUser?: CustomerUserProfile | null;
  onSessionTokenChange: (token: string, user: CustomerUserProfile | null) => void;
  onLogout?: () => void;
}) {
  const { t } = useI18n();
  const [onboarding, setOnboarding] = useState<OnboardingChecklist | null>(null);
  const [members, setMembers] = useState<TeamMemberItem[]>([]);
  const [roleScopes, setRoleScopes] = useState<Record<string, string[]>>({});
  const [localUser, setLocalUser] = useState<CustomerUserProfile | null>(externalUser ?? null);
  const currentUser = externalUser !== undefined ? externalUser : localUser;
  const setCurrentUser = setLocalUser;

  // Login / Register state
  const [authMode, setAuthMode] = useState<"login" | "register">("login");
  const [email, setEmail] = useState(IS_DEV_AUTH_ENABLED ? "dev@acme.co.id" : "");
  const [password, setPassword] = useState(IS_DEV_AUTH_ENABLED ? "SendItUser#2026" : "");
  const [loginTotp, setLoginTotp] = useState("");
  const [fullName, setFullName] = useState("");
  const [wsName, setWsName] = useState("");
  const [mfaSetup, setMfaSetup] = useState<{ secret: string; uri: string } | null>(null);
  const [confirmTotp, setConfirmTotp] = useState("");

  // Invite Teammate state
  const [invEmail, setInvEmail] = useState("eng@acme.co.id");
  const [invName, setInvName] = useState("Rian Engineer");
  const [invRole, setInvRole] = useState("developer");

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    if (!apiKey.trim()) return;
    setErr(null);
    try {
      const [onbRes, teamRes] = await Promise.all([
        fetchOnboarding(apiKey),
        fetchWorkspaceTeam(apiKey),
      ]);
      setOnboarding(onbRes);
      setMembers(teamRes.items ?? []);
      setRoleScopes(teamRes.role_scopes ?? {});
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load Workspace Team & Onboarding");
    }
  }, [apiKey]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onAuthSubmit(e: React.FormEvent) {
    e.preventDefault();
    setErr(null);
    setNotice(null);
    try {
      if (authMode === "login") {
        const res = await userLogin({
          email: email.trim(),
          password,
          ...(loginTotp.trim() ? { totp_code: loginTotp.trim() } : {}),
        });
        setCurrentUser(res.user);
        setOnboarding(res.onboarding);
        setLoginTotp("");
        onSessionTokenChange(res.token, res.user);
        setNotice(`Signed in as ${res.user.full_name} (${res.user.role} @ ${res.user.workspace_id}). Console now authenticated with signed session!`);
      } else {
        const res = await userRegister({ email, full_name: fullName, password, workspace_name: wsName });
        setCurrentUser(res.user);
        setOnboarding(res.onboarding);
        onSessionTokenChange(res.token, res.user);
        setNotice(`Registered workspace ${res.user.workspace_id} as Owner.`);
      }
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Authentication failed");
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold text-zinc-100">Account Auth, Guided Onboarding &amp; Workspace Team RBAC</h2>
        <p className="text-xs text-zinc-400">
          Sign in or register a customer workspace (PBKDF2 + TOTP MFA), track your 4-step launch checklist, and invite teammates with granular RBAC roles.
        </p>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {/* Guided 4-Step First-Email Onboarding Checklist */}
      {onboarding && (
        <section className="rounded-xl border border-emerald-500/30 bg-emerald-500/5 p-5">
          <div className="mb-3 flex items-center justify-between">
            <h3 className="text-sm font-semibold uppercase tracking-wider text-emerald-300">
              Guided First-Email Onboarding ({onboarding.completed}/{onboarding.total} · {onboarding.progress_pct}%)
            </h3>
            <span className="font-mono text-xs text-zinc-400">Workspace: {onboarding.workspace_id}</span>
          </div>
          <div className="mb-4 h-2 w-full overflow-hidden rounded-full bg-zinc-800">
            <div className="h-full bg-emerald-400 transition-all" style={{ width: `${onboarding.progress_pct}%` }} />
          </div>
          <div className="grid gap-2 text-xs sm:grid-cols-2">
            {onboarding.steps.map((st) => {
              const stepHref =
                st.key === "sandbox_email_sent"
                  ? "/console/sandbox-inbox"
                  : st.key === "domain_onboarded"
                    ? "/console/domains"
                    : st.key === "live_email_sent"
                      ? "/console"
                      : "/console/team";
              return (
                <Link
                  key={st.key}
                  href={stepHref}
                  className={`flex items-center justify-between gap-2 rounded-lg border px-3 py-2 font-mono transition ${
                    st.done
                      ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-200 hover:bg-emerald-500/15"
                      : "border-zinc-800 bg-zinc-950 text-zinc-400 hover:border-emerald-500/40 hover:text-zinc-200"
                  }`}
                >
                  <span className="flex items-center gap-2">
                    <span>{st.done ? "✓" : "○"}</span>
                    <span>{st.label}</span>
                  </span>
                  <span className="text-[10px] text-zinc-500">→</span>
                </Link>
              );
            })}
          </div>
        </section>
      )}

      <div className="grid gap-6 lg:grid-cols-2">
        {/* Customer Portal Login / Register / TOTP MFA */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <div className="mb-3 flex items-center justify-between">
            <h3 className="text-sm font-semibold uppercase tracking-wider text-zinc-300">
              Customer Portal Session &amp; TOTP MFA
            </h3>
            <div className="flex gap-1 font-mono text-[11px]">
              <button type="button" onClick={() => setAuthMode("login")} className={`rounded border px-2 py-0.5 ${authMode === "login" ? "border-emerald-500 text-emerald-300" : "border-zinc-800 text-zinc-400"}`}>Sign In</button>
              <button type="button" onClick={() => setAuthMode("register")} className={`rounded border px-2 py-0.5 ${authMode === "register" ? "border-emerald-500 text-emerald-300" : "border-zinc-800 text-zinc-400"}`}>Register</button>
            </div>
          </div>

          {IS_DEV_AUTH_ENABLED && authMode === "login" && (
            <div className="mb-3 flex flex-wrap gap-1.5 font-mono text-[10px]">
              {[
                { label: "Owner (dev@acme.co.id)", e: "dev@acme.co.id" },
                { label: "Marketer", e: "marketer@acme.co.id" },
                { label: "Read-Only", e: "viewer@acme.co.id" },
              ].map((p) => (
                <button
                  key={p.e}
                  type="button"
                  onClick={() => {
                    setEmail(p.e);
                    setPassword("SendItUser#2026");
                  }}
                  className="rounded border border-zinc-800 bg-zinc-950 px-2 py-1 text-zinc-300 hover:border-emerald-500"
                >
                  {p.label}
                </button>
              ))}
            </div>
          )}

          <form onSubmit={onAuthSubmit} className="space-y-2.5 text-xs">
            {authMode === "register" && (
              <div className="grid grid-cols-2 gap-2">
                <input value={fullName} onChange={(e) => setFullName(e.target.value)} placeholder="Full Name" className="rounded border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100" />
                <input value={wsName} onChange={(e) => setWsName(e.target.value)} placeholder="Workspace Name" className="rounded border border-zinc-800 bg-zinc-950 px-3 py-2 text-zinc-100" />
              </div>
            )}
            <input value={email} onChange={(e) => setEmail(e.target.value)} placeholder="Email" className="w-full rounded border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100" />
            <input type="password" value={password} onChange={(e) => setPassword(e.target.value)} placeholder="Password (min 8 chars)" className="w-full rounded border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100" />
            {authMode === "login" && (
              <input
                value={loginTotp}
                onChange={(e) => setLoginTotp(e.target.value)}
                placeholder="6-digit TOTP Code (required if MFA enabled)"
                maxLength={6}
                inputMode="numeric"
                className="w-full rounded border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono tracking-widest text-zinc-100"
              />
            )}
            <button type="submit" className="w-full rounded-lg bg-emerald-500 py-2 font-semibold text-zinc-950 hover:bg-emerald-400">
              {authMode === "login" ? "Sign In & Switch Console Session" : "Create New Workspace & Sign In"}
            </button>
          </form>

          {currentUser && (
            <div className="mt-4 space-y-2 rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-[11px]">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <span className="text-emerald-300">
                  {t("Active Session:", "Sesi Aktif:")} {currentUser.email} ({currentUser.role})
                </span>
                <div className="flex items-center gap-2">
                  <span className={currentUser.mfa_enabled ? "text-emerald-400" : "text-amber-300"}>
                    MFA: {currentUser.mfa_enabled ? t("ACTIVE", "AKTIF") : t("OFF", "NONAKTIF")}
                  </span>
                  {onLogout && (
                    <button
                      type="button"
                      onClick={onLogout}
                      className="rounded border border-rose-500/40 px-2 py-0.5 text-rose-300 hover:bg-rose-500/10"
                    >
                      {t("Sign Out", "Keluar")}
                    </button>
                  )}
                </div>
              </div>
              {!currentUser.mfa_enabled && !mfaSetup && (
                <button
                  type="button"
                  onClick={async () => {
                    setErr(null);
                    try {
                      const res = await userEnableMFA(apiKey);
                      setMfaSetup({ secret: res.totp_secret, uri: res.otpauth_uri });
                      setNotice("Add the secret or otpauth URI to your authenticator app, then enter a 6-digit code below to activate MFA.");
                    } catch (ex) {
                      setErr(ex instanceof Error ? ex.message : "Could not initialize MFA");
                    }
                  }}
                  className="rounded border border-sky-500/40 px-2.5 py-1 text-sky-300"
                >
                  Begin TOTP MFA Enrollment
                </button>
              )}
              {mfaSetup && (
                <div className="space-y-2 rounded border border-amber-500/30 bg-amber-500/5 p-2.5">
                  <div className="text-amber-300">TOTP Secret: {mfaSetup.secret}</div>
                  <div className="break-all text-[10px] text-zinc-400">URI: {mfaSetup.uri}</div>
                  <div className="flex gap-2">
                    <input
                      value={confirmTotp}
                      onChange={(e) => setConfirmTotp(e.target.value)}
                      placeholder="Enter 6-digit code"
                      maxLength={6}
                      inputMode="numeric"
                      className="flex-1 rounded border border-zinc-700 bg-zinc-900 px-2.5 py-1 font-mono tracking-widest text-zinc-100"
                    />
                    <button
                      type="button"
                      onClick={async () => {
                        setErr(null);
                        try {
                          await userConfirmMFA(apiKey, confirmTotp.trim());
                          setCurrentUser({ ...currentUser, mfa_enabled: true });
                          setMfaSetup(null);
                          setConfirmTotp("");
                          setNotice("RFC 6238 TOTP MFA verified and activated on your account.");
                        } catch (ex) {
                          setErr(ex instanceof Error ? ex.message : "TOTP confirmation failed");
                        }
                      }}
                      className="rounded bg-emerald-500 px-3 py-1 font-semibold text-zinc-950"
                    >
                      Verify &amp; Activate
                    </button>
                  </div>
                </div>
              )}
            </div>
          )}
        </section>

        {/* Workspace Team RBAC */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Workspace Team RBAC ({members.length} members)
          </h3>
          <div className="mb-4 space-y-2 font-mono text-[11px]">
            {members.map((m) => (
              <div key={m.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-950 p-2.5">
                <div>
                  <span className="font-semibold text-zinc-100">{m.full_name || m.email}</span>
                  <div className="text-zinc-500">{m.email} · {m.status}</div>
                </div>
                <div className="flex items-center gap-1.5">
                  <select
                    value={m.role}
                    onChange={async (e) => {
                      try {
                        await updateTeamMemberRole(apiKey, m.id, e.target.value);
                        setNotice(`Updated ${m.email} role to ${e.target.value}.`);
                        await load();
                      } catch (ex) {
                        setErr(ex instanceof Error ? ex.message : "Role update failed");
                      }
                    }}
                    className="rounded border border-zinc-700 bg-zinc-900 px-2 py-0.5 text-zinc-200"
                  >
                    {Object.keys(roleScopes).map((r) => (
                      <option key={r} value={r}>{r}</option>
                    ))}
                  </select>
                  {m.role !== "owner" && (
                    <button
                      type="button"
                      onClick={async () => {
                        try {
                          await removeTeamMember(apiKey, m.id);
                          setNotice(`Removed ${m.email} from workspace.`);
                          await load();
                        } catch (ex) {
                          setErr(ex instanceof Error ? ex.message : "Remove failed");
                        }
                      }}
                      className="rounded border border-rose-500/40 px-2 py-0.5 text-rose-300"
                    >
                      Remove
                    </button>
                  )}
                </div>
              </div>
            ))}
          </div>

          <form
            onSubmit={async (e) => {
              e.preventDefault();
              setErr(null);
              try {
                await inviteTeamMember(apiKey, { email: invEmail, full_name: invName, role: invRole });
                setNotice(`Invited ${invEmail} as ${invRole}.`);
                await load();
              } catch (ex) {
                setErr(ex instanceof Error ? ex.message : "Invite failed");
              }
            }}
            className="grid grid-cols-3 gap-2 border-t border-zinc-800 pt-3 text-xs"
          >
            <input value={invEmail} onChange={(e) => setInvEmail(e.target.value)} placeholder="teammate@co.id" className="rounded border border-zinc-800 bg-zinc-950 px-2 py-1.5 font-mono text-zinc-100" />
            <input value={invName} onChange={(e) => setInvName(e.target.value)} placeholder="Full Name" className="rounded border border-zinc-800 bg-zinc-950 px-2 py-1.5 text-zinc-100" />
            <select value={invRole} onChange={(e) => setInvRole(e.target.value)} className="rounded border border-zinc-800 bg-zinc-950 px-2 py-1.5 font-mono text-zinc-100">
              {["admin", "developer", "marketer", "billing", "readonly"].map((r) => (
                <option key={r} value={r}>{r}</option>
              ))}
            </select>
            <button type="submit" className="col-span-3 rounded bg-emerald-500 py-1.5 font-medium text-zinc-950">
              Invite Teammate
            </button>
          </form>
        </section>
      </div>
    </div>
  );
}
