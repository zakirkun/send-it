# Business Strategy, Market Research & Unit Economics — Send-It

**Product Name:** Send-It  
**Target Geography:** Beachhead in Indonesia & Southeast Asia (SEA), Expanding Globally  
**Business Model:** Usage-Tiered SaaS Subscription + Consumption Overages + Security/Deliverability Add-Ons  
**Currencies:** IDR (Indonesia) & USD (Global)  

---

## 1. Market Opportunity & Industry Context

### 1.1 Macro Tailwinds (2025–2026)
1. **Tightening Mailbox Provider Gates:** Google, Yahoo, and Microsoft now strictly enforce SPF/DKIM/DMARC alignment, RFC 8058 one-click unsubscribe, and `<0.3%` (ideally `<0.1%`) user-reported spam rates for any domain sending ≥5,000 messages/day. Once a domain triggers bulk classification at Gmail, that obligation is permanent. Businesses can no longer "set and forget" raw SMTP relays.
2. **Legacy ESP Disruption & Pricing Fatigue:**
   - Twilio SendGrid retired its permanent free tier in 2025 and increasingly gates essential features (dedicated IPs, extended logs) behind $89.95+/mo tiers.
   - Amazon SES offers rock-bottom infrastructure pricing ($0.10/1k), but eliminated legacy easy free tiers for new accounts and forces engineering teams to build their own suppression lists, bounce classifiers, anti-fraud guardrails, and marketing tooling.
   - Resend captured developer mindshare with great DX, but its pricing escalates steeply at high volume and marketing broadcasts remain secondary.
3. **Southeast Asia & Indonesia Digital Growth + Regulatory Catalyst:**
   - Indonesia has one of the world's largest e-commerce, fintech, SaaS, and digital education ecosystems, generating billions of monthly OTPs, e-receipts, and promotional broadcasts.
   - **UU PDP (Law No. 27 of 2022)** enforcement has made verifiable consent, unsubscribe compliance, and data security mandatory for Indonesian companies.
   - Local companies face heavy friction paying global ESPs in USD (corporate credit card scarcity, 1–3% FX spread, inability to claim local PPN tax invoices / e-Faktur).
4. **Rising Outbound Abuse & Phishing Costs:**
   - Credential stuffing, leaked `.env` API keys, and AI-generated phishing blasts threaten every ESP's shared IP pools. Most ESPs treat fraud as an *internal compliance cost*—Send-It turns its **4-Layer Anti-Fraud & Spam Guard** into both a **moat that protects COGS/reputation** AND a **monetizable product feature**.

---

## 2. Competitive Landscape Analysis

### 2.1 Global & Regional Benchmarks (2026 Pricing & Capabilities)

| Competitor | Core Focus | Free Tier | 50k Emails/mo | 100k Emails/mo | Dedicated IP | Native Anti-Fraud & AI Phish Guard | Local ID Billing (IDR/QRIS/VA) |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Amazon SES** | Raw Cloud Infrastructure | AWS Credits only | ~$5 | ~$10 | $24.95/mo | Minimal (basic reputation pause) | No (USD Credit Card) |
| **Resend** | Developer Transactional | 3,000/mo | $20 | $35 | $30/mo (Scale) | Internal only (opaque) | No |
| **Postmark** | Premium Transactional | 100 test only | $55 | $115 | $50/mo | Strict manual approval | No |
| **Twilio SendGrid** | Enterprise Tx + Mkt | Discontinued (60d trial) | $19.95 | $34.95 | Included $89.95+ | Internal only (reactive bans) | No |
| **Mailgun (Sinch)** | Dev API + Validation | 100/day sandbox | $35 | $75 | Custom / Pro | Validation API (paid extra) | No |
| **Brevo** | SMB Marketing + CRM | 300/day (~9k/mo) | ~$55 | ~$69 | Custom | Basic internal checks | No |
| **Mailtarget (ID)** | Local ID Marketing + Tx | Limited trial | Custom/Mid-High | Custom | Enterprise | Basic | Yes (IDR) |
| **Kirim.email (ID)** | Local ID Newsletters | None | Subscriber-based | Subscriber-based | No | Basic | Yes (IDR) |
| **Send-It (Ours)** | **Unified Tx + Mkt + Native Guard** | **3,000/mo** | **$15 (Rp 229k)** | **~$37.50 (Growth $49 for 200k)** | **$29/mo (Rp 449k)** | **4-Layer Guard + Pre-Send Spam Checker + AI Phish Inspector + Hygiene** | **Yes (IDR VA/QRIS/E-Wallet + USD Stripe)** |

### 2.2 Send-It's Unfair Advantages (Positioning Matrix)
1. **All-in-One Consolidation:** Replaces *SendGrid/SES + Mail-Tester + ZeroBounce + Basic DMARC Monitor + Custom-Domain Team Mailboxes* in a single API, Webmail, and dashboard—saving SMBs $80–$300/month in stacked SaaS bills.
2. **Transparent, Customer-Facing Guard:** Instead of silently banning a customer when an employee leaks an API key or uploads a dirty CSV list, Send-It quarantines the anomaly, explains *exactly why* (Rspamd symbols + AI Phish explanation), and protects the customer's domain from getting blacklisted.
3. **Hybrid MTA Cost Curve:** Starting with **KumoMTA + AWS SES overflow** gives Day-1 enterprise deliverability with zero upfront $50k+ IP-warmup burn, then unlocks **82–88% gross margins** as volume migrates onto Send-It's own warmed IPv4 `/24` pools.
4. **Dual-Market GTM:** Wins Indonesia/SEA rapidly through IDR pricing, QRIS/VA/e-wallet billing, Bahasa Indonesia + English scam/phishing AI detection, and UU PDP consent tooling—while competing head-to-head globally on DX and Guard intelligence in USD.

---

## 3. Packaging & Pricing Strategy (IDR & USD)

Pricing is anchored on **monthly email volume** with generous contact allowances (avoiding Brevo/Mailchimp's punitive "contact tax") and clear value escalation across Guard, Verification, and Dedicated IPs.

### 3.1 Core Subscription Tiers

| Feature | Free (Sandbox) | Starter | Growth (Pro) | Scale | Enterprise |
| :--- | :--- | :--- | :--- | :--- | :--- |
| **USD Monthly** | **$0** | **$15 / mo** | **$49 / mo** | **$149 / mo** | **Custom ($499+)** |
| **IDR Monthly** | **Rp 0** | **Rp 229,000 / mo** | **Rp 749,000 / mo** | **Rp 2,299,000 / mo** | **Custom (Rp 7.9jt+)** |
| **Annual Discount** | — | 20% off ($12 / Rp 183k) | 20% off ($39 / Rp 599k) | 20% off ($119 / Rp 1.84jt) | Custom Annual |
| **Included Emails / mo** | 3,000 (150/day cap) | 50,000 | 200,000 | 1,000,000 | 3M – 500M+ |
| **Overage Rate (per 1k)** | Hard stop | $0.60 / Rp 9,000 | $0.45 / Rp 7,000 | $0.30 / Rp 4,500 | $0.12 – $0.25 |
| **Marketing Contacts** | 500 | 5,000 | 25,000 | 100,000 | Unlimited |
| **Sending Domains** | 1 | 5 | 25 | Unlimited | Unlimited |
| **Transactional + Broadcast Streams** | Yes (Watermark on Mkt) | Yes (No watermark) | Yes | Yes | Yes |
| **Send-It Guard (L1–L3)** | Strict (Mandatory) | Full (Balanced/Strict) | Full + Custom Rules | Full + Custom Rules | Custom + Monitor Mode |
| **Layer 4 AI Phishing Inspector** | Included (Inline) | Included (Inline) | Included + LLM Review | Included + Priority LLM | Custom Fine-Tuned |
| **Pre-Send Spam Checker Calls** | 50 / mo | 500 / mo | 5,000 / mo | 25,000 / mo | Unlimited |
| **Deep Email Verifications** | 100 / mo | 1,000 / mo | 10,000 / mo | 50,000 / mo | Custom |
| **Sub-Accounts / Workspaces** | 1 | 1 | 5 | 25 | Unlimited |
| **Dedicated IP Included** | — | Add-on | Add-on | **1 Included** (Auto-Warmup) | Dedicated Pool / BYOIP |
| **Log & Event Retention** | 7 days | 30 days | 60 days | 90 days | 365 days + S3 Export |
| **Deliverability Tools** | DNS Audit | DNS + Bounce Analytics | + Google Postmaster & DMARC | + RBL Alerts & Auto-Warmup | + Dedicated Deliverability Eng |
| **Support & SLA** | Community / Docs | Email (24h) | Priority Email/Chat (8h) | 99.95% SLA (4h) | 99.99% SLA + Slack/WA Channel |

*(Note: IDR prices exclude applicable Indonesian effective 11% PPN; USD prices exclude local VAT/GST handled via Stripe Tax.)*

### 3.2 High-Margin Add-Ons & Standalone Expansion Revenue
1. **Dedicated IPv4 Address (with Automated Warmup & SNDS/RBL Monitoring):** `$29/mo` (`Rp 449,000/mo`) — COGS is ~$0.50–$2.00/IP on leased `/24` blocks (>90% gross margin!).
2. **Email Verification Credit Packs (Pay-as-you-go, never expire):**
   - 10,000 credits: `$35` (`Rp 540,000`)
   - 100,000 credits: `$190` (`Rp 2,950,000`)
   - 1,000,000 credits: `$950` (`Rp 14,900,000`)
3. **Guard-as-a-Service Standalone API:** For enterprises keeping AWS SES / Exchange / Postfix who want to pipe outbound drafts through Send-It's Spam Checker + AI Phishing API: `$19/mo` (`Rp 299,000/mo`) for 25,000 scans, then `$0.50/1k`.
4. **Extended Compliance Archive (365-Day Encrypted Logs & PII Audit Export):** `$49/mo` (`Rp 749,000/mo`).
5. **Additional Contact Blocks:** `$10` (`Rp 150,000`) per extra 10,000 active marketing contacts.
6. **Hosted Custom-Domain Mailboxes & 3-Pane Webmail (`/console/mailboxes` & `/mail`):** Included across tiers for verified sending domains (`support@`, `billing@`, `hello@`) with Guard-protected Maildir++/Dovecot IMAP/POP3/SMTP access; enterprise storage quota expansion and dedicated Private VPC / Self-Hosted Cross-Platform deployment (`install.sh` + multi-arch GHCR images) available under Enterprise licensing.

---

## 4. Unit Economics & Hybrid MTA Margin Analysis

The **Hybrid MTA strategy** is the financial engine of Send-It. Let's compare delivery COGS across operational phases:

### 4.1 Per-1,000 Email Variable COGS Breakdown

| Cost Component | Phase A: Early Launch (70% SES / 30% Own KumoMTA) | Phase B: Growth (25% SES / 75% Own KumoMTA) | Phase C: Scale (10% SES / 90% Own KumoMTA) |
| :--- | :--- | :--- | :--- |
| **Upstream Relay (AWS SES @ $0.10/1k)** | $0.070 | $0.025 | $0.010 |
| **Own KumoMTA Compute + Bandwidth + IPv4 Lease** | $0.009 | $0.018 | $0.016 |
| **Guard Compute (Rspamd + ONNX INT8 CPU + Redis)** | $0.012 | $0.008 | $0.005 |
| **Storage & Analytics (ClickHouse + R2/S3 + Postgres)** | $0.010 | $0.007 | $0.005 |
| **Total Variable COGS per 1,000 Emails** | **$0.101** | **$0.058** | **$0.036** |

*(IPv4 `/24` lease benchmark: ~$90–$130/mo for 254 usable IPs = ~$0.45/IP/mo. One mid-size bare-metal KumoMTA node at ~$180/mo pushes 100M+ emails/month = $0.0018/1k compute!)*

### 4.2 Plan-Level Gross Margin Model (at Phase B — 75% Own MTA)

| Plan | Monthly Revenue | Avg Realized Volume (65% util.) | Variable Delivery & Guard COGS | Payment Gateway Fee (~2.5% avg) | Gross Profit | Gross Margin |
| :--- | :--- | :--- | :--- | :--- | :--- | :--- |
| **Starter** | $15.00 | 32,500 emails | $1.89 | $0.45 | $12.66 | **84.4%** |
| **Growth** | $49.00 | 130,000 emails | $7.54 | $1.25 | $40.21 | **82.1%** |
| **Scale** (incl. 1 Ded IP) | $149.00 | 650,000 emails | $37.70 + $1.50 IP | $3.75 | $106.05 | **71.2%** *(80%+ at Phase C)* |
| **Dedicated IP Add-on** | $29.00 | — | $1.50 (leased IP + monitor) | $0.75 | $26.75 | **92.2%** |

### 4.3 Payment Gateway Optimization (Indonesia vs Global)
- **Indonesia IDR Payments:**
  - **Midtrans** as primary IDR gateway: Virtual Account flat fee **Rp 4,000** (+11% PPN = Rp 4,440), QRIS **0.7%** MDR, Credit Card **2.9% + Rp 2,000**, GoPay recurring tokenization. On a `Rp 749,000` Growth plan paid via VA, gateway fee is only **0.59%** (vastly cheaper than international Stripe cards!).
  - **Xendit** as secondary IDR & SEA gateway: Used for **e-wallet recurring auto-debit** (OVO, DANA, ShopeePay) and expansion into Philippines, Thailand, Vietnam, and Malaysia. *(Note: Xendit's updated fee structure adds an IDR 4,000 processing fee on top of VA/QRIS method fees, making Midtrans more cost-effective for single-shot VA/QRIS invoices while Xendit excels for tokenized SEA e-wallets.)*
- **Global USD Payments:**
  - **Stripe Billing** (~2.9% + $0.30 cards, 0.8% ACH) with automated dunning, Smart Retries, proration, and Stripe Tax.

---

## 5. Regulatory, Legal & Compliance Matrix

| Regulation / Standard | Scope & Applicability | Send-It Product & Operational Obligation |
| :--- | :--- | :--- |
| **Indonesia UU PDP (Law No. 27/2022)** | All personal data of Indonesian residents (emails, names, open/click behavior) | 1. Explicit opt-in consent ledger per contact.<br>2. Purpose limitation (transactional contacts cannot auto-enroll in marketing).<br>3. Automated DSAR export & erasure within 72h.<br>4. 3x24h data breach notification workflow.<br>5. Data Processing Agreement (DPA) embedded in ToS. |
| **PSE Komdigi (PP 71/2019 & Permenkominfo 5/2020)** | Private Electronic System Operators serving Indonesia | Register Send-It PT entity as **PSE Lingkup Privat** (TD-PSE) via OSS-RBA before public ID commercial launch; maintain lawful takedown & abuse desk SLA. |
| **Indonesia Tax (PPN / PMK 131/2024)** | SaaS billing in Indonesia | Effective **11% PPN** (statutory 12% on 11/12 *DPP Nilai Lain*). Prepare Coretax / e-Faktur generation pipeline once approaching PKP threshold (Rp 4.8B/yr revenue) or opt-in early for B2B enterprise buyers who require Faktur Pajak. |
| **GDPR (EU/UK)** | Any EU/UK recipient data | Lawful basis tracking, Standard Contractual Clauses (SCCs), right to erasure, optional EU processing region (`eu-central-1` in Phase 3), 72h breach reporting. |
| **CAN-SPAM (US) & CASL (Canada)** | Commercial emails to US/CA recipients | Mandatory physical postal address in marketing footers, accurate `From`/Subject headers, RFC 8058 unsubscribe honored immediately (well inside 10-day/48-hour legal & ISP rules). |
| **Google / Yahoo / Microsoft Bulk Mandates** | Domains sending ≥5,000/day | Enforced automatically by Send-It Pre-Flight Gate: 2048-bit DKIM, aligned SPF/DMARC, RFC 8058 One-Click Unsubscribe, `<0.1%` warning & `<0.3%` hard circuit breaker on complaints. |
| **Anti-Abuse & RFC 2142** | Global ISP / RBL compliance | Live `abuse@send-it.io` and `postmaster@send-it.io` monitored 24/7, automated ARF FBL processing, strict Acceptable Use Policy (AUP) banning cold-scraped spam, payday scams, phishing, and malware. |

---

## 6. Go-To-Market (GTM) Strategy

### Phase 1: Developer-Led Growth & Free Utility Wedge (Months 1–6)
- **Free Public Tools (SEO & Viral Acquisition):**
  - Launch **`check.send-it.io`** — a free, instant, no-signup **Spam & Deliverability Checker** (send a test email or paste MIME/domain -> get an instant SPF/DKIM/DMARC + Rspamd + AI Phishing + Blacklist report card). Converts directly into Send-It signups!
  - Launch free **DMARC & DNS Record Generator** + **React Email Starter Templates** (including Indonesian e-commerce/fintech templates: OTP, Virtual Account Payment Reminder, Invoice, Shipping Update).
- **Community & Ecosystem Integration:**
  - Official plugins/integrations for **Laravel Mail**, **Next.js / Auth.js / Supabase**, **WordPress WP Mail SMTP**, **WooCommerce**, **n8n**, and **Golang/Python SDKs**.
  - Target Indonesian & SEA developer communities (Laravel Indonesia, JS/TS Indonesia, Startup Founders, Hacker News / Product Hunt global launch).

### Phase 2: Mid-Market & Agency Expansion (Months 6–12)
- **Migration Concierge ("Switch from SendGrid/Mailgun in 15 Minutes"):**
  - Offer drop-in SMTP & SendGrid-compatible payload adapter + automated suppression list importer + free 30-day managed IP warmup for accounts spending >$150/mo.
- **Agency Partner Program:**
  - 20% recurring revenue share or wholesale sub-account pricing for Indonesian & global digital agencies managing client newsletters & e-commerce stores.

### Phase 3: Fintech & Enterprise Trust-First Positioning (Months 12–18)
- Position Send-It's **AI Phishing Guard + Zero-Body-Retention OTP Mode + ISO 27001 Roadmap + Local IDR e-Faktur** directly to Indonesian/SEA fintechs, banks, marketplaces, and SaaS scaleups requiring high compliance and guaranteed `<2s` OTP delivery.

---

## 7. Financial Projections Summary (Illustrative 24-Month Trajectory)

| Metric | Month 6 (Public Launch) | Month 12 (Growth) | Month 18 (Scale) | Month 24 (Expansion) |
| :--- | :--- | :--- | :--- | :--- |
| **Active Free Tenants** | 800 | 3,500 | 9,000 | 20,000 |
| **Paying Tenants** | 65 | 320 | 950 | 2,200 |
| **Blended ARPU** | $34 / mo | $48 / mo | $68 / mo | $85 / mo |
| **Monthly Recurring Revenue (MRR)** | **$2,210** | **$15,360** | **$64,600** | **$187,000** |
| **Annualized Run Rate (ARR)** | $26.5k | $184k | $775k | **$2.24M** |
| **Monthly Email Volume** | 12M | 95M | 420M | 1.3B |
| **Own KumoMTA Traffic Share** | 35% | 75% | 88% | 92% |
| **Blended Gross Margin** | ~68% | ~79% | ~83% | ~85% |

---

## 8. Key Business Risks & Mitigations

| Risk | Severity | Mitigation |
| :--- | :--- | :--- |
| **Shared IP Blacklisting by Abusive Free Users** | Critical | Free/T0 & T1 accounts are strictly isolated onto `pool_probation_ses` (AWS SES) with hard daily caps (150/day Free) and mandatory 100% L1–L4 AI Guard scanning. Shared KumoMTA IPs are ONLY accessible to verified `T2+` tenants. |
| **AWS SES Account Suspension during Early Hybrid Phase** | High | Enforcing Send-It Guard *before* relaying to SES keeps bounce rates `<1%` and complaints `<0.04%` (far below SES's 5% bounce / 0.1% complaint review thresholds), plus multi-region/multi-account SES partitioning by trust tier. |
| **False-Positive Blocking of Legitimate Transactional OTPs** | High | Transactional streams use tuned weights (e.g., short OTP texts aren't penalized for low text length) and allow verified `T3+` customers to whitelist approved template IDs for fast-path bypass of non-malware checks. |
| **IDR/USD FX Volatility & Manual VA Churn** | Medium | Offer 20% annual discount and incentivize GoPay/OVO/DANA/Card auto-debit tokenization; send automated D-7, D-3, D-1, and D+3 grace-period VA/QRIS renewal invoices via email + webhook. |
| **High-Volume Storage Costs for 90-Day Email Bodies** | Medium | Store structured events in ClickHouse (10x columnar compression) and compress/tier raw bodies in Cloudflare R2 (zero egress fees!) with automatic TTL expiry by plan. |
