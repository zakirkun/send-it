"use client";

import { useCallback, useEffect, useMemo, useState } from "react";
import { buildSafePreviewSrcDoc } from "@/lib/httpClient";
import {
  addTemplateVersion,
  createStudioTemplate,
  listStudioTemplates,
  RenderedTemplatePreview,
  renderStudioTemplate,
  rollbackTemplateVersion,
  sendAdvancedEmail,
  StudioTemplateItem,
} from "@/lib/customerPortalApi";

function renderLocalTemplate(raw: string, varsJson: string): string {
  try {
    const parsed = JSON.parse(varsJson || "{}") as Record<string, unknown>;
    return raw.replace(/\{\{\s*([a-zA-Z0-9_.-]+)\s*\}\}/g, (match, key: string) => {
      const val = parsed[key];
      return val === undefined || val === null ? match : String(val);
    });
  } catch {
    return raw;
  }
}

export function TemplatesTab({ apiKey }: { apiKey: string }) {
  const [templates, setTemplates] = useState<StudioTemplateItem[]>([]);
  const [selectedId, setSelectedId] = useState("");
  const [locale, setLocale] = useState("id");
  const [mockVarsText, setMockVarsText] = useState('{\n  "name": "Budi",\n  "otp_code": "492810",\n  "expires_minutes": "5"\n}');
  const [preview, setPreview] = useState<RenderedTemplatePreview | null>(null);
  const [viewport, setViewport] = useState<"desktop" | "mobile">("desktop");

  // New Version Editor (stores raw {{variables}} source, never rendered output)
  const [editSubject, setEditSubject] = useState("");
  const [editHTML, setEditHTML] = useState("");
  const [editText, setEditText] = useState("");
  const [editNote, setEditNote] = useState("Updated copy & layout");

  // Create New Template Form
  const [newSlug, setNewSlug] = useState("welcome-onboarding");
  const [newName, setNewName] = useState("Welcome Onboarding");
  const [newSubjEN, setNewSubjEN] = useState("Welcome to Acme, {{first_name}}!");
  const [newSubjID, setNewSubjID] = useState("Selamat datang di Acme, {{first_name}}!");

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const selected = templates.find((t) => t.id === selectedId) ?? templates[0] ?? null;

  const load = useCallback(async () => {
    setErr(null);
    try {
      const res = await listStudioTemplates(apiKey);
      const list = res.items ?? [];
      setTemplates(list);
      if (list.length > 0 && !selectedId) {
        setSelectedId(list[0].id);
      }
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load Template Studio");
    }
  }, [apiKey, selectedId]);

  useEffect(() => {
    void load();
  }, [load]);

  const runPreview = useCallback(async (tpl: StudioTemplateItem, loc: string, varsJson: string) => {
    try {
      const parsed = JSON.parse(varsJson || "{}") as Record<string, unknown>;
      const res = await renderStudioTemplate(apiKey, tpl.id, { locale: loc, variables: parsed });
      setPreview(res);
    } catch {
      // ignore incomplete JSON while typing
    }
  }, [apiKey]);

  useEffect(() => {
    if (selected) {
      const latest = selected.versions[selected.versions.length - 1];
      const rawLoc =
        latest?.locales?.[locale] ??
        latest?.locales?.[selected.default_locale] ?? {
          subject: "",
          html_body: "",
          text_body: "",
        };
      setEditSubject(rawLoc.subject ?? "");
      setEditHTML(rawLoc.html_body ?? "");
      setEditText(rawLoc.text_body ?? "");
      const defaultVars = latest?.sample_variables
        ? JSON.stringify(latest.sample_variables, null, 2)
        : mockVarsText;
      if (latest?.sample_variables) {
        setMockVarsText(defaultVars);
      }
      void runPreview(selected, locale, defaultVars);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selected?.id, selected?.versions.length, locale]);

  const liveSubject = useMemo(
    () => renderLocalTemplate(editSubject, mockVarsText),
    [editSubject, mockVarsText]
  );
  const liveHTML = useMemo(
    () => renderLocalTemplate(editHTML, mockVarsText),
    [editHTML, mockVarsText]
  );
  const liveBytes = useMemo(() => new TextEncoder().encode(liveHTML).length, [liveHTML]);

  async function onPublishNewVersion(publish: boolean) {
    if (!selected) return;
    setErr(null);
    setNotice(null);
    try {
      const latest = selected.versions[selected.versions.length - 1];
      const nextLocales = { ...(latest?.locales ?? {}) };
      nextLocales[locale] = {
        subject: editSubject,
        html_body: editHTML,
        text_body: editText,
      };
      const updated = await addTemplateVersion(apiKey, selected.id, {
        change_note: editNote,
        locales: nextLocales,
        publish,
      });
      setNotice(`Saved v${updated.versions.length} (${publish ? "PUBLISHED" : "DRAFT"}) for ${updated.slug}.`);
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Failed to save version");
    }
  }

  async function onRollback(ver: number) {
    if (!selected) return;
    setErr(null);
    try {
      const updated = await rollbackTemplateVersion(apiKey, selected.id, ver);
      setNotice(`Rolled back ${updated.slug} to v${ver} (published as v${updated.published_version}).`);
      await load();
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Rollback failed");
    }
  }

  async function onSendTestToSandbox() {
    if (!selected) return;
    setErr(null);
    try {
      const vars = JSON.parse(mockVarsText || "{}") as Record<string, unknown>;
      await sendAdvancedEmail(apiKey, {
        stream: "tx-default",
        from: "Template Studio <no-reply@acme.co.id>",
        to: ["preview-test@acme.co.id"],
        template_id: selected.slug,
        locale,
        variables: vars,
        options: { sandbox: true },
      });
      setNotice(`Sent "${selected.slug}" (${locale.toUpperCase()}) into your Virtual Sandbox Inbox.`);
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Test send failed");
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="text-lg font-semibold text-zinc-100">Versioned Email Template Studio &amp; Localization (EN / ID)</h2>
          <p className="text-xs text-zinc-400">
            Author Draft/Published versions with <code>{"{{variables}}"}</code>, live JSON preview, 1-click rollback, and direct API triggers via <code>template_id</code> + <code>locale</code>.
          </p>
        </div>
        {selected && (
          <button
            type="button"
            onClick={() => void onSendTestToSandbox()}
            className="rounded-lg bg-emerald-500 px-3.5 py-1.5 text-xs font-medium text-zinc-950 hover:bg-emerald-400"
          >
            Send Test to Sandbox
          </button>
        )}
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      {/* Template Selector Strip */}
      <div className="flex flex-wrap items-center gap-2 font-mono text-xs">
        {templates.map((t) => (
          <button
            key={t.id}
            type="button"
            onClick={() => setSelectedId(t.id)}
            className={`rounded-lg border px-3 py-1.5 ${
              selected?.id === t.id
                ? "border-emerald-500 bg-emerald-500/15 text-emerald-300"
                : "border-zinc-800 bg-zinc-950 text-zinc-400 hover:text-zinc-200"
            }`}
          >
            {t.slug} <span className="text-[10px] text-zinc-500">v{t.published_version}</span>
          </button>
        ))}
        <div className="ml-auto flex gap-1">
          {["en", "id", "ms"].map((loc) => (
            <button
              key={loc}
              type="button"
              onClick={() => setLocale(loc)}
              className={`rounded border px-2 py-1 text-[11px] uppercase ${
                locale === loc ? "border-sky-500 bg-sky-500/15 text-sky-300" : "border-zinc-800 text-zinc-400"
              }`}
            >
              {loc}
            </button>
          ))}
        </div>
      </div>

      {selected && (
        <div className="grid gap-5 lg:grid-cols-2">
          {/* Code + Variables Editor */}
          <div className="space-y-3 rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 text-xs">
            <div className="font-mono text-zinc-300">
              Editing <strong className="text-zinc-100">{selected.name}</strong> · Locale:{" "}
              <span className="text-sky-300">{locale.toUpperCase()}</span>
            </div>
            <input
              value={editSubject}
              onChange={(e) => setEditSubject(e.target.value)}
              placeholder="Localized Subject with {{variables}}"
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-2 font-mono text-zinc-100"
            />
            <textarea
              rows={7}
              value={editHTML}
              onChange={(e) => setEditHTML(e.target.value)}
              placeholder="HTML Body with {{variables}}"
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 p-3 font-mono text-[11px] text-zinc-200"
            />
            <textarea
              rows={3}
              value={editText}
              onChange={(e) => setEditText(e.target.value)}
              placeholder="Plain-Text Fallback Body with {{variables}}"
              className="w-full rounded-lg border border-zinc-800 bg-zinc-950 p-2.5 font-mono text-[11px] text-zinc-300"
            />
            <label className="block text-zinc-400">
              Mock JSON Variables (Live Preview)
              <textarea
                rows={4}
                value={mockVarsText}
                onChange={(e) => {
                  setMockVarsText(e.target.value);
                  void runPreview(selected, locale, e.target.value);
                }}
                className="mt-1 w-full rounded-lg border border-zinc-800 bg-zinc-950 p-2.5 font-mono text-[11px] text-emerald-300"
              />
            </label>
            <div className="flex flex-wrap gap-2">
              <input
                value={editNote}
                onChange={(e) => setEditNote(e.target.value)}
                placeholder="Version changelog note..."
                className="flex-1 rounded-lg border border-zinc-800 bg-zinc-950 px-3 py-1.5 text-zinc-100"
              />
              <button
                type="button"
                onClick={() => void onPublishNewVersion(false)}
                className="rounded-lg border border-zinc-700 px-3 py-1.5 text-zinc-300 hover:bg-zinc-800"
              >
                Save Draft
              </button>
              <button
                type="button"
                onClick={() => void onPublishNewVersion(true)}
                className="rounded-lg bg-emerald-500 px-3 py-1.5 font-medium text-zinc-950 hover:bg-emerald-400"
              >
                Publish New Version
              </button>
            </div>
          </div>

          {/* Live Preview & Version Rollback */}
          <div className="space-y-4">
            <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
              <div className="mb-2 flex items-center justify-between font-mono text-[11px]">
                <span className="text-zinc-300">
                  Preview ({preview?.locale_used.toUpperCase() ?? locale.toUpperCase()}) · {(liveBytes / 1024).toFixed(1)} KB
                </span>
                <div className="flex gap-1">
                  <button type="button" onClick={() => setViewport("desktop")} className={`rounded border px-2 py-0.5 ${viewport === "desktop" ? "border-emerald-500 text-emerald-300" : "border-zinc-800 text-zinc-400"}`}>Desktop</button>
                  <button type="button" onClick={() => setViewport("mobile")} className={`rounded border px-2 py-0.5 ${viewport === "mobile" ? "border-emerald-500 text-emerald-300" : "border-zinc-800 text-zinc-400"}`}>Mobile</button>
                </div>
              </div>
              <div className="mb-2 rounded bg-zinc-950 px-3 py-1.5 font-mono text-xs text-zinc-200">
                Subject: {liveSubject}
              </div>
              <div className="flex justify-center overflow-x-auto rounded-lg border border-zinc-800 bg-zinc-950 p-3">
                <iframe
                  title="Template Live Preview"
                  sandbox=""
                  srcDoc={buildSafePreviewSrcDoc(liveHTML, editText)}
                  className={`h-60 max-w-full rounded bg-white transition-all ${viewport === "mobile" ? "w-[360px]" : "w-full"}`}
                />
              </div>
            </div>

            <div className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4">
              <h3 className="mb-2 text-xs font-semibold uppercase tracking-wider text-zinc-400">
                Version History &amp; 1-Click Rollback ({selected.versions.length})
              </h3>
              <div className="space-y-1.5 font-mono text-[11px]">
                {[...selected.versions].reverse().map((v) => (
                  <div key={v.version} className="flex items-center justify-between rounded bg-zinc-950 px-3 py-2">
                    <div>
                      <span className="font-semibold text-zinc-100">v{v.version}</span>
                      <span className={`ml-2 rounded px-1.5 py-0.5 text-[10px] ${v.version === selected.published_version ? "bg-emerald-500/20 text-emerald-300" : "bg-zinc-800 text-zinc-400"}`}>
                        {v.version === selected.published_version ? "LIVE PUBLISHED" : v.status}
                      </span>
                      <span className="ml-2 text-zinc-500">{v.change_note}</span>
                    </div>
                    {v.version !== selected.published_version && (
                      <button
                        type="button"
                        onClick={() => void onRollback(v.version)}
                        className="rounded border border-amber-500/40 px-2 py-0.5 text-amber-300 hover:bg-amber-500/10"
                      >
                        Rollback
                      </button>
                    )}
                  </div>
                ))}
              </div>
            </div>
          </div>
        </div>
      )}

      {/* Create Brand-New Multi-Locale Template */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-4 text-xs">
        <h3 className="mb-2 font-semibold uppercase tracking-wider text-zinc-400">Create New Multi-Locale Template</h3>
        <form
          onSubmit={async (e) => {
            e.preventDefault();
            setErr(null);
            try {
              const created = await createStudioTemplate(apiKey, {
                slug: newSlug,
                name: newName,
                category: "transactional",
                default_locale: "en",
                sample_variables: { first_name: "Budi" },
                publish: true,
                locales: {
                  en: { subject: newSubjEN, html_body: `<h2>${newSubjEN}</h2><p>Thanks for joining Acme.</p>`, text_body: newSubjEN },
                  id: { subject: newSubjID, html_body: `<h2>${newSubjID}</h2><p>Terima kasih telah bergabung bersama Acme.</p>`, text_body: newSubjID },
                },
              });
              setSelectedId(created.id);
              setNotice(`Created & published bilingual template "${created.slug}".`);
              await load();
            } catch (ex) {
              setErr(ex instanceof Error ? ex.message : "Failed to create template");
            }
          }}
          className="grid gap-2 md:grid-cols-5"
        >
          <input value={newSlug} onChange={(e) => setNewSlug(e.target.value)} placeholder="slug" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
          <input value={newName} onChange={(e) => setNewName(e.target.value)} placeholder="Template Name" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
          <input value={newSubjEN} onChange={(e) => setNewSubjEN(e.target.value)} placeholder="EN Subject" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
          <input value={newSubjID} onChange={(e) => setNewSubjID(e.target.value)} placeholder="ID Subject" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
          <button type="submit" className="rounded bg-emerald-500 font-medium text-zinc-950">Create &amp; Publish</button>
        </form>
      </section>
    </div>
  );
}
