# Send-It Design System (`DESIGN.md`)

## Surface Modes & Visual Architecture

Send-It ships two intentionally distinct surface registers backed by one shared bilingual (`EN` / `ID`) Next.js 15 App Router codebase (`apps/web`):

1. **Public Marketing & Landing Pages (`(marketing)` — `/`, `/pricing`, `/guard-engine`, `/compliance`) — Daylight Editorial + Dark Live Instruments**
   - Scoped via `[data-surface="marketing"]` in `apps/web/src/app/globals.css`.
   - Warm architectural drafting-paper ground (`#F7F5F0`) paired with crisp pure-white elevated sheets (`#FFFFFF`), recessed specification bands (`#EFECE4`), hairline dividers (`#DAD4C8`), and deep carbon ink typography (`#141413` primary, `#524F48` secondary — strictly ≥ 4.5:1 contrast).
   - Technical instruments embedded inside the marketing narrative (SDK & SMTP Workbench, 4-Layer Guard Dry-Run Inspector, Native Linux KumoMTA SVG Routing Blueprint, Volume & PMK 131/2024 PPN Estimator) switch to a calibrated dark hardware surface (`#111315` / `#171A1E`, border `#282D35`, faint 28px `.mk-instrument-grid`).

2. **Operational Consoles & Webmail (`/console/*`, `/mail/*`, `/admin/*`, `/preferences/[token]`) — Obsidian Operational Chrome**
   - Dark zinc canvas (`#09090b`, panel `#111114`, border `#27272a`) with emerald active indicators (`#10b981` / `#34d399`), tabular numerals, and high-density data tables optimized for sustained engineering, marketing ops, webmail reading/composing, and Zero-Trust Trust & Safety work.
   - Multi-page Next.js App Router architecture: **18 dedicated `/console/*` pages**, **3-pane `/mail` & `/mail/[folder]` Webmail client** (sandboxed HTML reader with Guard safety badges & Hard-Floor Spam Lock banners), **18 dedicated `/admin/*` pages** (plus dynamic `/admin/[...slug]`), and zero-login **`/preferences/[token]`**.

## Color Tokens

| Token | Value | Role |
| --- | --- | --- |
| `--mk-paper` | `#F7F5F0` | Primary daylight marketing canvas |
| `--mk-surface` | `#FFFFFF` | Elevated cards, pricing tiers, comparison tables |
| `--mk-recessed` | `#EFECE4` | Recessed compliance/add-on bands, footer, toggle tracks |
| `--mk-border` | `#DAD4C8` | Hairline architectural rules & section borders |
| `--mk-ink` | `#141413` | Primary editorial headline & body ink |
| `--mk-ink-muted` | `#524F48` | Secondary descriptions, captions, table labels |
| `--mk-accent` | `#047857` | Calibrated deep emerald accent on light surfaces (≥ 5.3:1) |
| `--mk-instrument` | `#111315` | Embedded dark terminal, Guard & KumoMTA schematic ground |
| `--mk-instrument-border` | `#282D35` | Technical frame border on dark embedded instruments |
| `--surface-canvas` | `#09090b` | Operational Console & Admin dark canvas |

## Typography, Rhythm & Motion

- **Typography:** Offline-safe system editorial sans stack with crisp optical negative tracking (`tracking-[-0.035em]` on display `h1`, `text-balance` on all display headings, `65ch–68ch` max body measure), monospace reserved strictly for code, endpoints, metrics, ports, and tabular pricing (`tabular-nums`).
- **Heading Discipline:** Headings lead on their own weight—never preceded by eyebrow/kicker labels and never styled with gradient text.
- **Iconography:** Custom 1.5px-stroke SVG set (`apps/web/src/components/marketing/ui/Icons.tsx`); no emoji icons.
- **Motion & Tactile Feedback:**
  - `--ease-out-quint: cubic-bezier(0.23, 1, 0.32, 1)` for responsive press and reveal interactions.
  - `.mk-pressable:active { transform: scale(0.97); }` with explicit transition properties (never `transition-all`).
  - Full `@media (prefers-reduced-motion: reduce)` support disabling spatial motion while keeping opacity/color clarity.

## Landing Page Frontend Pattern (`apps/web/src/`)

- **Data / Content Layer (`src/data/marketing/`):** Typed bilingual content (`navigation.ts`, `landingContent.ts`, `pricingData.ts`) with pure pricing/PPN math (`estimateVolumePricing`, `getPlanDisplayPrice`).
- **Atomic UI Primitives (`src/components/marketing/ui/`):** `Icons.tsx`, `SectionShell.tsx`, `ButtonLink.tsx`, `Accordion.tsx`.
- **Layout Chrome (`src/components/marketing/layout/`):** Persistent sticky `MarketingHeader.tsx` (desktop + mobile drawer + light-variant `LanguageSwitcher`) and multi-column `MarketingFooter.tsx`.
- **Composable Page Sections (`src/components/marketing/sections/`):** `DeveloperHeroSection`, `ProtocolSpecsStrip`, `GuardPipelineSection`, `MtaArchitectureSection`, `DualAudienceSection`, `ComplianceIndonesiaSection`, `PricingCalculatorSection`, `FeatureMatrixSection`, `LandingFaqSection`, `ClosingCtaSection`.
- **Route Group (`src/app/(marketing)/`):** Shared `layout.tsx`, scoped `error.tsx`, and dedicated route pages at `/`, `/pricing`, `/guard-engine`, and `/compliance`.
