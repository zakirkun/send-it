"use client";

import { useCallback, useEffect, useState } from "react";
import {
  CustomerUserProfile,
  fetchOnboarding,
  fetchWorkspaceTeam,
  inviteTeamMember,
  OnboardingChecklist,
  removeTeamMember,
  TeamMemberItem,
  updateTeamMemberRole,
  userEnableMFA,
  userLogin,
  userRegister,
} from "@/lib/customerPortalApi";

export function TeamOnboardingTab({
  apiKey,
  onSessionTokenChange,
}: {
  apiKey: string;
  onSessionTokenChange: (token: string, user: CustomerUserProfile | null) => void;
}) {
  const [onboarding, setOnboarding] = useState<OnboardingChecklist | null>(null);
  const [members, setMembers] = useState<TeamMemberItem[]>([]);
  const [roleScopes, setRoleScopes] = useState<Record<string, string[]>>({});
  const [currentUser, setCurrentUser] = useState<CustomerUserProfile | null>(null);

  // Login / Register state
  const [authMode, setAuthMode] = useState<"login" | "register">("login");
  const [email, setEmail] = useState("dev@acme.co.id");
  const [password, setPassword] = useState("SendItUser#2026");
  const [fullName, setFullName] = useState("Rina Founder");
  const [wsName, setWsName] = useState("Startup Nusantara");
  const [mfaSecret, setMfaSecret] = useState<string | null>(null);

  // Invite Teammate state
  const [invEmail, setInvEmail] = useState("eng@acme.co.id");
  const [invName, setInvName] = useState("Rian Engineer");
  const [invRole, setInvRole] = useState("developer");

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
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
        const res = await userLogin({ email, password });
        setCurrentUser(res.user);
        setOnboarding(res.onboarding);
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
            {onboarding.steps.map((st) => (
              <div
                key={st.key}
                className={`flex items-center gap-2 rounded-lg border px-3 py-2 font-mono ${
                  st.done ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-200" : "border-zinc-800 bg-zinc-950 text-zinc-400"
                }`}
              >
                <span>{st.done ? "✓" : "○"}</span>
                <span>{st.label}</span>
              </div>
            ))}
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

          {authMode === "login" && (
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
            <button type="submit" className="w-full rounded-lg bg-emerald-500 py-2 font-semibold text-zinc-950 hover:bg-emerald-400">
              {authMode === "login" ? "Sign In & Switch Console Session" : "Create New Workspace & Sign In"}
            </button>
          </form>

          {currentUser && (
            <div className="mt-4 rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-[11px]">
              <div className="text-emerald-300">Active Session: {currentUser.email} ({currentUser.role})</div>
              <button
                type="button"
                onClick={async () => {
                  try {
                    const res = await userEnableMFA(apiKey);
                    setMfaSecret(res.totp_secret);
                    setNotice("Enabled RFC 6238 TOTP MFA on your customer account.");
                  } catch (ex) {
                    setErr(ex instanceof Error ? ex.message : "Could not enable MFA");
                  }
                }}
                className="mt-2 rounded border border-sky-500/40 px-2.5 py-1 text-sky-300"
              >
                Enable TOTP MFA
              </button>
              {mfaSecret && <div className="mt-2 text-amber-300">TOTP Secret: {mfaSecret}</div>}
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
