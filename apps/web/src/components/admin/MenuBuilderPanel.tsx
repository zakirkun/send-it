"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { resolveAdminRoute } from "@/components/admin/AdminAuthContext";
import {
  deleteAdminMenu,
  DynamicMenuItem,
  listAllAdminMenus,
  listRBACPermissions,
  PermissionDef,
  StepUpMFARequiredError,
  upsertAdminMenu,
} from "@/lib/adminApi";

export function MenuBuilderPanel({
  token,
  onNavRefresh,
  onStepUpRequired,
}: {
  token: string;
  onNavRefresh: () => void;
  onStepUpRequired: () => void;
}) {
  const [menus, setMenus] = useState<DynamicMenuItem[]>([]);
  const [perms, setPerms] = useState<PermissionDef[]>([]);

  const [keyInput, setKeyInput] = useState("");
  const [label, setLabel] = useState("");
  const [groupLabel, setGroupLabel] = useState("Operations");
  const [sortOrder, setSortOrder] = useState(110);
  const [reqPerm, setReqPerm] = useState("admin:overview:read");
  const [stepUp, setStepUp] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const load = useCallback(async () => {
    try {
      const [mRes, pRes] = await Promise.all([listAllAdminMenus(token), listRBACPermissions(token)]);
      setMenus(mRes.items ?? []);
      setPerms(pRes.items ?? []);
      setErr(null);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load menus");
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
    setErr(e instanceof Error ? e.message : "Menu mutation failed");
  }

  async function onCreate(e: React.FormEvent) {
    e.preventDefault();
    if (!keyInput.trim() || !label.trim()) return;
    try {
      await upsertAdminMenu(token, {
        key: keyInput.trim(),
        label: label.trim(),
        group_label: groupLabel.trim(),
        sort_order: sortOrder,
        required_permission: reqPerm,
        step_up_mfa: stepUp,
        enabled: true,
      });
      setKeyInput("");
      setLabel("");
      await load();
      onNavRefresh();
    } catch (ex) {
      handleErr(ex);
    }
  }

  return (
    <div className="space-y-6">
      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}

      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Add Server-Driven Dynamic Menu Item (SDUI)
        </h3>
        <form onSubmit={onCreate} className="grid grid-cols-1 gap-2 sm:grid-cols-6">
          <input
            value={keyInput}
            onChange={(e) => setKeyInput(e.target.value)}
            placeholder="menu_key (e.g. kyb_desk)"
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-100"
          />
          <input
            value={label}
            onChange={(e) => setLabel(e.target.value)}
            placeholder="Label (e.g. KYB NPWP Desk)"
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs text-zinc-100"
          />
          <input
            value={groupLabel}
            onChange={(e) => setGroupLabel(e.target.value)}
            placeholder="Group"
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-xs text-zinc-100"
          />
          <select
            value={reqPerm}
            onChange={(e) => setReqPerm(e.target.value)}
            className="rounded-lg border border-zinc-800 bg-zinc-950 px-2 py-1.5 font-mono text-xs text-zinc-200"
          >
            {perms.map((p) => (
              <option key={p.code} value={p.code}>
                {p.code}
              </option>
            ))}
          </select>
          <div className="flex items-center gap-2 text-xs text-zinc-300">
            <input
              type="number"
              value={sortOrder}
              onChange={(e) => setSortOrder(Number(e.target.value))}
              className="w-16 rounded border border-zinc-800 bg-zinc-950 px-2 py-1 font-mono"
            />
            <label className="flex items-center gap-1">
              <input type="checkbox" checked={stepUp} onChange={(e) => setStepUp(e.target.checked)} />
              MFA
            </label>
          </div>
          <button
            type="submit"
            className="rounded-lg bg-emerald-500 px-3 py-1.5 text-xs font-medium text-zinc-950 hover:bg-emerald-400"
          >
            Add Menu
          </button>
        </form>
      </section>

      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          Live Server-Driven Menu Registry ({menus.length}) — Toggle Visibility Instantly
        </h3>
        <div className="overflow-x-auto">
          <table className="w-full text-left font-mono text-xs">
            <thead className="border-b border-zinc-800 text-zinc-500">
              <tr>
                <th className="py-2 pr-3">Order</th>
                <th className="py-2 pr-3">Group / Label</th>
                <th className="py-2 pr-3">Key</th>
                <th className="py-2 pr-3">Route</th>
                <th className="py-2 pr-3">Required Permission</th>
                <th className="py-2 pr-3">Status</th>
                <th className="py-2">Actions</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-zinc-800/60">
              {menus.map((m) => {
                const href = resolveAdminRoute(m);
                return (
                <tr key={m.id}>
                  <td className="py-2 pr-3 text-zinc-500">{m.sort_order}</td>
                  <td className="py-2 pr-3 font-sans text-zinc-200">
                    <span className="text-zinc-500">{m.group_label} / </span>
                    {m.label}
                  </td>
                  <td className="py-2 pr-3 text-zinc-400">{m.key}</td>
                  <td className="py-2 pr-3 text-sky-300">
                    <Link href={href} className="hover:underline">
                      {href}
                    </Link>
                  </td>
                  <td className="py-2 pr-3 text-emerald-400">{m.required_permission}</td>
                  <td className="py-2 pr-3">
                    <span
                      className={`rounded px-2 py-0.5 text-[11px] ${
                        m.enabled ? "bg-emerald-500/15 text-emerald-300" : "bg-zinc-800 text-zinc-500"
                      }`}
                    >
                      {m.enabled ? "enabled" : "disabled"}
                    </span>
                  </td>
                  <td className="flex gap-2 py-2">
                    <button
                      type="button"
                      onClick={async () => {
                        try {
                          await upsertAdminMenu(token, { ...m, enabled: !m.enabled });
                          await load();
                          onNavRefresh();
                        } catch (ex) {
                          handleErr(ex);
                        }
                      }}
                      className="rounded border border-zinc-700 px-2 py-0.5 text-[11px] text-zinc-300 hover:bg-zinc-800"
                    >
                      {m.enabled ? "Disable" : "Enable"}
                    </button>
                    <button
                      type="button"
                      onClick={async () => {
                        try {
                          await deleteAdminMenu(token, m.id);
                          await load();
                          onNavRefresh();
                        } catch (ex) {
                          handleErr(ex);
                        }
                      }}
                      className="text-[11px] text-zinc-500 hover:text-rose-300"
                    >
                      Delete
                    </button>
                  </td>
                </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      </section>
    </div>
  );
}
