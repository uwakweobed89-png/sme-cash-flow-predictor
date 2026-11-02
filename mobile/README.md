# Solvix mobile

Flutter app (Android first) for the Solvix cash flow API. Application id `com.example.solvix`
(placeholder prefix, change before any Play release).

## Design tokens proposal (M6 Task 2, revised 2026-11-02)

STATUS: APPROVED by the owner on 2026-11-02. Implemented: tokens and theme
(`lib/core/theme`), bundled fonts (`assets/fonts`, both SIL Open Font License 1.1, license
files alongside), `HardCard` and `HardButton` with the press motion (`lib/shared`). Not yet
done: splash, onboarding and login screens. Not verified: how the fonts and the `wght` axis
render on a real Android device (tests cannot see glyphs).

Decision (owner, 2026-11-02): match the AI Studio prototype's look. Four prototype pages are
the design reference: splash (`SplashScreen.tsx`), onboarding (`OnboardingFlow.tsx`), login
(`AuthScreen.tsx`) and the dashboard (`HomeDashboardView.tsx`). Other screens (forecast,
alerts, transactions, settings) reuse the same tokens. The prototype's brand-name suggestion
control (top left chip, `BrandSuggestionsModal`, `brandPresets.ts`) is NOT ported: the name is
Solvix. The prototype folder itself is left untouched.

### Look (taken from the prototype)

- Warm paper background `#FBF9F4` with a faint dot-grid pattern.
- Heavy black outlines (2 to 3.5dp) on cards, buttons and chips.
- Hard offset shadows with no blur: 2dp for small controls, 3dp for cards, 6dp for the
  largest panels, in pure black.
- Pressed state: the control moves 2dp down and right and the shadow disappears.
- Rounded shapes: 8dp controls, 16dp cards, 40dp for large panels.
- Sticker-like badges in soft fills: yellow, green, red (onboarding slides use these).

### Colors

| Token | Hex | Use |
|---|---|---|
| `paper` | `#FBF9F4` | Screen background |
| `ink` | `#000000` | Outlines, shadows, headings |
| `slate` | `#475569` | Secondary text (7.20 on paper) |
| `emerald` | `#047857` | Positive amounts, text on paper (5.21) |
| `sapphire` | `#2563EB` | Links, forecast median line (4.91 on paper) |
| `alert` | `#E11D48` | Alerts and negative amounts |

Decorative fills (never text): yellow `#FFE600` and `#FEF08A`, mint `#00F5A0`, sapphire fill
`#3B82F6`, pink tints `#FEE2E2`, tan `#EDE8DF`, card `#FFFFFF`. Black text on each of these
passes (yellow 16.57, mint 14.57, `#3B82F6` 5.71).

Contrast (WCAG formula, computed 2026-11-02) shows where I depart from the prototype, and
only here:
- `slate-400` text (`#94A3B8`, 2.44 on paper) fails. Use `slate` for any readable text.
- `slate-500` (`#64748B`) is 4.52 on paper, barely passing; I use `slate` instead.
- `rose-600` (`#E11D48`) is 4.46 on paper (just under) and 4.70 on white. On paper, alert text
  uses a slightly darker `#BE123C` (5.97); the brighter value stays for fills and icons.
- Money is never signalled by color alone: outflows also carry a minus sign.

### Type

- Plus Jakarta Sans for display and body, JetBrains Mono for amounts and small labels, as in
  the prototype.
- Both bundled as app assets so the app never fetches fonts at runtime. NOT done yet: font
  files not downloaded, licenses not checked (I believe both are SIL Open Font License,
  unverified).
- Scale (sp): 12 caption, 14 body small, 16 body, 20 title, 24 heading, 32 balance figure.

### Spacing

8dp grid: 8, 16, 24, 32, 48. A 4dp step is allowed for hairlines and icon gaps only, named
`hairline`.

### Signature element

The prototype's own: the outlined, hard-shadowed tile and the Solvix "S" monogram (from
`BrandMonogram.tsx`, redrawn as a Flutter vector so it never depends on a network image).

### States

Hover and focus: focus is a 2dp `sapphire` ring outside the black outline. Pressed: the
translate-and-lose-shadow motion above. Disabled: 50 percent ink, label kept, reason shown
in text. Reduced motion respected (see splash below).

### Splash and onboarding (new work, not in the M6 plan yet)

- Splash: logo on paper with the prototype's pop animation, auto-advance after about 4s, tap
  to continue. Reduced motion shows the final logo frame with no animation. The prototype's
  "VANGUARD SECURE" label is dropped.
- Onboarding: 3 slides with a sticker badge, title, subtitle and an image, Skip and Next.
  Needs the three `onboard_*` images from the prototype copied into the app (about three
  JPEGs; sizes not checked).
- Copy conflict to decide: the prototype slide text says things like "Detect shortfalls weeks
  in advance and defend your solvency". M6's rule is that copy never says "predicts" or
  "will run out", and forecasts are labelled Experimental. I would reword the three slides to
  fit; you approve the wording.
- Login (`AuthScreen.tsx`, 578 lines): I will port only email and password sign-in, since the
  API supports only Supabase sign-in. Anything else on that screen (social buttons, signup
  steps) is not wired and would be left out unless you say otherwise.

### What I need from you

Approve the palette and the contrast changes above, the splash and onboarding scope, and the
reworded-copy approach. After approval I add the failing contrast and spacing test, then
build `AppTokens` and `buildTheme`.
