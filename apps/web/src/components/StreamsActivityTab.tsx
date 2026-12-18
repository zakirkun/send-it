"use client";

import { useCallback, useEffect, useState } from "react";
import { fetchLogs, MessageLogItem } from "@/lib/api";
import {
  cancelScheduledEmail,
  dispatchScheduledEmailNow,
  fetchMessageActivity,
  listMessageStreams,
  listScheduledEmails,
  MessageActivityDetail,
  MessageStreamItem,
  resendMessageById,
  saveMessageStream,
  ScheduledEmailItem,
  sendAdvancedEmail,
} from "@/lib/customerPortalApi";

export function StreamsActivityTab({ apiKey }: { apiKey: string }) {
  const [streams, setStreams] = useState<MessageStreamItem[]>([]);
  const [scheduled, setScheduled] = useState<ScheduledEmailItem[]>([]);
  const [logs, setLogs] = useState<MessageLogItem[]>([]);
  const [activity, setActivity] = useState<MessageActivityDetail | null>(null);

  // Create Stream Form
  const [stSlug, setStSlug] = useState("tx-receipts");
  const [stName, setStName] = useState("Order Receipts");
  const [stType, setStType] = useState("transactional");
  const [stZeroRet, setStZeroRet] = useState(false);

  // Schedule Future Email Form
  const [schTo, setSchTo] = useState("customer@acme.co.id");
  const [schSubj, setSchSubj] = useState("Reminder: Your webinar starts in 1 hour");
  const [schHours, setSchHours] = useState(2);

  const [err, setErr] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  const load = useCallback(async () => {
    setErr(null);
    try {
      const [stRes, schRes, logRes] = await Promise.all([
        listMessageStreams(apiKey),
        listScheduledEmails(apiKey),
        fetchLogs(apiKey),
      ]);
      setStreams(stRes.items ?? []);
      setScheduled(schRes.items ?? []);
      setLogs(logRes.items ?? []);
    } catch (e) {
      setErr(e instanceof Error ? e.message : "Failed to load Streams & Activity");
    }
  }, [apiKey]);

  useEffect(() => {
    void load();
  }, [load]);

  async function onInspect(msgID: string) {
    setErr(null);
    try {
      const detail = await fetchMessageActivity(apiKey, msgID);
      setActivity(detail);
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Timeline not available for this message");
    }
  }

  async function onResend(msgID: string) {
    setErr(null);
    setNotice(null);
    try {
      await resendMessageById(apiKey, msgID);
      setNotice(`Resent message ${msgID} cleanly.`);
      await load();
      await onInspect(msgID);
    } catch (ex) {
      setErr(ex instanceof Error ? ex.message : "Resend failed");
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-lg font-semibold text-zinc-100">Message Streams, Native Scheduled Send (send_at) &amp; Activity Timeline</h2>
        <p className="text-xs text-zinc-400">
          Isolate Transactional OTPs from Broadcasts, schedule future emails up to 72h ahead, inspect per-message event timelines, and 1-click Resend.
        </p>
      </div>

      {err && <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 p-3 text-xs text-rose-300">{err}</div>}
      {notice && <div className="rounded-lg border border-emerald-500/40 bg-emerald-500/10 p-3 text-xs text-emerald-300">{notice}</div>}

      <div className="grid gap-6 lg:grid-cols-2">
        {/* Isolated Message Streams */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Isolated Message Streams ({streams.length})
          </h3>
          <div className="mb-4 space-y-2 font-mono text-xs">
            {streams.map((s) => (
              <div key={s.slug} className="rounded-lg border border-zinc-800 bg-zinc-950 p-3">
                <div className="flex flex-wrap items-center gap-2">
                  <span className="font-semibold text-emerald-300">{s.slug}</span>
                  <span className="text-zinc-200">{s.name}</span>
                  <span className="rounded bg-zinc-800 px-1.5 py-0.5 text-[10px] text-zinc-300">{s.stream_type}</span>
                  {s.zero_body_retention && (
                    <span className="rounded bg-amber-500/20 px-1.5 py-0.5 text-[10px] text-amber-300">ZERO-RETENTION</span>
                  )}
                </div>
                <div className="mt-1 text-[11px] text-zinc-500">
                  Track Opens: {s.track_opens ? "ON" : "OFF"} · Track Clicks: {s.track_clicks ? "ON" : "OFF"} · {s.description}
                </div>
              </div>
            ))}
          </div>

          <form
            onSubmit={async (e) => {
              e.preventDefault();
              setErr(null);
              try {
                await saveMessageStream(apiKey, {
                  slug: stSlug,
                  name: stName,
                  stream_type: stType,
                  zero_body_retention: stZeroRet,
                  track_opens: stType === "broadcast",
                  track_clicks: stType === "broadcast",
                  description: "Custom workspace message stream",
                });
                setNotice(`Saved isolated stream "${stSlug}".`);
                await load();
              } catch (ex) {
                setErr(ex instanceof Error ? ex.message : "Failed to save stream");
              }
            }}
            className="grid grid-cols-2 gap-2 border-t border-zinc-800 pt-3 text-xs"
          >
            <input value={stSlug} onChange={(e) => setStSlug(e.target.value)} placeholder="stream-slug" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            <input value={stName} onChange={(e) => setStName(e.target.value)} placeholder="Stream Name" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
            <select value={stType} onChange={(e) => setStType(e.target.value)} className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100">
              <option value="transactional">transactional</option>
              <option value="broadcast">broadcast</option>
            </select>
            <label className="flex items-center gap-2 text-zinc-400">
              <input type="checkbox" checked={stZeroRet} onChange={(e) => setStZeroRet(e.target.checked)} />
              Zero-Body-Retention
            </label>
            <button type="submit" className="col-span-2 rounded bg-emerald-500 py-1.5 font-medium text-zinc-950">
              Save Message Stream
            </button>
          </form>
        </section>

        {/* Native Scheduled Emails (send_at) */}
        <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
          <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
            Scheduled Emails Queue (send_at up to 72h · {scheduled.length})
          </h3>
          <form
            onSubmit={async (e) => {
              e.preventDefault();
              setErr(null);
              try {
                const targetTime = new Date(Date.now() + Number(schHours) * 3600 * 1000).toISOString();
                await sendAdvancedEmail(apiKey, {
                  stream: "tx-default",
                  from: "Acme Events <no-reply@acme.co.id>",
                  to: [schTo],
                  subject: schSubj,
                  html: `<p>${schSubj}</p>`,
                  text: schSubj,
                  send_at: targetTime,
                });
                setNotice(`Scheduled email for ${targetTime.slice(0, 16)}Z.`);
                await load();
              } catch (ex) {
                setErr(ex instanceof Error ? ex.message : "Failed to schedule email");
              }
            }}
            className="mb-4 grid grid-cols-3 gap-2 text-xs"
          >
            <input value={schTo} onChange={(e) => setSchTo(e.target.value)} placeholder="recipient@email" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            <input value={schSubj} onChange={(e) => setSchSubj(e.target.value)} placeholder="Subject" className="col-span-2 rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 text-zinc-100" />
            <input type="number" min={1} max={72} value={schHours} onChange={(e) => setSchHours(Number(e.target.value))} placeholder="Hours ahead" className="rounded border border-zinc-800 bg-zinc-950 px-2.5 py-1.5 font-mono text-zinc-100" />
            <button type="submit" className="col-span-2 rounded bg-sky-500 py-1.5 font-medium text-zinc-950">
              Schedule Email (+{schHours}h)
            </button>
          </form>

          <div className="space-y-2 font-mono text-[11px]">
            {scheduled.map((s) => (
              <div key={s.id} className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-zinc-800 bg-zinc-950 p-2.5">
                <div>
                  <div className="font-semibold text-zinc-100">{s.subject}</div>
                  <div className="text-zinc-500">
                    To: {s.to.join(", ")} · At: {s.send_at.slice(0, 16)}Z · <span className="text-amber-300">{s.status}</span>
                  </div>
                </div>
                {s.status === "scheduled" && (
                  <div className="flex gap-1.5">
                    <button
                      type="button"
                      onClick={async () => {
                        setErr(null);
                        try {
                          await dispatchScheduledEmailNow(apiKey, s.id);
                          setNotice(`Dispatched scheduled email ${s.id} now.`);
                          await load();
                        } catch (ex) {
                          setErr(ex instanceof Error ? ex.message : "Dispatch failed");
                        }
                      }}
                      className="rounded border border-emerald-500/40 px-2 py-0.5 text-emerald-300"
                    >
                      Send Now
                    </button>
                    <button
                      type="button"
                      onClick={async () => {
                        setErr(null);
                        try {
                          await cancelScheduledEmail(apiKey, s.id);
                          setNotice(`Cancelled scheduled email ${s.id}.`);
                          await load();
                        } catch (ex) {
                          setErr(ex instanceof Error ? ex.message : "Cancel failed");
                        }
                      }}
                      className="rounded border border-rose-500/40 px-2 py-0.5 text-rose-300"
                    >
                      Cancel
                    </button>
                  </div>
                )}
              </div>
            ))}
            {scheduled.length === 0 && <p className="text-xs text-zinc-500">No scheduled emails queued.</p>}
          </div>
        </section>
      </div>

      {/* Rich Activity Log + Per-Message Lifecycle Timeline & 1-Click Resend */}
      <section className="rounded-xl border border-zinc-800 bg-zinc-900/60 p-5">
        <h3 className="mb-3 text-sm font-semibold uppercase tracking-wider text-zinc-300">
          45-Day Rich Activity Log &amp; Lifecycle Timeline ({logs.length})
        </h3>
        <div className="grid gap-4 lg:grid-cols-12">
          <div className="space-y-1.5 font-mono text-[11px] lg:col-span-6">
            {logs.map((l) => (
              <button
                key={l.id}
                type="button"
                onClick={() => void onInspect(l.id)}
                className={`flex w-full items-center justify-between rounded-lg border p-2.5 text-left ${
                  activity?.message_id === l.id ? "border-emerald-500 bg-emerald-500/10" : "border-zinc-800 bg-zinc-950"
                }`}
              >
                <div className="truncate">
                  <div className="truncate font-semibold text-zinc-100">{l.subject}</div>
                  <div className="truncate text-zinc-500">{l.id} · {l.stream} → {l.to.join(", ")}</div>
                </div>
                <span className="ml-2 shrink-0 rounded bg-zinc-800 px-1.5 py-0.5 text-emerald-300">{l.status}</span>
              </button>
            ))}
            {logs.length === 0 && <p className="text-xs text-zinc-500">Send a message to inspect its lifecycle timeline.</p>}
          </div>

          <div className="rounded-xl border border-zinc-800 bg-zinc-950 p-4 font-mono text-xs lg:col-span-6">
            {activity ? (
              <div className="space-y-3">
                <div className="flex items-start justify-between gap-2 border-b border-zinc-800 pb-2">
                  <div>
                    <div className="font-semibold text-zinc-100">{activity.subject}</div>
                    <div className="text-[11px] text-zinc-500">
                      {activity.message_id} · Stream: {activity.stream} · MTA: {activity.delivery_backend}
                    </div>
                  </div>
                  <button
                    type="button"
                    disabled={activity.zero_body_retention}
                    onClick={() => void onResend(activity.message_id)}
                    className="rounded bg-emerald-500 px-3 py-1 text-[11px] font-semibold text-zinc-950 disabled:opacity-40"
                  >
                    1-Click Resend
                  </button>
                </div>

                <div className="space-y-1.5">
                  {activity.timeline.map((ev, idx) => (
                    <div key={idx} className="flex items-start gap-2 text-[11px]">
                      <span className="mt-1 h-2 w-2 rounded-full bg-emerald-400" />
                      <div>
                        <span className="font-semibold text-emerald-300">{ev.stage}</span> —{" "}
                        <span className="text-zinc-300">{ev.detail}</span>
                      </div>
                    </div>
                  ))}
                </div>

                {activity.zero_body_retention ? (
                  <div className="rounded border border-amber-500/30 bg-amber-500/10 p-2.5 text-[11px] text-amber-300">
                    Protected by Zero-Body-Retention: HTML/Text body was scrubbed after dispatch (ideal for OTPs &amp; password resets).
                  </div>
                ) : (
                  <div className="rounded border border-zinc-800 bg-zinc-900 p-2.5 text-[11px] text-zinc-300">
                    <div className="mb-1 text-zinc-500">Stored Body Preview</div>
                    <div className="max-h-32 overflow-auto whitespace-pre-wrap">{activity.text_preview || activity.html_preview || "(empty)"}</div>
                  </div>
                )}
              </div>
            ) : (
              <div className="flex h-48 items-center justify-center text-zinc-500">
                Click any message on the left to inspect its Guard + MTA lifecycle timeline &amp; Resend.
              </div>
            )}
          </div>
        </div>
      </section>
    </div>
  );
}
