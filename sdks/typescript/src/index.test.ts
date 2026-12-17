import assert from "node:assert/strict";
import crypto from "node:crypto";
import test from "node:test";
import { SendIt, verifySendItWebhook } from "./index.ts";

test("verifySendItWebhook validates HMAC-SHA256 signature and rejects stale timestamps", () => {
  const secret = "whsec_test_secret";
  const body = JSON.stringify({ type: "email.delivered", message_id: "msg_001" });
  const nowTs = String(Math.floor(Date.now() / 1000));
  const validSig =
    "v1=" + crypto.createHmac("sha256", secret).update(`${nowTs}.${body}`).digest("hex");

  assert.equal(verifySendItWebhook(body, nowTs, validSig, secret), true);
  assert.equal(verifySendItWebhook(body, nowTs, "v1=deadbeef", secret), false);

  const staleTs = String(Math.floor(Date.now() / 1000) - 600);
  const staleSig =
    "v1=" + crypto.createHmac("sha256", secret).update(`${staleTs}.${body}`).digest("hex");
  assert.equal(verifySendItWebhook(body, staleTs, staleSig, secret), false);
});

test("SendIt client initializes resource namespaces", () => {
  const client = new SendIt("sk_test_demo", { baseUrl: "http://localhost:8080" });
  assert.equal(typeof client.emails.send, "function");
  assert.equal(typeof client.guard.check, "function");
  assert.equal(typeof client.verify.single, "function");
  assert.equal(typeof client.campaigns.send, "function");
});
