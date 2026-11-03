# Prototype walkthrough (owner's screen recording, 2026-11-03)

Source: `Screen Recording 2026-11-03 153858.mp4`, 2:36, silent, 530x792 portrait. I read 33 scene-change frames (no audio; the transcript was noise). Frames were sampled at scene changes, so slow scrolls and long still stretches (0:48 to 1:10, 1:12 to 1:35, 1:37 to 2:06) are covered by few frames. Colours below were sampled from compressed frames and are approximate; the app's existing tokens (`mobile/lib/core/theme/tokens.dart`) already came from this prototype and agree where checked (page `#FAF9F4` vs token paper `#FBF9F4`).

This is the AI Studio prototype ("Vanguard Flow", demo company "Apex Precision Logistics", user "Sarah Jenkins"). It is richer than the backend: many screens show features with no API behind them. Section 5 sorts everything into what the real API can feed and what it cannot.

## 1. What was NOT in the video (do not assume)
- Splash, onboarding and login (the top switcher lists them: Dashboard, Splash, Onboard, Login).
- The **Home** tab (the recording starts on **Forecast**; Home was never opened).
- The Trajectory chart itself (the toggle is shown, the chart is below the visible area or off-frame).
- Any page behind the More menu rows: Invoices & Receivables, Pre-Shaped Visualizations, Provider Connections, Business Settings, Team & Permissions, Audit Log, Executive Profile. Only the list rows were seen.
- The first rows of the More list (cut off above "Invoices & Receivables"; frame 21 starts there).
- The chat input row of the Sparky sheet (hidden behind the tab bar).
- The part of the Forecast tab below the timeline scrubber.

## 2. Global frame and navigation
- **Phone chrome** (status bar "9:41", 5G, 98%, dynamic island, home bar) is the prototype's device frame. The owner decided earlier: no phone frame in the app.
- **Dev switcher** at the very top: a yellow "Vanguard Flow" chip on the left, and a black segmented control "Dashboard | Splash | Onboard | Login" on the right. Prototype navigation only; not product UI.
- **Bottom tab bar**, white with a heavy black top rule: Home, Forecast, Simulate, Alerts, More (outline icons, small labels). The active tab is a **yellow pill with a black outline and hard shadow**, label bold black. **Alerts carries a red count badge** (1 once an alert exists, hidden at 0).
- **Floating buttons** over every page: bottom-left yellow pill "Ask Sparky AI" with a lightning icon and a green status dot (black outline, hard shadow; it fades when a sheet is open); bottom-right white pill "Top" with an up arrow (black outline, hard shadow), shown after scrolling.
- **Header card** (top of every tab, scrolls away): white card, thick black outline, big hard shadow. Left: square avatar photo with a green online dot; business name "Apex Precision Logistics" (bold); a mint chip "Vanguard Flow" (black outline); a shield-check icon with the user name in green and a small dot; the word "Telemetry" in slate. Right: yellow "Sparky AI" pill with a green dot, a round white bell button (red count badge top-right when alerts exist), a round white gear button.
- **Bottom sheets** (new scenario, digest, alert detail): drag handle on top, rounded top corners, soft light-grey sheet, dimmed and blurred page behind. **Centered modals** (Push Sentinel, Sparky) use the hard style: yellow header band, black outline, hard shadow.

## 3. Visual language
- **Two surface styles.** (a) **Hard**: white fill, 2 to 3 px black outline, large corner radius (about 20 to 24), hard offset shadow down and to the right, used for the header card, KPI tiles, the Trajectory/Calendar toggle bar, Forecast Horizon card, Sentinel and Sparky modals. (b) **Soft**: white or very light fill, thin light border, soft shadow, used for Simulate, Alerts cards, More list rows, bottom sheets.
- **Type**: heavy geometric sans (Plus Jakarta Sans 700 to 900) for titles and labels; **monospace** (JetBrains Mono) for every money figure and small data labels (dates, "Min:", run id).
- **Colours**: cream page `#FAF9F4`; white cards; black ink; slate secondary text; yellow `#F6F193` to `#FAF58D` (soft yellow) for primary and active; mint `#E5FDEF` banner fill, `#87EBAD` icon fill; green `#047857` text and `#11D37C` toggle; red/crimson for negatives and critical (`#D3003C`, text `#BE123C`); pink tint for danger panels; **purple `#8E00ED` / `#8000FF`** for everything AI and simulation (Lane 2 badges, Parse, Re-Generate, New Scenario button with a purple glow, priority toggle); blue (`#1D5CF0` area) for the "Apply This Recommended Action" button and inline links; amber for WARNING chips.
- **Badges**: small rounded chips with a black or coloured outline, uppercase: "GLASSOS" (yellow), "LANE 2 Guardrailed" (light purple), "LANE 3" (purple), "PRIORITY SENTINEL" (purple), "Guardrailed" (amber), "WARNING" (amber), "HIRING / INVOICE_DELAY / REVENUE_CHANGE / CAPEX / PAYMENT_ACCELERATION" (grey outline).
- **Toggles**: pill switches; on = green (`#11D37C`) or purple (priority), knob white; off = grey `#CBD5E1`.
- Prototype inconsistencies to NOT copy: dollar signs mixed with naira ("$20,000", "$16.5k", "$4,500/mo"); the Sentinel "Lockscreen Preview" and "History" tab labels are swapped against their content; after closing the Sparky sheet the Alerts page shows only the header; a shortfall of "-₦1,951,768,900" that is just balance minus a floor of ₦2,000,000,000.

## 4. Screens, in the order the recording shows them

### 4.1 Forecast tab (0:00 to 0:13; frames 1, 3, 5, 6, 7 and the last frame)
Top to bottom:
1. Header card (section 2).
2. **Runway banner** (mint fill, black outline, hard shadow): left a rounded-square icon with a check-circle; title "Runway Protected"; body "Cash balance remains safely above the ₦20,000,000 floor throughout 60 days." (A breach would presumably flip this to a red/pink state; not shown.)
3. **KPI grid**, 2 by 2 hard tiles:
   - "Available Cash" with a green dot top-right, value "₦48,250,000" (large mono), link-style caption "↗ Chase Checking (Live)" in green.
   - "60D Projected Low" with an orange flame icon, value "₦48,231,100", caption "Date: Oct 27" (date in bold).
   - "Projected Inflows" value "+₦143,500" in green, caption "Invoices & receivables".
   - "Projected Outflows" value "-₦153,600" in crimson, caption "Payroll, rent & vendors".
4. **View bar** (hard card): left a two-segment toggle "Trajectory | Calendar" (active segment black with yellow text for Trajectory; yellow fill with black text for Calendar); right a green round "+" button (add entry) and a black "Brief" button with a document icon.
5. **Forecast Horizon card** (hard, faint blue-grey gradient): title "FORECAST HORIZON" with a yellow "GLASSOS" chip; subtitle "Select your planning window to project runway"; right a 3-way segmented control "30D | 60D | 90D" (active 60D black with yellow text). Below: a summary row "60 Days: Standard quarter (captures Day 42 dip)" with mono "Min: ₦48231.1k" and a light-blue "History →" button. Then a **day card**: calendar chip "Day 47 · Oct 27", green outlined chip "Safe Solvency" with a check; big balance "₦48,231,100"; caption "Confidence Band: ₦48,227,535 – ₦48,234,665"; right column in crimson "↘ ₦-16,100 today" and "In: +₦1,150 · Out: -₦17,250"; a small rounded chip "-$16.5k: Scheduled Payroll". Then a **marker row** of three pills "Today (D1)" (pin icon), "Dip (D47)" (crimson fill, white text), "Day 60" (chequered flag icon), and a **timeline slider** (blue knob at the dip) with "Day 1 (Sep 11)" left, "Scrub timeline or tap graph" centre in blue, "Day 60 (Nov 9)" right.
6. **Calendar mode** (toggle = Calendar): a "CASH FLOW CALENDAR" card with a yellow icon tile, subtitle "Day-by-day cash runway & scheduled ledger commitments", a black "+ Add Entry" button; three stat tiles "Horizon 60 Days" (grey), "Below Floor 0 Days" (mint), "Cash Growth Days 52 Days" (mint); a filter row "FILTER: [All Days (60)] [⚠ Below Reserve (0)] [↗ Inflow Days (52)]" (active chip black). Then "INTERACTIVE DAILY CALENDAR MATRIX" with a layers icon and "Tap tile to inspect cash ledger"; a **7-column grid of day tiles**: each tile shows the day number, the balance in mono as "₦48250k", and the day's change "+0k", "-16k", "+19k" in green or crimson; the selected tile (11) is solid yellow with a black outline; tiles are mint-outlined (normal/inflow), grey-outlined (outflow day); a small blue or green dot at the tile corner marks a scheduled outflow or inflow (blue for outflow events on the 15th, 28th... green for inflow events). Month wraps (…, 30, 1, 2, …).

### 4.2 Simulate tab (0:13 to 0:27; frames 8, 9, 10)
- Soft card "Hypothetical Scenario Simulator" with a purple slider icon; subtitle "Baseline vs Hypothetical alternate future"; a pale purple note "Architecture Invariant: Scenarios never touch actual ledger actuals. They simulate alternate forward curves to give the owner early decision leverage."
- Card with legend "Baseline Actuals" (blue dash) and "Scenario (0 active)" (purple dash), right label "OVERLAID CURVE", an empty chart with a dashed purple line at the top and a dashed pink line below; footer "Scenario Low Point: ₦48,231,100" (purple mono) and "Delta vs Baseline: +₦0" (green).
- "SAVED SCENARIOS (5)" with the hint "Toggle switches to evaluate compounding impact". Five rows, each: slider icon tile, bold title, grey type chip, one-line description, an off toggle. Titles: "Hire 2 Additional Staff [HIRING] Onboard 2 fulfillment specialists at $4,500/mo each ($9,000 total payroll spike)."; "Acme Delays $32k by 30 Days [INVOICE_DELAY]"; "Sales Drop 20% (Seasonal Dip) [REVENUE_CHANGE]"; "Purchase Packaging Machine [CAPEX] One-time CapEx purchase of $14,000 on Day 20…"; "Accelerate Invoice Collection [PAYMENT_ACCELERATION] Offer 2% early settlement discount to pull forward $28,000 in receivables."
- Floating purple pill "+ New Scenario" with a glow, bottom right.
- **New Hypothetical Scenario sheet**: title with a purple "+" tile and subtitle "Simulate alternate futures without touching actual financial records"; a purple "AI Scenario Parser (Plain English)" panel with a "LANE 2 Guardrailed" chip, a text field "e.g. Hire 2 drivers next month at 150k each and delay rent by 15 days" and a purple "Parse" button; "SELECT ADJUSTMENT TYPE" 2 by 2 option cards (Hire / Staff Up selected in purple outline, Payment Delay, Capex / Equipment, Revenue Growth); fields "Scenario Name", "Description / Rationale", "Monthly Expense Δ" and "Monthly Revenue Δ" (both default 0), "One-Time Expense" (0) and "Expense Impact Day" (15); full-width purple "Add Scenario & Run Simulation" and a "Cancel" text button. (The sheet is cropped at the right edge in the recording.)

### 4.3 Danger Zone Push Sentinel modal (0:38 to 0:48; frames 11 to 17)
Opened from the bell or the More menu. Hard modal: yellow header band with a black bell tile, title "DANGER ZONE PUSH SENTINEL", subtitle "Custom background push alerts even when app is minimized", round X. Three tabs "Settings | Lockscreen Preview | History (2)" (active tab black). Footer: "Cancel" (outlined) and black "✓ Save Sentinel Settings".
- **Settings**: a pink card "Browser & OS Push Permission: DENIED" with a crimson bell tile, text "Notifications blocked in browser. Unblock in browser settings for lockscreen alerts." and a black "Enable Now" button; a card "Danger Zone Push Alerts" (green toggle ON) "Trigger instant push notification when cash falls below threshold"; a tan card "Notify When App is Minimized" with a "PRIORITY SENTINEL" chip and a purple toggle ON, long description about background monitoring and sound chime; "Custom Breach Trigger Threshold" with a crimson pill value "$20,000", a crimson slider and preset chips "$10k $15k $20k(active black) $25k $35k $50k"; "Notification Lead Time Window" with the readout "30 Days Out" and four big buttons "7 Days | 14 Days | 30 Days (active, light blue fill) | 60 Days"; "Alert Severity Sensitivity & Feedback" with chips "✓ Critical" (pink), "✓ Warning" (yellow), "Caution" (disabled grey) and two toggles "Executive Chime ON" (yellow) and "Haptic Pulse ON" (mint); a yellow card "TEST MINIMIZED PUSH DELIVERY" with an explanation and a black full-width "▶ Test Push Notification When Minimized".
- **Lockscreen preview** (shown under the History tab label): a dark navy phone-lock card, clock "9:41", "Monday, October 12", a white notification "VANGUARD FLOW · NOW" with a purple "BACKGROUND SENTINEL" tag, crimson title "CRITICAL: Projected Solvency Floor Breach", body "Cash balance drops to ₦48,231,100 on Oct 27 (Safety floor: $20,000).", footer "Window: 30d Advance Warning" and a blue "Tap to open Danger Zones →"; caption "Swipe up to unlock · Background Sentinel active".
- **History** (shown under the Lockscreen tab label): "Recent Danger Zone Push Logs (2)" with a crimson "Clear History"; two entries with mono timestamps and a purple chip "Delivered While Minimized": "Today at 08:30 AM CRITICAL: Projected Solvency Floor Breach", "Yesterday at 04:15 PM WARNING: Payroll & Vendor Outflow Collision".

### 4.4 Alerts tab (0:48, 1:37; frames 18, 23)
- Soft card "Operating Reserve Sentinel" with a crimson shield tile, "Floor set at ₦20,000,000" (later "₦2,000,000,000"), a black "🔔 Alert Push" button; inside a light panel "🛡 Rule: Solvency warnings trigger when projected cash falls below your configured **operating reserve** (including uncertainty bounds), never waiting until balance hits zero."
- Filter bar: segmented "All Alerts (0) | Unread / Active" (the active count shown as a crimson badge when 1), and an amber outlined "✨ Fix With AI" button.
- **Empty state** card: green check tile, "All Solvency Alerts Clear", "Your business maintain safe operating reserves throughout the entire projected window." (typo in the prototype: "maintain").
- **Alert row**: amber tile with a warning triangle, amber chip "WARNING", title "Safety Reserve Depletion Alert", "Projected date: Oct 27 · Deficit below reserve: -₦1,951,768,986" (mono, crimson), blue link "View details & recommended action →", chevron.
- **Alert detail sheet** (1:35): amber "WARNING SEVERITY ALERT" chip, title "Safety Reserve Depletion Alert", close X; a summary card with rows "Projected Date / Oct 27 (Day 47)", "Projected Cash Balance / ₦48,231,100", crimson "Operating Reserve Shortfall / -₦1,951,768,900", "Linked Forecast Run / fc_run_829 (Deterministic)" (mono pill); "IDENTIFIED ROOT CAUSES" with three crimson-dot rows ("Receivables lag on overdue commercial invoices", "Mid-month operational expenses: Payroll, Lease & Supplier POs", "Fixed statutory liabilities (Corporate quarterly tax on Day 45)"); a purple panel "AI Alert Explanation (Guardrailed)" with a purple "Explain Alert" button; a blue panel "Recommended Practical Action" with a "Factoring" chip, "Factor Acme Global Invoice #089", "Immediate +$27,200 cash advance (85% of $32,000 face value)", "Estimated Impact: +₦27,200" (green), a blue full-width button "Apply This Recommended Action →"; a black button below (cut off).

### 4.5 Weekly Executive Digest sheet (1:10; frames 19, 20)
Opened from "Brief" or the More menu. Sheet title with a purple document tile and "LANE 2 Guardrailed" chip, subtitle "Automated weekly summary explaining deterministic model findings", close X. Purple full-width "✨ Re-Generate Weekly Digest" and a "Close" text button. Generated content: a header strip "Week of Sep 07, 2026 – Sep 13, 2026" with an amber chip "CAUTION RUNWAY"; "EXECUTIVE SYNTHESIS" paragraph; "KEY DIAGNOSTIC OBSERVATIONS" (three blue-dot bullets: DSO up 4.2 days, payroll and tech commitments 100% predictable, overdue exposure concentrated in Acme Global INV-2026-089 ₦32M 19d overdue); "RECOMMENDED TACTICAL MOVES" in a purple panel with three check-circle rows (execute 85% invoice factoring +₦38.2M, defer warehouse equipment capex, maintain hiring freeze until buffer exceeds ₦25M).

### 4.6 More tab (1:12, 2:06 to 2:08; frames 21, 24, 25)
A grouped list of soft rows (icon tile, bold title, grey subtitle, chevron), each group under a small caps grey heading:
- (cut off at the top) …
- "Invoices & Receivables" 5 invoices · Status & factoring eligibility (green dollar tile); "Pre-Shaped Visualizations [LANE 3]" Forecast band, aging, categories, and accuracy metrics (purple layers tile).
- **AI & EXECUTIVE BRIEFS (LANE 2)**: "Weekly Executive Digest [Guardrailed]" AI-synthesized weekly observations & recommended moves (amber sparkle tile).
- **INTEGRATIONS & OPEN BANKING**: "Provider Connections" 4 active (Mono, Plaid, QuickBooks) (blue link tile).
- **BUSINESS & GOVERNANCE**: "Business Settings" Operating reserve floor (₦20,000,000) & currency; "Team & Permissions" 4 members · Role matrix; "Audit Log" 4 append-only security & financial events.
- **ACCOUNT & PREFERENCES**: "Executive Profile" Sarah Jenkins; "Push Sentinel Settings" Solvency breach thresholds (bell tile); crimson "Sign Out" End active session.
The More tab's active pill is yellow; the reserve text in "Business Settings" updates live (₦20,000,000 to ₦2,000,000,000) after the reserve is changed.

### 4.7 Sparky AI Co-Pilot sheet (2:15 to 2:33; frames 26 to 32)
Hard modal opened from the floating pill or the header "Sparky AI" button. Yellow header: black lightning tile with a green dot, title "SPARKY AI CO-PILOT", black chip "⚡ LIVELY CFO", subtitle "High-Energy Decision Engine & Growth Coach", round refresh and close buttons. A KPI strip of four mini tiles: "CASH BANK ₦48.3k" (mint), "RUNWAY 60 Days" (light blue), "DIP POINT ₦48231.0k" (pink), "SAFETY FLOOR ₦2000000k" (yellow). Chat: assistant avatar (black bolt tile), a hard-outlined bubble with a yellow heading "⚡ SPARKY'S STATUS: Ready to Accelerate Cash Flow & Growth!", emoji-heavy body naming the cash and the "Day 42 dip", time "03:34 PM" and a chip "🎯 98% Strategic Conviction"; "SPARKY'S RECOMMENDED MOVES:" with two rows: "Factor Overdue Invoices (+₦38,250)" with an "⚡ Execute" button that turns into a green "✓ Applied!", and "View Action Playbook" with "Execute". After the refresh button: a new bubble "SPARKY'S VERDICT: Let's Make It Happen!" "Refreshed and ready to roll! What business decision are we locking down next?". A horizontally scrolling row of quick prompts: "Should I hire right now?", "How do I kill the Day 42 dip?", "Should we factor invoic…". Input row hidden.

## 5. Mapping to the real backend (what can be built honestly)

| Prototype piece | Real data available? | Notes |
|---|---|---|
| Header card: business name, bell badge, gear | Yes: business name; badge = open alerts (`GET /alerts`) | User name, avatar, plan chip "Vanguard Flow", "Telemetry" have no source (no profile API). |
| Runway banner | Yes: forecast `first_breach_day` and reserve | Horizon must be 7, 14, 30 or 90 (not 60). Experimental label stays. |
| Available Cash tile | Yes: cash-position latest balance | Caption "Chase Checking (Live)" has no source; use the real account name only if an accounts read exists (`GET /accounts`). |
| Projected Low tile + date | Yes: min of forecast band/median over the horizon | Same experimental caveat. |
| Projected Inflows / Outflows | Partly: `GET /forecasts/latest` points have `net_kobo` only; the cash-flow chart has real past in/out | Cannot split forecast in/out honestly; show last-week actuals instead, labelled. |
| Trajectory chart | Yes: forecast chart (built) | |
| Calendar matrix (balance per day, change per day) | Yes: forecast points (median balance, net) | "Scheduled" dots have no source (scheduled items are not built). Below-floor and inflow-day counts derive from points. |
| Day card, markers (Today, Dip, End), scrubber | Yes: derived from forecast points | "Scheduled Payroll" chip: no source. |
| "Confidence Band" text | Yes: lower/upper | Band coverage is not calibrated; say experimental. |
| Add entry "+" | No: there is no create-transaction endpoint | |
| Brief / Weekly Executive Digest | No: AI lane is Phase 2 and was decided demo-data only | |
| Simulate tab, scenarios, AI parser | No: nothing in the backend | |
| Push Sentinel (thresholds, lead time, chime, haptic, test push, history) | No: no push service, no per-user alert settings | The reserve itself exists (`operating_reserve_kobo`). |
| Alerts tab, sentinel card, rule text, alert list, active filter | Yes: alerts API (built) | "Floor set at ₦X" = reserve. "Unread" has no field; use open vs acknowledged. |
| Alert detail: date, projected balance, shortfall, linked run id | Yes: `first_breach_day`, `median_kobo`/`lower_kobo`, `reserve_kobo`, `forecast_run_id` | The prototype's shortfall figure is not a model output; the real fields allow "reserve minus projected low". |
| Root causes, AI explanation, factoring "recommended action", Apply | No | Presenting an invented cause or a factoring offer as advice would be fabricated. |
| Invoices & Receivables, Visualizations, Provider Connections, Team & Permissions, Audit Log, Executive Profile | Partial: connections and members/audit exist server-side but their read routes were not checked for the app; invoices do not exist | |
| Business Settings (reserve) | Yes (built) | |
| Sign out | Yes (built) | |
| Sparky AI sheet, quick prompts, "98% Strategic Conviction", Execute/Applied | No | A fake confidence figure conflicts with the experimental rule. |
| Floating "Top" button, floating Ask pill | UI only | The Ask pill needs a feature behind it. |

## 6. Reuse already in the app
Tokens (paper, ink, yellow, mint, leaf, sky, pink tint, tan), hard shadow `HardCard` and `HardButton`, JetBrains Mono for figures, Plus Jakarta Sans for text, `AsyncView`, forecast/alerts/charts providers, naira formatting, business switching and reserve editing. Missing for this design: the purple accent, a soft surface style, the yellow pill bottom navigation with a badge, bottom-sheet and modal shells, the day-tile grid, the scrubber, chips and toggles in the prototype style, and the floating buttons.
