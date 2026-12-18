import test from "node:test";
import assert from "node:assert/strict";
import crypto from "node:crypto";
import { SendIt, SendItError, verifySendItWebhook } from "../dist/index.js";

test("SendIt constructor rejects empty apiKey", () => {
  assert.throws(() => new SendIt(""), /API key is required/);
});

test("SendIt encodes path params, handles 204, and handles non-JSON HTML 502 safely", async () => {
  const calls = [];
  const fakeFetch = async (url, init) => {
    calls.push({ url, method: init?.method, headers: init?.headers });
    if (url.endsWith("/v1/emails")) {
      return new Response(JSON.stringify({ id: "msg_1", status: "queued" }), {
        status: 202,
        headers: { "Content-Type": "application/json" },
      });
    }
    if (url.includes("/v1/suppressions/")) {
      return new Response(null, { status: 204 });
    }
    if (url.endsWith("/v1/trust")) {
      return new Response("<html>502 Bad Gateway</html>", { status: 502 });
    }
    return new Response("{}", { status: 200 });
  };

  const client = new SendIt("sk_test_123", {
    baseUrl: "https://api.example.test/",
    maxRetries: 0,
    fetch: fakeFetch,
  });

  const sent = await client.emails.send(
    { from: "a@b.com", to: ["c@d.com"], template_id: "tpl_otp", locale: "id", options: { sandbox: true } },
    { idempotencyKey: "idem-9" }
  );
  assert.equal(sent.id, "msg_1");
  assert.equal(calls[0].headers["Idempotency-Key"], "idem-9");

  await client.suppressions.remove("user+tag@example.com");
  assert.ok(calls[1].url.endsWith("/v1/suppressions/user%2Btag%40example.com"));

  await assert.rejects(
    () => client.guard.trust(),
    (err) => err instanceof SendItError && err.statusCode === 502
  );
});

test("verifySendItWebhook validates HMAC-SHA256 and rejects empty secrets & scientific notation timestamps", async () => {
  const ts = String(Math.floor(Date.now() / 1000));
  const body = JSON.stringify({ type: "email.delivered" });
  const secret = "whsec_live_test_999";
  const sig = "v1=" + crypto.createHmac("sha256", secret).update(`${ts}.${body}`).digest("hex");

  assert.equal(await verifySendItWebhook(body, ts, sig, secret), true);
  assert.equal(await verifySendItWebhook(body, ts, sig, ""), false);
  assert.equal(await verifySendItWebhook(body, "1e9", sig, secret), false);
  assert.equal(await verifySendItWebhook(body + "x", ts, sig, secret), false);
  const staleTs = String(Math.floor(Date.now() / 1000) - 600);
  const staleSig = "v1=" + crypto.createHmac("sha256", secret).update(`${staleTs}.${body}`).digest("hex");
  assert.equal(await verifySendItWebhook(body, staleTs, staleSig, secret), false);
});
