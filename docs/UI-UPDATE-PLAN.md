# UI update plan: bring back the phone-app design

Written 30 December 2026. Nothing in this plan has been built yet.

**Goal:** the web app looks and feels like the original phone app, while every screen keeps reading and writing through the Go API.

**Design source** (in Git history, not in the current files):

| What | Command |
| --- | --- |
| Screens, as in the reference screenshot | `git show 0b881f9:frontend/index.html > original.html` |
| Same design plus its sign-in sheet | `git show 2914aec^:frontend/index.html > original-signin.html` |

Commit `2914aec` replaced that app with the green workspace now in `frontend/`.

## 1. Where things stand

| Layer | State |
| --- | --- |
| Original phone app | Peach, cream and cocoa. Only in Git history. |
| Current web app (committed) | Dark green sidebar and teal buttons. Only sign-in still used cocoa and peach. |
| Uncommitted restyle of `app.css`, `app.js`, `identity.js` | Turned sign-in green too. **To be removed.** |

## 2. What differs today

| Element | Web app now | Your design | Change |
| --- | --- | --- | --- |
| Navigation | Green sidebar. On phones, a two-row header with up to 10 tabs, most off screen | Floating glass top bar and dark bottom dock | Replace the shell |
| Page header | Uppercase label, heavy title, a row of three buttons | Title and area inside the top bar | Buttons move into the menu |
| Colour | Pine and teal everywhere, green heatmap | Cocoa, terracotta, peach. Green only marks a good status | New colour tokens |
| Type | Headings at weight 650 to 750 | Weight 400 to 500, tight letter spacing | Same font file, new weights |
| Surfaces | White boxes, grey borders, boxes inside boxes | Translucent cream, white edge, very soft shadow | No nesting |
| Buttons | Small 9px rectangles | Full-width 52px pills | New button styles |
| Fields | 9px, browser-default selects | 17px, custom arrow | New field styles |
| Lists | Wide table-like rows | Record cards, and grouped rows with round icons | New markup per list |
| Filters | Four stacked fields fill the phone before any result | Search pill, filter button, chips | Filters move into a sheet |
| Actions and forms | Disclosure triangles everywhere, browser `confirm()` pop-up | Bottom sheets with a confirm tick box | New sheet component |
| Overview | Four equal boxes | Large amount over the sunset, three-figure card, priority list | Rebuild the home screen |
| Empty and warning | Bare grey text, flat orange block | Soft card with icon, callout with info icon | New components |

Two layout bugs in the committed version, to fix on the way:

- **Sign-in:** a blank strip beside the artwork, because `#page { gap }` also applies to the sign-in grid.
- **Administration on phones:** the Rules, Calendars and Duties tabs appear *below* the content. The sidebar rule `nav { order: 3 }` also catches these tabs.

## 3. Design rules, copied from your stylesheet

**Colour**

| Use | Value |
| --- | --- |
| Text / muted text | `#311e18` / `#785e51` |
| Links and accent | `#874931`, `#9c492f` |
| Page background | `linear-gradient(164deg,#f7ddc9,#f2e3d9 34%,#f8eee6 70%,#f5e8dc)` |
| Primary button | `#321f19`, text `#fff8ef` |
| Dock | `#422a22` to `#231510`, active item `#fff1df22` with `#ffdfbb` |
| Panel / divider | `#fffaf398` / `#743a1d16` |
| Tags: plain, rose, moss, gold | `#eee2d7`, `#f7ddcb`, `#e2e6d8`, `#f5e6c7` |
| Error text | `#9d3c1d` |

**Type:** `-apple-system, BlinkMacSystemFont, "SF Pro Display", Kumari` with `-.022em` spacing. Title 33px/400, section 22px/500, card title 18-19px, body 16px, small 13px, hero amount 64px/400.

**Rounding:** sheet top 37, top bar 34, figure card 31, panels 27, cards 25, callout 20, fields 17. Buttons, chips and tags are pills. Icon buttons are circles.

**Spacing:** 20px page sides. Section header 24 above, 12 below. Panel padding 18, gap 12. Row padding 16, gap 13, minimum height 72. Fields 48px high, 14 apart.

**Reused as is:** the DM Sans font (identical file), the sunset drawn in code (`cape()`), the line icons (`icon()`), and the sheet, chip, card, row, timeline and toast styles.

## 4. Screen by screen

### Sign in

Your home hero on top, your bottom sheet below. No green header bar, no split card.

```
 ( ○  Kumari Works            தமிழ் )   glass bar
        Kanniyakumari
     ~~~ your drawn sunset ~~~
 ╭──────────────── ── ───────────────╮
 │ Sign in                           │
 │ Username                          │
 │ [                               ] │
 │ Password                          │
 │ [                            👁 ] │
 │ Authenticator code                │
 │ [                               ] │
 │ (            Sign in            ) │   cocoa pill
 │          Set up account           │   text link
 ╰───────────────────────────────────╯
```

**Set up account** uses the same sheet in two steps: invitation code, then QR code, setup key, new password and authenticator code.

### Officer accounts (the admin's screen)

Built like your Work register.

```
 ( ○  Officer accounts           ☰ )
 Officer accounts
 4 officers · 2 active
 [ 🔍 Search name or username      ]
 (All) (Active) (Pending) (Suspended)
 ╭ arun.ae                [Active] ╮
 │ Arun Selvaraj                   │
 │ Assistant Engineer     2 blocks │
 ╰─────────────────────────────────╯
 (          New officer           )
```

Tapping a card opens a sheet: role, access area and approval limit as label and value pairs, then a grouped list of actions with the next step first and Suspend last. A new invitation code appears at the top of that sheet. An identity administrator has one destination, so no dock.

### Officer screens

Dock: **Home, Works, Inbox, Claims**. The bell opens Alerts. The menu sheet holds Payments, Planning, Data sources, Reports, Administration, language, refresh and sign out. Each entry still follows the officer's permissions.

| Screen | Built from your |
| --- | --- |
| Home | Hero with outstanding amount, figure card (pending, overdue, unbilled), priority rows. Stage heatmap kept, recoloured: `#f3e9e1 #f6dccb #ecbc9c #d9946c #b0603f #6f3a28` |
| Works | Work register: search, chips, record cards |
| Work detail | Work file: Overview, Evidence, History tabs, next-action panel, figure pairs |
| Inbox, Claims | Record cards. Each action opens a sheet with a confirm tick box |
| Measurements, Evidence | Evidence cards and upload button |
| Alerts | Notification rows |
| Payments | Figure pairs and transaction rows |
| Planning | Field visits |
| Data sources | Cards, with upload in a sheet |
| Reports | Export panel and timeline |
| Administration | Tabs above grouped rows |

## 5. What must not change

- All data and actions come from the API. Your app's sample records and simulated workflow are **not** copied.
- Delay forecast, meeting notes and shift handover have no backend, so they are not added.
- Amounts stay exact: the hero shows `₹3,75,000`, not `₹3.75 L`.
- English and Tamil for every string. Visible loading, empty, stale, unauthorized and disconnected states.
- Keyboard use: sheets trap focus, close on Escape and return focus. 390px and 320px widths do not scroll sideways.
- No backend change and no new library. The Content Security Policy stays as it is.

## 6. Order of work

| Step | Work | Stop for your approval |
| --- | --- | --- |
| 0 | Restore the three restyled files to the last commit | Yes, before doing it |
| 1 | Colours, type and components. Sign in and Set up account | **Yes**, screenshots beside your original |
| 2 | Top bar, sheets, menu, Officer accounts (the whole admin path) | **Yes** |
| 3 | Dock, Home, Works, Work detail | Yes |
| 4 | Inbox, Claims, Measurements, Evidence, Alerts | |
| 5 | Payments, Planning, Data sources, Reports, Administration | |
| 6 | Full checks and a side-by-side review of every screen | Yes |

Behaviour from the discarded restyle that is worth re-adding, in your style: a rejected create form keeps what was typed, an account stays open after an action, and the password eye sits inside the field.

## 7. Checks

- `python tools/check.py`
- `python backend/scripts/test-local.py --ui` and `--pilot`
- Both languages, desktop and phone, keyboard, failed requests and reloads

The browser tests look for today's layout, so they need updating alongside the screens: menu entries for refresh, language and sign out; sheets instead of disclosure blocks; and the confirm tick box instead of the pop-up (`tools/ui_smoke.py`, `tools/workflow_browser.py`, `tools/import_browser.py`, `backend/tests/pilot_identity.py`).

## 8. Your decision

**Desktop layout.**

- **Phone frame, as in your original (recommended).** It is exactly what you designed, with one layout to maintain. Admin lists sit in a narrow column on a large screen.
- **Full-width version of the same style.** Uses the screen better, but it is a layout you have not drawn, so it needs its own approval round.
