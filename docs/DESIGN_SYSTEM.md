# InTerm Design System

> **Status:** Approved 2026-12-05 (Sprint 14, `BL-003`, SRS v2.2 §3.1–3.2). Applied to every surface, in Rounds 1–9 plus a final round:
> - **Round 1:** top bar, pills, window controls, workspace strip, dock.
> - **Round 2:** modal frame and Options menu.
> - **Round 3:** Liquid Glass material, taller dock, drag the window from empty Process Stack space.
> - **Rounds 4–9:** caption capsule over the DWM ghost glyphs, workspaces stack, accents.
> - **Final round:** drawer and maximized-pill headers, tasks popover, toasts, Inspector, Safe Exit. Every round is audited with `scripts/ui-shots.ps1` and `scripts/ui-perf.ps1`.
> **Scope:** independent of the UI technology. Tokens and rules are written as values and behaviour, not CSS. v1.x implements them in `frontend/styles/glass.css`, and any future UI must implement the same tokens.

---

## 1. Principles
1. **The terminal is the content; everything else is a frame around it.** Bars, pills and controls stay quiet until they carry information. A screenshot of an idle InTerm should look calm.
2. **Color means state.** Hue is reserved for status: running, attention, error, agent, accent. Decoration never uses status colors, and a status color always means the same thing.
3. **One way to do each thing.** One button system, one icon set, one radius per component size, one easing curve. When two surfaces look different, it's because they do different things.
4. **Aero body, Liquid Glass material, never glow.** Pills are round glass bubbles and buttons are pressable glass (§3.8): clear fills, a lit rim, the Acrylic/Mica backdrop showing through. All static paint. No glows, neon borders or animated shadows.
5. **Motion explains, never decorates.** Animate only to show that something appeared, moved or needs you. Nothing animates forever except a pill that is waiting for the user.
6. **Short words.** Sentence case, short labels, with shortcuts shown in tooltips rather than placeholder essays.
7. **Efficient by construction.** Styles must be cheap: no `backdrop-filter` stacking on small elements, no infinite animations on idle state, no per-tick DOM replacement (AGENTS.md guardrail 4).

## 2. Audit baseline (Draft 1, `build/ui-shots/before`)
| Measure | Today | Target |
| :--- | ---: | ---: |
| Distinct `border-radius` values | 12 | 5 tokens |
| Distinct font sizes (incl. half pixels: 10.5, 11.5, 12.5, 13.5, 14.5) | 11 | 5 tokens |
| Distinct `gap` values | 9 | spacing scale |
| Distinct color literals in `glass.css` | 213 | role tokens only |
| `box-shadow` declarations / gradients | 33 / 26 | 2 elevations / backdrop only |
| Keyframe animations (incl. an infinite red pulse on crashed pills) | 10 | 5, none infinite except attention |
| Inline `style="…"` attributes in TS/HTML | 33 | 0 |
| Unicode glyphs used as icons (`✕ × ↻ ⤢ ⤡ ↗ ⚠ ✓ ✗ ⎇ ⋯ ❯ 📁 □ ─`) | ~20 | 0: one SVG set |

**What the screenshots show:**
- **Top bar:** every pill is a heavy bordered capsule with its own ↻ / × glyphs, so four pills mean eight tiny buttons. The window controls are boxed buttons instead of Windows caption buttons. The Menu button competes with the pills.
- **Workspace strip:** six bordered buttons in three different tints (teal *web*, amber *Tasks*, neutral), plus a bare `×` whose meaning ("hide chips") is invisible.
- **Dock:** the placeholder is a sentence of shortcuts ("Enter: foreground · Ctrl+Enter: stack · @ to tag output · Tab: path/history"), and a second shortcut chip repeats it.
- **Drawer:** ⤢ / ↻ / ✕ glyph buttons, *Kill* tinted red at rest, *Hide* with no icon.
- **Options:**
  - every row is a boxed card, so the screen is all borders;
  - selects use the monospace font;
  - buttons come in four tints per row (blue *Open*, plain *↗ New Window*, plain *Rename*, red *×*);
  - section titles are ALL CAPS;
  - labels are verbose ("Workspaces & Essential Options", "Light (Tokyo Night Light)").
- **Inspector:** values are cut off with "…", and the headings in accent mono fight with the values.
- **Toasts:** `⚠` glyphs, three tinted buttons, a `(COMMAND)` enum leaking into the title.

## 3. Tokens
Names are written as `group.name`. In CSS they become `--group-name`.

### 3.1 Spacing (4 px base)
| Token | px | Typical use |
| :--- | ---: | :--- |
| `space.1` | 2 | icon-to-text nudge, badge padding (vertical) |
| `space.2` | 4 | tight gaps inside a control |
| `space.3` | 6 | gap between pill content items |
| `space.4` | 8 | default gap between controls |
| `space.5` | 12 | control padding (horizontal), list row padding |
| `space.6` | 16 | section padding, bar padding |
| `space.7` | 24 | modal padding, gap between sections |
| `space.8` | 32 | large separations (rare) |

### 3.2 Radius
| Token | px | Use |
| :--- | ---: | :--- |
| `radius.xs` | 4 | badges, keycaps, port chips |
| `radius.sm` | 6 | buttons, inputs, selects, list rows |
| `radius.md` | 8 | popovers, menus, toasts, Inspector cards |
| `radius.lg` | 12 | modals, drawer, takeover |
| `radius.full` | 999 | **pills only** (the capsule is InTerm's signature) and dot indicators |

### 3.3 Type
UI font: `Segoe UI Variable Text` → `Segoe UI` → system. Mono: `Cascadia Code` → `Cascadia Mono` → `Consolas`. Mono is used **only** for commands, paths, ports, numbers and terminal text, never for labels or controls.

| Token | Size / line height | Weight | Use |
| :--- | :--- | :---: | :--- |
| `type.caption` | 11 / 14 | 400 | hints, secondary meta (elapsed time, counts) |
| `type.body-sm` | 12 / 16 | 400 | controls, pill labels, list secondary text |
| `type.body` | 13 / 18 | 400 | default UI text, dock input |
| `type.title` | 14 / 20 | 600 | modal and drawer titles, section headers |
| `type.display` | 18 / 24 | 600 | rare: empty states |
| `type.mono` | 12 / 16 (terminal: 13 / 1.25) | 400 / 600 | commands, paths, ports |

Section headers are **sentence case** (`type.title` in `text.secondary`), not uppercase with letter-spacing.

### 3.4 Color roles
A role is defined once per theme. Status colors come in three steps: `fg` (text, icons, dots), `soft` (tinted background) and `line` (borders at state).

| Role | Dark | Light | Meaning |
| :--- | :--- | :--- | :--- |
| `surface.window` | `rgba(12,14,20,0.18)` over the backdrop | `rgba(246,247,250,0.22)` | the window body; the backdrop shows through |
| `surface.bar` | `rgba(16,18,24,0.62)` | `rgba(250,251,253,0.66)` | top bar, workspace strip, dock |
| `surface.raised` | `rgba(22,24,31,0.86)` | `rgba(255,255,255,0.88)` | drawer, popovers, toasts, modals |
| `surface.hover` | `rgba(255,255,255,0.06)` | `rgba(15,23,42,0.05)` | hover on any control or row |
| `surface.active` | `rgba(255,255,255,0.10)` | `rgba(15,23,42,0.08)` | pressed and selected |
| `line.subtle` | `rgba(255,255,255,0.08)` | `rgba(15,23,42,0.08)` | dividers, resting borders |
| `line.strong` | `rgba(255,255,255,0.16)` | `rgba(15,23,42,0.16)` | input borders, focused containers |
| `text.primary` | `#E8EBF1` | `#1B2130` | |
| `text.secondary` | `rgba(232,235,241,0.70)` | `rgba(27,33,48,0.70)` | |
| `text.tertiary` | `rgba(232,235,241,0.46)` | `rgba(27,33,48,0.50)` | hints, placeholders (still ≥ 4.5:1 on `surface.raised` for body sizes) |
| `accent` | `#7B9FD4` (Round 4: the bright cyan clashed with the dark theme) | `#2E7DE9` (the original blue, matching the app icon family) | **one accent:** focus ring, primary action, prompt chevron, links |
| `status.running` | `#3DD68C` | `#14874F` | running dot, healthy |
| `status.attention` | `#F5A524` | `#A15C00` | AWAITING_DECISION, port conflict |
| `status.error` | `#F2686A` | `#C2332F` | crashed, failed, destructive |
| `status.exited` | `rgba(232,235,241,0.40)` | `rgba(27,33,48,0.40)` | exited clean |
| `status.agent` | `#B794F6` | `#6D3FC0` | agent-owned pills (FR-22) |

`soft` = the `fg` at 14% alpha (dark) or 12% (light). `line` = the `fg` at 40%. Terminal ANSI colors stay with the xterm themes; the background stays `#00000000` (guardrail 1).

### 3.5 Elevation (two levels, no glows)
| Token | Dark | Light | Use |
| :--- | :--- | :--- | :--- |
| `elevation.1` | `0 1px 0 rgba(255,255,255,0.04) inset, 0 4px 12px rgba(0,0,0,0.22)` | `0 1px 0 rgba(255,255,255,0.6) inset, 0 4px 12px rgba(15,23,42,0.08)` | popovers, menus, drawer |
| `elevation.2` | `0 1px 0 rgba(255,255,255,0.05) inset, 0 16px 40px rgba(0,0,0,0.38)` | `0 1px 0 rgba(255,255,255,0.7) inset, 0 16px 40px rgba(15,23,42,0.16)` | modals, toasts |

Bars and pills have **no shadow**. Glass is expressed by `surface.*` translucency plus `line.subtle`. One `backdrop-filter: blur(20px) saturate(160%)` is allowed per **layer** (bar, drawer, modal), never on small elements like pills or chips.

### 3.8 Liquid Glass material on a Frutiger Aero body (Rounds 2–3, developer direction 2026-12-05)
The *body* is Aero: round bubbles, a thick Process Stack, buttons that look pressable. The *material* is Liquid Glass: clear and translucent, so Acrylic/Mica shows through, with light caught on the edges rather than a painted shine.

| Token | Use |
| :--- | :--- |
| `lg-fill` / `lg-fill-bubble` | a nearly clear fill (dark 4.5–6% white, light 24–28% white) |
| `lg-sheen` | a soft top-down sheen that fades out by 55% (no hard split) |
| `lg-edge` / `lg-edge-hover` | a hairline edge |
| `lg-depth` / `lg-depth-sm` | the rim: bright inset highlight top-left, faint one bottom-right, a soft inner glow and a small drop shadow |
| `gloss` / `gloss-bubble` | the composed layers components use; tints go under them (`background: gloss, tint`) |
| `field` / `field-shadow` | recessed inputs and code blocks |

The bars are translucent too (`surface.bar` 30% dark, 36% light) so the window material carries through. All of it is static paint: no `backdrop-filter`, no animation.

### 3.6 Motion
| Token | Value | Use |
| :--- | :--- | :--- |
| `motion.fast` | 100 ms | hover and press feedback |
| `motion.base` | 180 ms | enter and exit of popovers, toasts, pills |
| `motion.slow` | 260 ms | modals, takeover |
| `motion.ease` | `cubic-bezier(0.2, 0, 0, 1)` | everything (one curve) |

**Allowed animations (the complete list):**
- `enter` (fade + 4 px rise) and `exit` (fade);
- `attention` blink: FR-6, the **only** infinite animation, in `status.attention`;
- `agent-arrival`: FR-22, a single cyan → `status.agent` flash, 1.3 s;
- `activity`: FR-19, a single soft highlight, 650 ms.

The infinite red pulse on crashed pills is removed: error is a static state. `prefers-reduced-motion` turns `attention` into a static ring and removes every other animation.

### 3.7 Iconography
- **One SVG set: Lucide** (ISC license, credited in `THIRD_PARTY_NOTICES.md`), **inlined** as a small icon module, with no runtime dependency and no font.
- 16 px in controls and 14 px inside pills; 1.5 px stroke; `currentColor`.

| Today | Icon |
| :--- | :--- |
| `✕` / `×` close, kill, remove | `x` |
| `↻` restart | `rotate-cw` |
| `⤢` / `⤡` maximize / minimize (drawer) | `maximize-2` / `minimize-2` |
| `↗` open in new window | `external-link` |
| `⚠` collision | `triangle-alert` |
| `✓` / `✗` agent status | `check` / `x` (inside a status-colored dot) |
| `⎇` branch | `git-branch` |
| `↑` / `↓` ahead / behind | `arrow-up` / `arrow-down` |
| `📁` explorer | `folder` |
| `⋯` overflow | `ellipsis` |
| `❯` prompt | `chevron-right` (accent) |
| caption `─` `□` `✕` | the Windows caption glyphs from the system icon font (Segoe Fluent Icons, falling back to Segoe MDL2 Assets): minimize, maximize/restore, close. Native look at zero cost. |

The text ellipsis `…` stays as text for truncation and pending states; it isn't an icon.

## 4. Components
### 4.1 Button
| Variant | Rest | Hover | Use |
| :--- | :--- | :--- | :--- |
| `default` | `surface.hover` fill at 0, `line.subtle` border | `surface.hover` fill | most actions |
| `primary` | `accent` fill, dark text | +6% lightness | **at most one per surface** (e.g. *Set up*, *Focus existing*) |
| `danger` | like `default`, `status.error` text | `status.error.soft` fill | destructive actions (kill, remove, run anyway) |
| `ghost` | no border, no fill | `surface.hover` | icon buttons in dense places (pill actions, row actions) |

- Heights: 28 px (default), 24 px (small, inside rows and pills). Padding `space.5`; icon + label gap `space.3`.
- Icon-only buttons are square and have a tooltip with the shortcut.
- Focus is visible on every button: a 2 px `accent` ring with a 2 px offset.

### 4.2 Pill (Top Bar)
- **Anatomy:** status dot · index (`text.tertiary`, `type.caption`) · label (`type.body-sm`, mono when it's a command) · optional port chip · elapsed time (`type.caption`, `text.tertiary`) · actions.
- **Rest:** a 42 px glossy bubble (`gloss-bubble`, `gloss-border`, `gloss-shine-bubble`). The top bar is 64 px: it is the Process Stack, not a tab bar, and is thick on purpose.
- **Actions** (restart, close) are `ghost` icon buttons, **visible on hover, on focus, and on the active pill only**, so four idle pills show four labels, not eight glyphs.
- **State is the border and the dot:**
  - running: dot `status.running`, neutral border;
  - attention: `status.attention.line` border + blink;
  - error: `status.error.line` border, static;
  - exited: dimmed text;
  - agent: `status.agent.line` border plus the `agent · <owner>` badge.
- **Active (shown in the drawer or takeover):** `surface.active` fill + `line.strong` border.
- The edge fades (BL-002) stay.

### 4.3 Window caption controls
Options (`settings` icon) and the Windows caption glyphs float together in one squared capsule (48 px tall, `radius-lg`; its top edge at y 8 clears the DWM maximize glyph), vertically centred in the 64 px bar and 12 px from the right edge. **Keep that position and its near-opaque backing (`caption-backing`):** DWM still paints its own caption glyphs about 11–21 px from the top in the right-most ~140 px of the extended frame (guardrail 1 keeps `WS_SYSMENU` and the -1 margins), and the capsule is what hides them. It wears the buttons' glass (`gloss` + `gloss-shine` rim) over a frosted fill (`caption-backing`). The fill is about 98% opaque in the top 18 px, where the ghost glyphs fall, and fades to about 50% below. That reads as frosted glass without any `backdrop-filter`. Each button is a 34 px glass button on hover (`radius-md`); close turns to red glass (`#C42B1C`). The terminal cursor and selection use `accent` too.

### 4.4 Workspace strip
- Left: path (mono, `text.secondary`) and a branch chip (`git-branch` icon + counts, colored only by meaning: staged `status.running`, modified `status.attention`, untracked `text.tertiary`).
- Right: quick actions as glass buttons with icon + short label: *web* (default task) shows `play`; *Tasks*, *Code*, *Explorer*, *Workspaces*. No per-button tints. The "hide chips" control is an `eye-off` icon button with a tooltip (restore: `ellipsis`), not a bare `×` glyph.

### 4.4.1 Saved workspaces stack
A collapsible column of equal-width (320 px) glass bubbles rising from the Workspaces button: *Bookmark current* and *Add folder…* as a pair on top, then one bubble per workspace (name, mono path, status dot; the current one gets an accent dot and edge). *Open in a new window* appears on hover. Bubbles float over terminal text, so they carry `surface.raised` under the glass instead of a per-bubble blur.

### 4.5 Dock (command input)
- Placeholder: **"Run a command"**. Shortcut help lives in one subtle keycap group on the right that **changes with context**:
  - idle: `Enter` run · `Ctrl+Enter` stack;
  - while a suggestion is shown: `Tab` accept;
  - with an `@` tag: the tag hint.
- Prompt chevron in `accent`. The input is `type.body` mono.
- Suggestions popover: `surface.raised`, `elevation.1`, `radius.md`. Rows are `radius.sm` with a `surface.hover` highlight. The match is highlighted with `accent` text (no underline). The source badge (`task` / `history`) is a `type.caption` text label, not a tinted chip.

### 4.6 Drawer and takeover header
- Title row: status dot, label (`type.title`), workspace tag and port as `radius.xs` chips.
- Actions on the right: `ghost` icon buttons with tooltips (*Maximize*, *Restart*, *Kill*, *Hide*). *Kill* is `danger` only on hover; at rest all four look the same.

### 4.7 Popover / menu
`surface.raised`, `line.subtle` border, `elevation.1`, `radius.md`, padding `space.2`. Rows are 28 px with `radius.sm` and `space.5` horizontal padding.

### 4.8 Modal (Options, Inspector, Safe Exit)
- `surface.raised`, `elevation.2`, `radius.lg`, padding `space.7`, max width 720 px (Options), 880 px (Inspector), 440 px (Safe Exit). The header is a glossy band. **No `backdrop-filter`** on the card or the backdrop (measured: ~4 points of a core and 42 MB while open, for a barely visible effect).
- Header: title (`type.title`) + close icon button.
- Body sections are separated by `space.7` and a sentence-case header. Each section's rows sit in **one glass group** (`radius.md`), divided by `line.subtle`, not one box per row.
- Footer: actions right-aligned, with the primary action last.
- Backdrop: `rgba(0,0,0,0.32)` dark / `rgba(15,23,42,0.18)` light, without a blur stack.

**Options specifics:**
- Title "Options", with the version in `type.caption`.
- Saved workspaces: a list whose rows show *Open* as `primary`-text, and *New window*, *Rename* and *Remove* as `ghost` icon buttons revealed on row hover.
- Selects use the UI font, with short option labels ("Light", "Dark"; "Acrylic", "Mica", "Solid").

**Inspector specifics:**
- Cards with `radius.md`, `line.subtle`.
- Card title in `type.body-sm` 600 `text.primary`, complexity in `type.caption` mono `text.tertiary`.
- Values never truncate: long values wrap, or show the first items plus "+N more".

### 4.9 Toast
Bottom-right, `surface.raised`, `elevation.2`, `radius.md`, width 380 px.
- **Anatomy:** an icon in the status color, a title (`type.body` 600), one line of body text, actions.
- **Actions:** at most one `primary`; the others `default`; destructive ones `danger`.
- **Collision:** title "Already running", body "`npm run dev` is running in pill 1", actions *Focus* (primary) · *Restart* · *Run anyway* (danger).
- **Agent setup:** title "Connect AI agents?" (or the agent names), one sentence, actions *Set up* (primary) · *Not now*.

### 4.10 Badge and chip
`radius.xs`, `type.caption`, padding `space.1` / `space.3`. A status `soft` fill only when the badge *is* a status (port = `status.running.soft`); otherwise `surface.hover` with `text.secondary`.

## 5. Copy rules
- Sentence case everywhere ("Saved workspaces", "New-pill view").
- Labels: 1–3 words. Descriptions: one short sentence, or none if the label is clear.
- Never show internal enums (`COMMAND`, `AWAITING_DECISION`) to the user. Map them to words ("Command already running", "Waiting for you").
- Shortcuts go in tooltips and the dock's context hint, never in placeholders.

## 6. Guardrails (unchanged, non-negotiable)
- Translucency (AGENTS.md guardrail 1):
  - `#00000000` xterm backgrounds;
  - backdrop and DWM code untouched;
  - `surface.window` stays translucent in both themes.
- In-place DOM patching for polling UIs (guardrail 4): the restyle changes classes and CSS, not the update strategy.
- Accessibility:
  - text contrast ≥ 4.5:1 for body sizes on `surface.raised` and `surface.bar` (checked per round);
  - focus ring on every interactive element;
  - hit targets ≥ 24 px;
  - `prefers-reduced-motion` respected.

### 6.1 Resource efficiency (budgets, measured every round)
Efficiency is a product requirement, not a polish item. Measured with `scripts/ui-perf.ps1`: the same fixture renders in headless Edge, and the script reports CPU and private memory. Numbers are compared between rounds on the same machine, because headless rendering has no GPU and exaggerates paint and blur costs.

| Rule | Why |
| :--- | :--- |
| **Idle = still.** With no pill waiting, nothing animates. That includes crashed pills (a static error state) and any decorative loop. | Any running animation keeps the compositor (and often paint) busy at 60 fps forever. |
| **Animate only `opacity` and `transform`.** Never animate `box-shadow`, `background-color`, `border-color`, `filter` or sizes. | Those run on the compositor without repainting; the others repaint every frame. |
| **The attention blink is a separate layer that only changes opacity.** A ring and dot fade in and out on a pseudo-element; the pill itself doesn't change. | It's the only infinite animation, and it can run for minutes while an agent waits. |
| **`backdrop-filter` only on overlays** (drawer, open popover, open modal, toast), at most one per overlay. **Never on bars, pills, chips, buttons or rows.** | Every blurred element is a separate GPU blur pass, recomputed whenever anything beneath it changes. The bars sit in normal layout with nothing of the page behind them; the desktop behind the window is composited by DWM and is invisible to `backdrop-filter`, so a blur there costs a pass and blurs nothing. |
| **No `will-change` at rest.** Add it only while an element animates, if at all. | It reserves GPU memory per element. |
| **Transitions are short and specific** (`transition: opacity 100ms`), never `transition: all`. | `all` transitions repaint-heavy properties by accident. |
| **No per-tick DOM replacement** (guardrail 4), and no layout reads inside animation loops. | Layout thrashing costs more than any style. |

**Budgets:**
- `idle` surface: **≥ 90% less CPU** than the `before` baseline (target ≈ 0: a still page).
- `main` surface (one pill waiting): at most **one third** of the `before` CPU.
- Private memory: no increase over `before`.

**Method:** 3 runs × 20 s, dark theme. `ui-perf.ps1 -Blank` measures an empty page, which is headless Edge's own cost (15.1% of one core, 355 MB on the dev machine). InTerm's cost = surface − blank.

| Run (2026-12-05) | `idle` CPU / memory | `main` CPU / memory | InTerm's own CPU (idle / main) |
| :--- | :--- | :--- | :--- |
| `before` | 39.9% / 527 MB | 62.5% / 701 MB | ≈25% / ≈47% |
| `round-1` | 13.4% / 397 MB | 19.1% / 413 MB | **≈0** / **≈4%** |
| `round-2` (Aero gloss) | 17.4% / 400 MB | 17.0% / 377 MB | **≈0** / **≈2%** (within noise of an empty page) |
| `s14-final` (Liquid Glass, every surface) | 16.4% / 432 MB | — | **≈1%** / — (idle; run-to-run spread 14.5–19.9%) |

Round 1 meets both budgets: idle is indistinguishable from an empty page, and a waiting pill costs about a tenth of the baseline.

**Harness note:** the screenshot mode (`?shot=1`) drives `requestAnimationFrame` by timer and settles animations before capture, because headless Edge produces no frames while nothing animates on the main thread. That is the restyled UI being idle, not a bug.

## 7. Process (S14 rounds)
1. **Round 0:** approve this document, with any changes.
2. **Round 1:** tokens + icon module + buttons. Apply to the top bar, caption controls, pills, workspace strip and dock.
3. **Round 2:** drawer, takeover, popovers, toasts.
4. **Round 3:** modals: Options, Inspector, Safe Exit.
5. **Round 4+:** audit fixes until sign-off.

Each round runs `scripts/ui-shots.ps1 -Label round-N` (11 surfaces × 2 themes). I compare the shots against this document before you see them, then you check them in the real app (`dev.ps1 run`) for translucency on Acrylic and Mica.
