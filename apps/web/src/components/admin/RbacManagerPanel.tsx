"use client";

import { useCallback, useEffect, useState } from "react";
import {
  AdminUserProfile,
  createAdminUser,
  createRBACRole,
  deleteRBACRole,
  DynamicRole,
  listAdminUsers,
  listRBACPermissions,
  listRBACRoles,
  PermissionDef,
  StepUpMFARequiredError,
  updateAdminUser,
  updateRBACRole,
} from "@/lib/adminApi";

export function RbacManagerPanel({
  token,
  onNavRefresh,
  onStepUpRequired,
}: {
  token: string;
  onNavRefresh: () => void;
  onStepUpRequired: () => void;
}) {
  const [perms, setPerms] = useState<PermissionDef[]>([]);
  const [roles, setRoles] = useState<DynamicRole[]>([]);
  const [users, setUsers] = useState<AdminUserProfile[]>([]);

  const [roleSlug, setRoleSlug] = useState("");
  const [roleName, setRoleName] = useState("");
  const [selectedPerms, setSelectedPerms] = useState<string[]>(["admin:overview:read", "admin:domains:read"]);

  const [newEmail, setNewEmail] = useState("");
  const [newName, setNewName] = useState("");
  const [newPass, setNewPass] = useState("SendItStaff#2026");
  const [newRoleId, setNewRoleId] = useState("role_support_ro");
  const [createdMFA, setCreatedMFA] = useState<{ email: string; secret: string; uri: string } | null>(null);
  const [denyInputByUser, setDenyInputByUser] = useState<Record<string, string>>({});

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const [pRes, rRes, uRes] = await Promise.all([
        listRBACPermissions(token),
        listRBACRoles(token),
        listAdminUsers(token),
      ]);
      setPerms(pRes.items ?? []);
      setRoles(rRes.items ?? []);
      setUsers(uRes.items ?? []);
      setErr(null);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load RBAC state");
    }
  }, [token]);

  useEffect(() => {
    void load();
  }, [load]);

  function handleActionErr(e: unknown) {
    if (e instanceof StepUpMFARequiredError) {
      onStepUpRequired();
      return;
    }
    setErr(e instanceof Error ? e.message : "RBAC operation failed");
  }

  function toggleSelectedPerm(code: string) {
    setSelectedPerms((prev) =>
      prev.includes(code) ? prev.filter((p) => p !== code) : [...prev, code]
    );
  }

  async function onCreateRole(e: React.FormEvent) {
    e.preventDefault();
    if (!roleSlug.trim() || !roleName.trim()) return;
    setErr(null);
    try {
      await createRBACRole(token, {
        slug: roleSlug.trim(),
        name: roleName.trim(),
        description: "Dynamic custom internal role",
        permissions: selectedPerms,
      });
      setRoleSlug("");
      setRoleName("");
      setNotice("Custom dynamic role created.");
      await load();
      onNavRefresh();
    } catch (ex) {
      handleActionErr(ex);
    }
  }

  async function toggleRolePerm(role: DynamicRole, permCode: string) {
    if (role.slug === "super_admin") return;
    const matchedWildcard = role.permissions.find(
      (g) => g.endsWith(":*") && permCode.startsWith(g.slice(0, -1))
    );
    let next: string[];
    if (role.permissions.includes(permCode)) {
      next = role.permissions.filter((p) => p !== permCode);
    } else if (matchedWildcard) {
      // Expand wildcard into explicit permissions minus the revoked code (S6-12)
      const prefix = matchedWildcard.slice(0, -1);
      const expanded = perms
        .map((p) => p.code)
        .filter((code) => code.startsWith(prefix) && code !== permCode);
      next = Array.from(
        new Set([...role.permissions.filter((p) => p !== matchedWildcard), ...expanded])
      );
    } else {
      next = [...role.permissions, permCode];
    }
    try {
      await updateRBACRole(token, role.id, { permissions: next });
      setNotice(`Updated permissions on role '${role.slug}'.`);
      await load();
      onNavRefresh();
    } catch (ex) {
      handleActionErr(ex);
    }
  }

  async function onCreateAdmin(e: React.FormEvent) {
    e.preventDefault();
    if (!newEmail.trim()) return;
    setErr(null);
    try {
      const res = await createAdminUser(token, {
        email: newEmail.trim(),
        full_name: newName.trim() || newEmail.trim(),
        password: newPass,
        role_ids: [newRoleId],
        deny_permissions: [],
      });
      setCreatedMFA({ email: res.user.email, secret: res.totp_secret, uri: res.otpauth_uri });
      setNewEmail("");
      setNewName("");
      await load();
    } catch (ex) {
      handleActionErr(ex);
    }
  }

  return (
    <div className="space-y-6">
      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {/* Create Custom Dynamic Role */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Create Custom Dynamic Role (Runtime RBAC Matrix)
        </h3>
        <form onSubmit={onCreateRole} className="space-y-3">
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
            <input
              value={roleSlug}
              onChange={(e) => setRoleSlug(e.target.value)}
              placeholder="role_slug (e.g. id_kyb_auditor)"
              className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
            />
            <input
              value={roleName}
              onChange={(e) => setRoleName(e.target.value)}
              placeholder="Display Name (e.g. ID KYB Auditor)"
              className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs text-zinc-100"
            />
            <button
              type="submit"
              className="rounded-lg bg-emerald-500 px-4 py-1.5 text-xs font-medium text-zinc-950 hover:bg-emerald-400"
            >
              Create Dynamic Role
            </button>
          </div>

          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-3">
            {perms.map((p) => (
              <label
                key={p.code}
                className="flex items-start gap-2 rounded-lg border border-zinc-800 bg-zinc-950 p-2 text-xs"
              >
                <input
                  type="checkbox"
                  checked={selectedPerms.includes(p.code)}
                  onChange={() => toggleSelectedPerm(p.code)}
                  className="mt-0.5"
                />
                <span>
                  <span className="font-mono text-zinc-200">{p.code}</span>
                  {p.step_up_mfa && (
                    <span className="ml-1.5 rounded bg-amber-500/20 px-1 text-[10px] text-amber-300">
                      MFA
                    </span>
                  )}
                  <span className="block text-[11px] text-zinc-500">{p.description}</span>
                </span>
              </label>
            ))}
          </div>
        </form>
      </section>

      {/* Active Roles Matrix */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Live Roles ({roles.length}) — Click Any Permission Pill to Toggle
        </h3>
        <div className="space-y-3">
          {roles.map((r) => (
            <div key={r.id} className="rounded-lg border border-zinc-800 bg-zinc-950 p-3.5 text-xs">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <span className="font-semibold text-zinc-100">{r.name}</span>{" "}
                  <span className="font-mono text-zinc-500">({r.slug})</span>
                  {r.is_system && (
                    <span className="ml-2 rounded bg-zinc-800 px-1.5 py-0.5 font-mono text-[10px] text-zinc-400">
                      system
                    </span>
                  )}
                </div>
                {!r.is_system && (
                  <button
                    type="button"
                    onClick={async () => {
                      try {
                        await deleteRBACRole(token, r.id);
                        await load();
                        onNavRefresh();
                      } catch (ex) {
                        handleActionErr(ex);
                      }
                    }}
                    className="text-zinc-500 hover:text-rose-300"
                  >
                    Delete Role
                  </button>
                )}
              </div>
              <div className="mt-2.5 flex flex-wrap gap-1.5 font-mono text-[11px]">
                {r.slug === "super_admin" ? (
                  <span className="rounded bg-emerald-500/20 px-2 py-0.5 text-emerald-300">
                    * (All Platform Permissions)
                  </span>
                ) : (
                  perms.map((p) => {
                    const granted =
                      r.permissions.includes(p.code) ||
                      r.permissions.some((g) => g.endsWith(":*") && p.code.startsWith(g.slice(0, -1)));
                    return (
                      <button
                        key={p.code}
                        type="button"
                        onClick={() => toggleRolePerm(r, p.code)}
                        className={`rounded border px-2 py-0.5 transition ${
                          granted
                            ? "border-emerald-500/40 bg-emerald-500/15 text-emerald-300"
                            : "border-zinc-800 bg-zinc-900 text-zinc-500 hover:text-zinc-300"
                        }`}
                      >
                        {p.code}
                      </button>
                    );
                  })
                )}
              </div>
            </div>
          ))}
        </div>
      </section>

      {/* Admin Staff Accounts & Explicit Deny Overrides */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Internal Admin Users &amp; Explicit Deny Overrides (Deny &gt; Allow)
        </h3>
        <form onSubmit={onCreateAdmin} className="mb-4 grid grid-cols-1 gap-2 sm:grid-cols-5">
          <input
            value={newEmail}
            onChange={(e) => setNewEmail(e.target.value)}
            placeholder="staff@send-it.io"
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
          />
          <input
            value={newName}
            onChange={(e) => setNewName(e.target.value)}
            placeholder="Full Name"
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs text-zinc-100"
          />
          <input
            type="password"
            value={newPass}
            onChange={(e) => setNewPass(e.target.value)}
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
          />
          <select
            value={newRoleId}
            onChange={(e) => setNewRoleId(e.target.value)}
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs text-zinc-200"
          >
            {roles.map((r) => (
              <option key={r.id} value={r.id}>
                {r.name}
              </option>
            ))}
          </select>
          <button
            type="submit"
            className="rounded-lg bg-zinc-100 px-3 py-1.5 text-xs font-medium text-zinc-950 hover:bg-white"
          >
            Create Admin + TOTP
          </button>
        </form>

        {createdMFA && (
          <div className="mb-4 rounded-lg border border-amber-500/40 bg-amber-500/10 p-3 font-mono text-xs text-amber-200">
            Enrolled {createdMFA.email} — TOTP Secret: <strong>{createdMFA.secret}</strong>
            <div className="mt-1 truncate text-[11px] text-amber-300/80">{createdMFA.uri}</div>
          </div>
        )}

        <div className="space-y-2.5 font-mono text-xs">
          {users.map((u) => (
            <div
              key={u.id}
              className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-950 p-3"
            >
              <div>
                <div className="font-sans font-medium text-zinc-100">
                  {u.full_name} <span className="font-mono text-zinc-500">({u.email})</span>
                  {!u.is_active && (
                    <span className="ml-2 rounded bg-rose-500/20 px-1.5 py-0.5 font-mono text-[10px] text-rose-300">
                      DISABLED
                    </span>
                  )}
                </div>
                <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px] text-zinc-400">
                  <span>Roles: {(u.role_ids ?? []).join(", ")}</span>
                  {(u.deny_permissions ?? []).map((denyCode) => (
                    <button
                      key={denyCode}
                      type="button"
                      title="Click to remove explicit deny override"
                      onClick={async () => {
                        try {
                          await updateAdminUser(token, u.id, {
                            deny_permissions: (u.deny_permissions ?? []).filter((d) => d !== denyCode),
                          });
                          setNotice(`Removed deny override '${denyCode}' from ${u.email}.`);
                          await load();
                          onNavRefresh();
                        } catch (ex) {
                          handleActionErr(ex);
                        }
                      }}
                      className="rounded border border-rose-500/40 bg-rose-500/15 px-1.5 py-0.5 text-[10px] text-rose-300 hover:bg-rose-500/25"
                    >
                      DENY: {denyCode} ×
                    </button>
                  ))}
                </div>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <input
                  value={denyInputByUser[u.id] ?? ""}
                  onChange={(e) => setDenyInputByUser((p) => ({ ...p, [u.id]: e.target.value }))}
                  placeholder="Explicit deny perm (e.g. admin:audit:read)"
                  className="w-56 rounded border border-zinc-800 bg-zinc-900 px-2 py-1 text-[11px] text-zinc-200"
                />
                <button
                  type="button"
                  onClick={async () => {
                    const code = (denyInputByUser[u.id] ?? "").trim();
                    if (!code) return;
                    try {
                      await updateAdminUser(token, u.id, {
                        deny_permissions: [...(u.deny_permissions ?? []), code],
                      });
                      setDenyInputByUser((p) => ({ ...p, [u.id]: "" }));
                      await load();
                      onNavRefresh();
                    } catch (ex) {
                      handleActionErr(ex);
                    }
                  }}
                  className="rounded border border-rose-500/40 bg-rose-500/15 px-2 py-1 text-[11px] text-rose-300"
                >
                  + Deny Override
                </button>
                <button
                  type="button"
                  onClick={async () => {
                    try {
                      await updateAdminUser(token, u.id, { is_active: !u.is_active });
                      await load();
                    } catch (ex) {
                      handleActionErr(ex);
                    }
                  }}
                  className="rounded border border-zinc-700 px-2 py-1 text-[11px] text-zinc-300 hover:bg-zinc-800"
                >
                  {u.is_active ? "Disable" : "Activate"}
                </button>
              </div>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}
