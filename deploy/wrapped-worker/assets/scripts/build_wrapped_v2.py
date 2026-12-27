#!/usr/bin/env python3
"""Build the Mathua Wrapped 2026 v2 film from the versioned Go film model.

The model is the data contract produced by wrapped.BuildFilmModel (personal)
or wrapped.BuildPublicFilmModel (public share). This script only lays out and
animates that model. It does not read raw payload fields and it handles full,
light, private, sparse and empty models with graceful fallback scenes.

Merged 7-beat story inside the existing 6-act, 16-bar, 108 BPM structure:
  Curiosity    title
  Discovery    showing up (days, goal days, streak, proofs, pixel grid)
  Achievement  the work (XP, concepts mastered, accuracy, domains)
  Intensity    rhythm (longest run, chronotype, peak window, weekday)
  Reflection   style + standout leaderboard (privacy gated)
  Optimism     up next frontier + keep going close
"""
import argparse
import json
import os
import random
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))

import build_films as bf
from build_films import (
    ACT_BOUNDS,
    WPAL,
    W,
    H,
    WRAPPED_FRAMES,
    Film,
    SMOOTH,
    anim_fade,
    anim_fade_up,
    anim_grow_x,
    anim_pop,
    hexa,
)

ROOT = bf.ROOT
DEFAULT_MODEL = os.path.join(ROOT, "data", "wrapped-demo-film-2026.json")
OUT_PATH = os.path.join(ROOT, "wrapped_v2.json")


def load_model(path):
    with open(path, "r", encoding="utf-8") as fh:
        return json.load(fh)


def comma(n):
    return f"{int(round(n)):,}"


def count_values(target, fmt=comma, steps=7):
    """Stepped count-up values ending exactly on target."""
    target = int(round(target))
    if target <= 0:
        return [fmt(0)]
    steps = max(2, int(steps))
    values = []
    for i in range(steps):
        frac = i / float(steps - 1)
        eased = 1.0 - (1.0 - frac) ** 2.2
        val = target if i == steps - 1 else int(round(target * eased))
        values.append(val)
    # Keep the count monotonic and avoid duplicate frames before the final value.
    cleaned = []
    for val in values[:-1]:
        if not cleaned or val > cleaned[-1]:
            cleaned.append(val)
    cleaned.append(target)
    return [fmt(v) for v in cleaned]


def pct_values(target, steps=6):
    return count_values(target, fmt=lambda v: f"{int(v)}%", steps=steps)


def fit_text_size(text, max_width, base_size, min_size=16, char_factor=0.58):
    lines = str(text).splitlines() or [""]
    longest = max(len(line) for line in lines)
    if longest <= 0:
        return int(base_size)
    size = int(max_width / (longest * char_factor))
    return int(max(int(min_size), min(int(base_size), size)))


def wrap_text(text, max_chars):
    text = " ".join(str(text).split())
    if not text:
        return [""]
    words = text.split(" ")
    lines = []
    current = ""
    for word in words:
        candidate = word if not current else current + " " + word
        if len(candidate) <= max_chars or not current:
            current = candidate
        else:
            lines.append(current)
            current = word
    if current:
        lines.append(current)
    return lines


def layout_paragraph(text, width, max_lines, sizes, char_factor=0.55):
    for size in sizes:
        max_chars = max(10, int(width / (size * char_factor)))
        lines = wrap_text(text, max_chars)
        if len(lines) <= max_lines:
            return int(size), lines
    size = int(sizes[-1])
    max_chars = max(10, int(width / (size * char_factor)))
    return size, wrap_text(text, max_chars)[:max_lines]


def draw_label(f, text, x, w, y, size, color, p, at, dur, tracking=0.14, font="mono", align="center"):
    label = str(text or "")
    if not label:
        return
    fitted = fit_text_size(label, w, size, 14, 0.61)
    f.text(label, [x, y, w, 46], fitted, color, font=font, align=align, valign="center",
           at=at, dur=dur, anim=anim_fade_up(12, 16), tracking=tracking)


def draw_statement(f, p, start, end, label, title, caption, eyebrow_color=None):
    """Quiet centered fallback scene for unavailable sections."""
    accent = eyebrow_color or p["accent"]
    f.solid([300, 430, 480, 480], hexa(p["accent"], 0.06), radius=240, at=start, dur=end - start,
            anim=anim_fade(20))
    draw_label(f, label, 88, 904, 480, 24, accent, p, start + 4, end - start - 4, tracking=0.16)
    title = str(title or "")
    size = fit_text_size(title, 880, 104, 56, 0.56)
    lines = wrap_text(title, max(10, int(880 / (size * 0.56))))[:3]
    title_text = "\n".join(lines)
    f.text(title_text, [70, 570, 940, 300], size, p["fg"], font="bold", align="center",
           valign="center", at=start + 8, dur=end - start - 8, anim=anim_fade_up(14, 30),
           line_height=int(size * 1.12))
    if caption:
        cap_size = fit_text_size(caption, 880, 48, 26, 0.54)
        f.text(caption, [80, 900, 920, 140], cap_size, p["fg"], font="medium", align="center",
               valign="center", at=start + 18, dur=end - start - 18, anim=anim_fade_up(14, 26))


def build_grid_pattern(active, goal, streak):
    """Deterministic cell classes for the year-in-pixels grid.

    Returns a list of length n with values streak, goal or non_goal. The streak
    block is contiguous and bracketed by non-goal days when the budget allows.
    """
    n = max(0, int(active))
    if n == 0:
        return []
    goal = max(0, min(int(goal), n))
    streak = max(0, min(int(streak), goal))
    if streak == 0:
        rng = random.Random(1000 * n + 31 * goal)
        chosen = set(rng.sample(range(n), goal))
        return ["goal" if i in chosen else "non_goal" for i in range(n)]

    max_start = n - streak
    if max_start >= 2:
        start = max(1, min(max_start - 1, (n - streak) // 2))
    else:
        start = 0
    classes = ["non_goal"] * n
    for i in range(start, start + streak):
        classes[i] = "streak"

    remaining_goal = goal - streak
    if remaining_goal > 0:
        block = set(range(start, start + streak))
        candidates = [i for i in range(n) if i not in block]
        neighbors = {nm for nm in (start - 1, start + streak) if 0 <= nm < n}
        allowed = [i for i in candidates if i not in neighbors]
        if len(allowed) < remaining_goal:
            allowed = candidates
        rng = random.Random(1000 * n + 31 * goal + 7 * streak)
        for i in rng.sample(allowed, min(remaining_goal, len(allowed))):
            classes[i] = "goal"
    return classes


def grid_geometry(n):
    if n <= 168:
        cols, rows, cell, gap = 14, 12, 48, 10
    elif n <= 280:
        cols, rows, cell, gap = 20, 14, 34, 8
    else:
        cols, rows, cell, gap = 22, 17, 28, 7
    return cols, rows, cell, gap


def draw_chips(f, labels, y, h, start, end, p, base_size=28, gap=20, x0=88, total_w=904):
    labels = [str(label) for label in (labels or []) if str(label)][:3]
    if not labels:
        return
    n = len(labels)
    w = (total_w - gap * (n - 1)) // n
    for i, label in enumerate(labels):
        at = min(start + i * 6, end - 1)
        fill = p["accent"] if i == 0 else hexa("#ffffff", 0.12)
        txt = p["accent_fg"] if i == 0 else p["fg"]
        size = fit_text_size(label, w - 36, base_size, 14, 0.59)
        f.pill(x0 + i * (w + gap), y, w, h, label, fill, txt, size=size, font="bold",
               at=at, dur=end - at, anim=anim_fade_up(12, 20))


def build_wrapped_v2(model):
    f = Film((W, H), WRAPPED_FRAMES)
    year = int(model.get("year") or 2026)
    title = model.get("title") or {}
    showing_up = model.get("showing_up") or {}
    work = model.get("work") or {}
    rhythm = model.get("rhythm") or {}
    style = model.get("style") or {}
    standout = model.get("standout") or {}
    frontier = model.get("frontier") or {}
    close = model.get("close") or {}

    # ------------------------------------------------------------------
    # Act 0: Curiosity, bars 0-1 (frames 0..133) - title
    # ------------------------------------------------------------------
    s, e = ACT_BOUNDS[0], ACT_BOUNDS[1]
    p = WPAL[0]
    bf.wrapped_chrome(f, 0, s, e)
    f.solid([230, 520, 620, 620], hexa(p["accent"], 0.07), radius=310, at=s, dur=e - s,
            anim=anim_pop(26, 0.86, 0))
    f.solid([700, 860, 220, 220], hexa(p["accent"], 0.06), radius=110, at=s, dur=e - s,
            anim=anim_pop(30, 0.86, 0))
    kicker = title.get("kicker") or "A YEAR ON MATHUA"
    draw_label(f, kicker, 88, 904, 618, 24, p["accent"], p, 4, e - 4, tracking=0.16)
    head_year = str(title.get("headline") or year)
    year_size = 360 if len(head_year) <= 4 else fit_text_size(head_year, 1000, 360, 160, 0.55)
    f.text(head_year, [40, 660, 1000, 430], year_size, p["fg"], font="bold", align="center",
           valign="center", at=4, dur=e - 4, anim=anim_pop(20, 0.88, 40))
    product = title.get("product") or "Mathua Wrapped"
    f.text(product, [88, 1116, 904, 84], fit_text_size(product, 900, 58, 32, 0.55),
           p["fg"], font="medium", align="center", valign="center",
           at=18, dur=e - 18, anim=anim_fade_up(16, 30))
    f.solid([480, 1232, 120, 5], p["accent"], radius=2, at=28, dur=e - 28,
            extra_transform={"scale_x": [{"at": 0, "value": 0, "ease": SMOOTH}, {"at": 14, "value": 1}]})
    identity_text = str(title.get("identity") or "Mathua learner")
    who_size = fit_text_size(identity_text, 860, 32, 16, 0.58)
    who_w = min(900, max(360, int(len(identity_text) * who_size * 0.58) + 80))
    f.pill((W - who_w) // 2, 1276, who_w, 84, identity_text, p["accent"], p["accent_fg"],
           size=who_size, font="bold", at=34, dur=e - 34, anim=anim_fade_up(14, 24))

    # ------------------------------------------------------------------
    # Act 1: Discovery, bars 2-4 (frames 133..333) - showing up
    # ------------------------------------------------------------------
    s, e = ACT_BOUNDS[1], ACT_BOUNDS[2]
    p = WPAL[1]
    bf.wrapped_chrome(f, 1, s, e)
    mid = bf.bar_f(3)
    if showing_up.get("available"):
        active_days = max(0, int(showing_up.get("active_days") or 0))
        goal_days = max(0, int(showing_up.get("goal_days") or 0))
        streak_days = max(0, int(showing_up.get("streak_days") or 0))

        # Scene A: days you showed up
        f.solid([180, 500, 720, 720], hexa("#ffffff", 0.04), radius=360, at=s, dur=mid - s,
                anim=anim_fade(20))
        draw_label(f, showing_up.get("eyebrow") or "SHOWING UP", 88, 904, 540, 24,
                   p["accent"], p, s + 4, mid - s - 4, tracking=0.16)
        f.countup(count_values(active_days, steps=7), [60, 600, 960, 480], 400, p["fg"],
                  font="bold", align="center", valign="center", at=s, until=mid, step=2,
                  first_anim=anim_fade(4))
        caption = showing_up.get("caption") or "days you showed up"
        f.text(caption, [88, 1100, 904, 80], fit_text_size(caption, 880, 56, 30, 0.55), p["fg"],
               font="medium", align="center", valign="center", at=s + 12, dur=mid - s - 12,
               anim=anim_fade_up(14, 26))

        # Scene B: year in pixels + summary
        draw_label(f, "YEAR IN PIXELS", 88, 904, 350, 26, p["accent"], p, mid, e - mid,
                   tracking=0.16)
        if showing_up.get("show_grid", True) and active_days > 0:
            grid_days = min(active_days, 366)
            grid_goal = min(goal_days, grid_days)
            grid_streak = min(streak_days, grid_goal)
            cols, rows, cell, gap = grid_geometry(grid_days)
            total_cells = cols * rows
            gx = (W - (cols * cell + (cols - 1) * gap)) // 2
            gy = 424
            classes = build_grid_pattern(grid_days, grid_goal, grid_streak)
            goal_alphas = (0.5, 0.62, 0.74, 0.86)
            rows_per_band = max(1, (rows + 2) // 3)
            for band in range(3):
                band_start = band * rows_per_band
                band_end = min(rows, (band + 1) * rows_per_band)
                if band_start >= band_end:
                    continue
                groups = {}
                for r in range(band_start, band_end):
                    for c in range(cols):
                        idx = r * cols + c
                        if idx >= grid_days:
                            col = hexa(p["fg"], 0.06)
                        else:
                            cls = classes[idx]
                            if cls == "non_goal":
                                col = hexa(p["muted"], 0.42)
                            elif cls == "streak":
                                col = p["accent"]
                            else:
                                col = hexa(p["accent"], goal_alphas[(idx * 37 + idx // cols) % len(goal_alphas)])
                        x = gx + c * (cell + gap)
                        y = gy + r * (cell + gap)
                        groups.setdefault(col, []).append((x, y))
                band_at = mid + band * 4
                if band_at >= e:
                    band_at = mid
                for col, cells in groups.items():
                    # Bloodshot paths cap at 256 commands; each cell is 5 commands.
                    for chunk_start in range(0, len(cells), 48):
                        chunk = cells[chunk_start:chunk_start + 48]
                        cmds = []
                        for cx, cy in chunk:
                            cmds.extend([["M", cx, cy], ["L", cx + cell, cy],
                                         ["L", cx + cell, cy + cell], ["L", cx, cy + cell], ["Z"]])
                        f.path([0, 0, W, H], [W, H], cmds, at=band_at, dur=e - band_at, fill=col,
                               anim={"opacity": [{"at": 0, "value": 0, "ease": SMOOTH},
                                                 {"at": 10, "value": 1}]})

        goal_label = str(showing_up.get("goal_days_label") or f"{goal_days} goal days")
        f.text(goal_label, [88, 1160, 904, 130],
               fit_text_size(goal_label, 900, 100, 52, 0.56), p["fg"], font="bold",
               align="center", valign="center", at=mid + 12, dur=e - mid - 12,
               anim=anim_fade_up(14, 28))
        goal_caption = str(showing_up.get("goal_days_caption") or f"out of {active_days} days shown")
        f.text(goal_caption, [88, 1292, 904, 44],
               fit_text_size(goal_caption, 900, 26, 16, 0.61), p["muted"], font="mono",
               align="center", valign="center", at=mid + 22, dur=e - mid - 22,
               anim=anim_fade_up(12, 18), tracking=0.04)
        draw_chips(f, showing_up.get("chips"), 1372, 84, mid + 30, e, p, base_size=28)
    else:
        draw_statement(f, p, s, e, "YOUR YEAR", showing_up.get("fallback_title") or "Your year on Mathua",
                       showing_up.get("fallback_caption") or "Every session counts.")

    # ------------------------------------------------------------------
    # Act 2: Achievement, bars 5-7 (frames 333..533) - the work
    # ------------------------------------------------------------------
    s, e = ACT_BOUNDS[2], ACT_BOUNDS[3]
    p = WPAL[2]
    bf.wrapped_chrome(f, 2, s, e)
    mid = bf.bar_f(6)
    if work.get("available"):
        xp = max(0, int(work.get("xp") or 0))
        # Scene A: XP + headline stats
        f.solid([250, 480, 580, 580], hexa(p["accent"], 0.07), radius=290, at=s, dur=mid - s,
                anim=anim_fade(18))
        draw_label(f, work.get("xp_eyebrow") or "XP EARNED", 88, 904, 520, 24,
                   p["accent"], p, s + 4, mid - s - 4, tracking=0.16)
        f.countup(count_values(xp, steps=7), [40, 584, 1000, 310], 264, p["fg"], font="bold",
                  align="center", valign="center", at=s, until=mid, step=3, first_anim=anim_fade(4))
        xp_caption = str(work.get("xp_caption") or f"XP earned in {year}")
        f.text(xp_caption, [88, 924, 904, 76], fit_text_size(xp_caption, 880, 54, 28, 0.55),
               p["fg"], font="medium", align="center", valign="center", at=s + 12,
               dur=mid - s - 12, anim=anim_fade_up(12, 22))
        pills = [str(v) for v in (work.get("pills") or []) if str(v)][:2]
        if len(pills) == 2:
            pill_rects = [(88, 432), (560, 432)]
        elif len(pills) == 1:
            pill_rects = [(270, 540)]
        else:
            pill_rects = []
        for i, label in enumerate(pills):
            a = s + 22 + i * 8
            if a >= mid:
                a = max(s, mid - 4)
            px, pw = pill_rects[i]
            size = fit_text_size(label, pw - 60, 31, 16, 0.58)
            f.pill(px, 1080, pw, 96, label, hexa("#ffffff", 0.16), p["fg"], size=size,
                   at=a, dur=mid - a, anim=anim_fade_up(12, 22))

        # Scene B: domains breakdown
        draw_label(f, work.get("domains_eyebrow") or "WHERE YOU SPENT YOUR TIME", 88, 904, 446,
                   24, p["accent"], p, mid, e - mid, tracking=0.12)
        headline = str(work.get("headline") or "")
        f.text(headline, [60, 500, 960, 108],
               fit_text_size(headline, 940, 78, 40, 0.56), p["fg"], font="bold", align="center",
               valign="center", at=mid + 4, dur=e - mid - 4, anim=anim_fade_up(14, 28))
        subline = str(work.get("subline") or "")
        if subline:
            f.text(subline, [60, 612, 960, 44],
                   fit_text_size(subline, 940, 26, 15, 0.61), p["muted"], font="mono",
                   align="center", valign="center", at=mid + 12, dur=e - mid - 12,
                   anim=anim_fade_up(12, 18), tracking=0.02)
        bars = list(work.get("domains") or [])[:4]
        if bars:
            row_y0, row_step = 716, 140
            for i, d in enumerate(bars):
                name_d = str(d.get("label") or "Domain")
                val = max(0, int(d.get("value") or 0))
                pct = float(d.get("width_pct") or 0)
                if pct <= 0 and val > 0:
                    pct = 100.0 * val / max(1, max(int(x.get("value") or 0) for x in bars))
                ry = row_y0 + i * row_step
                delay = 16 + i * 8
                if mid + delay >= e:
                    delay = max(0, e - mid - 8)
                name_size = fit_text_size(name_d, 580, 34, 18, 0.55)
                f.text(name_d, [88, ry, 620, 50], name_size, p["fg"], font="medium",
                       align="left", valign="center", at=mid + delay, dur=e - mid - delay,
                       anim=anim_fade_up(12, 16))
                f.text(str(val), [846, ry, 146, 50], 38, p["accent"], font="bold",
                       align="right", valign="center", at=mid + delay, dur=e - mid - delay,
                       anim=anim_fade_up(12, 16))
                by = ry + 56
                f.solid([88, by, 904, 16], hexa("#ffffff", 0.18), radius=8, at=mid + delay,
                        dur=e - mid - delay)
                bw = int(round(904 * max(0.0, min(100.0, pct)) / 100.0))
                f.solid([88, by, max(bw, 16), 16], p["accent"], radius=8, at=mid + delay,
                        dur=e - mid - delay,
                        extra_transform={"anchor_x": 88, "anchor_y": by + 8, **anim_grow_x(20)})
            note = str(work.get("domains_note") or "")
            if note:
                note_at = mid + 54
                if note_at >= e:
                    note_at = mid + 24
                f.text(note, [88, 1288, 904, 40],
                       fit_text_size(note, 880, 26, 15, 0.61), p["muted"], font="mono",
                       align="center", valign="center", at=note_at, dur=e - note_at,
                       anim=anim_fade_up(12, 16), tracking=0.04)
        else:
            note = str(work.get("domains_note") or "")
            if note:
                f.text(note, [80, 820, 920, 220],
                       fit_text_size(note, 880, 56, 30, 0.55), p["fg"], font="bold",
                       align="center", valign="center", at=mid + 18, dur=e - mid - 18,
                       anim=anim_fade_up(14, 24))
            fallback_cap = str(work.get("fallback_caption") or "")
            if fallback_cap:
                f.text(fallback_cap, [88, 1040, 904, 48],
                       fit_text_size(fallback_cap, 880, 28, 16, 0.58), p["muted"], font="mono",
                       align="center", valign="center", at=mid + 28, dur=e - mid - 28,
                       anim=anim_fade_up(12, 16), tracking=0.03)
    else:
        draw_statement(f, p, s, e, "YOUR PRACTICE",
                       work.get("fallback_title") or "Every problem adds up.",
                       work.get("fallback_caption") or "Each attempt builds toward mastery.")

    # ------------------------------------------------------------------
    # Act 3: Intensity, bars 8-10 (frames 533..733) - rhythm
    # ------------------------------------------------------------------
    s, e = ACT_BOUNDS[3], ACT_BOUNDS[4]
    p = WPAL[3]
    bf.wrapped_chrome(f, 3, s, e)
    mid = bf.bar_f(9)
    streak_days = max(0, int(showing_up.get("streak_days") or 0))
    # Scene A: longest run
    if streak_days > 0:
        draw_label(f, "LONGEST RUN", 88, 904, 520, 24, p["accent"], p, s + 4, mid - s - 4,
                   tracking=0.16)
        f.countup(count_values(streak_days, steps=6), [240, 560, 600, 480], 440, p["fg"],
                  font="bold", align="center", valign="center", at=s, until=mid, step=2,
                  first_anim=anim_fade(4))
        f.text("days in a row", [88, 1056, 904, 80], 56, p["fg"], font="medium", align="center",
               valign="center", at=s + 10, dur=mid - s - 10, anim=anim_fade_up(12, 24))
        n_streak_blocks = min(streak_days, 20)
        block, bgap = 34, 12
        if n_streak_blocks > 16:
            block, bgap = 28, 8
        total = n_streak_blocks * block + (n_streak_blocks - 1) * bgap
        bx = (W - total) // 2
        for i in range(n_streak_blocks):
            d = min(int(round(i * 0.6)), max(0, mid - s - 18))
            f.solid([bx + i * (block + bgap), 1196, block, block], p["accent"], radius=8,
                    at=s + 14 + d, dur=mid - (s + 14 + d),
                    anim={"opacity": [{"at": 0, "value": 0, "ease": SMOOTH},
                                      {"at": 6, "value": 1}]})
    else:
        draw_statement(f, p, s, mid, "LONGEST RUN", "Fresh start.", "Every day is a chance to begin.")

    # Scene B: peak window / chronotype
    if rhythm.get("available"):
        draw_label(f, rhythm.get("eyebrow") or "YOUR RHYTHM", 88, 904, 350, 24, p["accent"], p,
                   mid, e - mid, tracking=0.12)
        pct = max(0, int(rhythm.get("pct") or 0))
        f.countup(pct_values(pct, steps=6), [60, 394, 960, 310], 280, p["fg"], font="bold",
                  align="center", valign="center", at=mid, until=e, step=2, first_anim=anim_fade(4))
        pct_caption = str(rhythm.get("pct_caption") or "of attempts landed")
        f.text(pct_caption, [88, 720, 904, 70], fit_text_size(pct_caption, 880, 52, 28, 0.55),
               p["fg"], font="medium", align="center", valign="center", at=mid + 10,
               dur=e - mid - 10, anim=anim_fade_up(12, 22))
        window = str(rhythm.get("window_label") or "")
        if window:
            f.text(window, [60, 812, 960, 96], fit_text_size(window, 940, 76, 40, 0.56),
                   p["accent"], font="bold", align="center", valign="center", at=mid + 18,
                   dur=e - mid - 18, anim=anim_fade_up(12, 22))
        start_h = int(rhythm.get("window_start_hour") or 0)
        end_h = int(rhythm.get("window_end_hour") or 0)
        if start_h <= end_h:
            active_hours = set(range(max(0, start_h), min(23, end_h) + 1))
        else:
            active_hours = set(range(max(0, start_h), 24)) | set(range(0, min(23, end_h) + 1))
        hb, hgap = 30, 8
        hx, hy = 88, 1070
        for i in range(24):
            col = p["accent"] if i in active_hours else hexa(p["fg"], 0.13)
            d = min(int(round(i * 0.4)), max(0, e - mid - 30))
            f.solid([hx + i * (hb + hgap), hy, hb, 76], col, radius=8, at=mid + 16 + d,
                    dur=e - (mid + 16 + d),
                    anim={"opacity": [{"at": 0, "value": 0, "ease": SMOOTH},
                                      {"at": 8, "value": 1}]})
        f.text("00:00", [88, 1164, 160, 36], 22, p["muted"], font="mono", align="left",
               valign="center", at=mid + 26, dur=e - mid - 26, anim=anim_fade(10))
        f.text("23:00", [832, 1164, 160, 36], 22, p["muted"], font="mono", align="right",
               valign="center", at=mid + 26, dur=e - mid - 26, anim=anim_fade(10))
        peak_pill = str(rhythm.get("peak_pill") or "")
        if peak_pill:
            pw = min(860, max(360, int(len(peak_pill) * 34 * 0.58) + 90))
            f.pill((W - pw) // 2, 1284, pw, 88, peak_pill, p["accent"], p["accent_fg"],
                   size=fit_text_size(peak_pill, pw - 50, 34, 18, 0.58), font="bold",
                   at=mid + 34, dur=e - mid - 34, anim=anim_fade_up(14, 24))
    else:
        draw_statement(f, p, mid, e, rhythm.get("eyebrow") or "YOUR RHYTHM",
                       rhythm.get("fallback_headline") or "You made time for Mathua.",
                       rhythm.get("fallback_caption") or "Every session adds up.")

    # ------------------------------------------------------------------
    # Act 4: Reflection, bars 11-13 (frames 733..933) - style + standout
    # ------------------------------------------------------------------
    s, e = ACT_BOUNDS[4], ACT_BOUNDS[5]
    p = WPAL[4]
    bf.wrapped_chrome(f, 4, s, e)
    mid = bf.bar_f(13)
    # Scene A: archetype / style
    f.solid([330, 380, 420, 420], hexa(p["accent"], 0.05), radius=210, at=s, dur=mid - s,
            anim=anim_fade(20))
    draw_label(f, style.get("eyebrow") or "YOUR 2026 STYLE", 88, 904, 316, 24, p["accent"], p,
               s + 4, mid - s - 4, tracking=0.16)
    arch_title = str(style.get("title") or "Your Year on Mathua")
    title_size = fit_text_size(arch_title, 960, 96, 46, 0.56)
    f.text(arch_title, [50, 412, 980, 140], title_size, p["fg"], font="bold", align="center",
           valign="center", at=s + 6, dur=mid - s - 6, anim=anim_pop(18, 0.92, 30))
    f.solid([480, 566, 120, 5], p["accent"], radius=2, at=s + 18, dur=mid - s - 18,
            extra_transform={"scale_x": [{"at": 0, "value": 0, "ease": SMOOTH}, {"at": 14, "value": 1}]})
    tagline = str(style.get("tagline") or "")
    if tagline:
        tag_size, tag_lines = layout_paragraph(tagline, 880, 2, [42, 40, 38, 36, 34, 32], 0.52)
        for i, line in enumerate(tag_lines[:2]):
            ly = 632 + i * int(round(tag_size * 1.34))
            a = s + 22 + i * 5
            if a >= mid - 2:
                a = max(s + 18, mid - 4)
            f.text(line, [100, ly - 32, 880, 64], tag_size, p["fg"], font="medium",
                   align="center", valign="center", at=a, dur=mid - a,
                   anim=anim_fade_up(14, 24))
        ev_top = 632 + len(tag_lines[:2]) * int(round(tag_size * 1.34)) + 14
    else:
        ev_top = 640
    evidence = str(style.get("evidence") or "")
    ev_bottom = ev_top
    if evidence:
        ev_size, ev_lines = layout_paragraph(evidence, 900, 3, [26, 24, 22, 20], 0.61)
        for i, line in enumerate(ev_lines):
            ly = ev_top + i * int(round(ev_size * 1.5))
            a = s + 38 + i * 6
            if a >= mid - 2:
                a = max(s + 30, mid - 4)
            f.text(line, [88, ly, 904, 44], ev_size, p["muted"], font="mono", align="center",
                   valign="center", at=a, dur=mid - a, anim=anim_fade_up(12, 16), tracking=0.01)
        ev_bottom = ev_top + len(ev_lines) * int(round(ev_size * 1.5))
    secondary = [str(v) for v in (style.get("secondary") or []) if str(v)][:3]
    if secondary:
        sec_label = str(style.get("secondary_label") or "ALSO IN YOUR MIX")
        lab_y = max(948, ev_bottom + 20)
        a0 = s + 52
        if a0 >= mid - 4:
            a0 = max(s + 40, mid - 8)
        draw_label(f, sec_label, 88, 904, lab_y, 22, p["muted"], p, a0, mid - a0, tracking=0.14)
        pill_y = lab_y + 56
        n_sec = len(secondary)
        if n_sec == 1:
            rects = [(240, 600)]
        elif n_sec == 2:
            rects = [(88, 438), (554, 438)]
        else:
            rects = [(88, 288), (396, 288), (704, 288)]
        for i, label in enumerate(secondary):
            px, pw = rects[i]
            a = min(a0 + 6 + i * 6, mid - 1)
            if a < s:
                a = s
            f.pill(px, pill_y, pw, 80, label, p["accent"], p["accent_fg"],
                   size=fit_text_size(label, pw - 32, 28, 14, 0.58), font="bold", pad=16,
                   at=a, dur=mid - a, anim=anim_fade_up(14, 22))

    # Scene B: standout / leaderboard, privacy gated by the model
    draw_label(f, standout.get("eyebrow") or "STANDOUT", 88, 904, 330, 24, p["accent"], p,
               mid, e - mid, tracking=0.16)
    f.solid([88, 408, 904, 1010], hexa(p["accent"], 0.09), radius=56, at=mid, dur=e - mid,
            anim=anim_fade_up(12, 20))
    if standout.get("available"):
        rank_text = str(standout.get("rank_text") or "")
        rank_size = fit_text_size(rank_text, 820, 310, 160, 0.56)
        f.text(rank_text, [88, 448, 904, 330], rank_size, p["accent"], font="bold", align="center",
               valign="center", at=mid + 4, dur=e - mid - 4, anim=anim_pop(16, 0.88, 26))
        cohort = str(standout.get("cohort_label") or "")
        if cohort:
            f.text(cohort, [88, 790, 904, 62], fit_text_size(cohort, 860, 46, 24, 0.55),
                   p["fg"], font="medium", align="center", valign="center", at=mid + 10,
                   dur=e - mid - 10, anim=anim_fade_up(12, 20))
        badge = str(standout.get("badge") or "")
        if badge:
            bw = min(820, max(320, int(len(badge) * 34 * 0.58) + 90))
            f.pill((W - bw) // 2, 882, bw, 86, badge, p["accent"], p["accent_fg"],
                   size=fit_text_size(badge, bw - 50, 34, 18, 0.58), font="bold",
                   at=mid + 14, dur=e - mid - 14, anim=anim_fade_up(12, 20))
        titles = [str(t) for t in (standout.get("titles") or []) if str(t)][:3]
        if titles:
            draw_label(f, standout.get("titles_label") or "TITLES EARNED", 88, 904, 1018, 22,
                       p["muted"], p, mid + 18, e - mid - 18, tracking=0.14)
            for i, label in enumerate(titles):
                a = mid + 20 + i * 3
                if a >= e - 1:
                    a = max(mid, e - 4)
                ty = 1070 + i * 68
                f.pill(160, ty, 760, 58, label, hexa(p["fg"], 0.07), p["fg"],
                       size=fit_text_size(label, 720, 28, 14, 0.58), font="bold",
                       at=a, dur=e - a, anim=anim_fade_up(10, 14))
    else:
        h1 = str(standout.get("fallback_heading_1") or "A year of")
        h2 = str(standout.get("fallback_heading_2") or "real progress.")
        s1 = fit_text_size(h1, 880, 112, 56, 0.55)
        s2 = fit_text_size(h2, 880, 112, 56, 0.55)
        f.text(h1, [88, 520, 904, 140], s1, p["fg"], font="bold", align="center", valign="center",
               at=mid + 4, dur=e - mid - 4, anim=anim_fade_up(12, 24))
        f.text(h2, [88, 660, 904, 140], s2, p["accent"], font="bold", align="center",
               valign="center", at=mid + 8, dur=e - mid - 8, anim=anim_fade_up(12, 24))
        fallback_line = str(standout.get("fallback_line") or "")
        if fallback_line:
            line_size, line_lines = layout_paragraph(fallback_line, 860, 2,
                                                     [38, 36, 34, 32, 30, 28], 0.55)
            line_text = "\n".join(line_lines)
            f.text(line_text, [88, 880, 904, 190], line_size, p["fg"], font="medium",
                   align="center", valign="center", at=mid + 14, dur=e - mid - 14,
                   anim=anim_fade_up(12, 20), line_height=int(line_size * 1.35))

    # ------------------------------------------------------------------
    # Act 5: Optimism, bars 14-15 (frames 933..1067) - frontier + close
    # ------------------------------------------------------------------
    s, e = ACT_BOUNDS[5], ACT_BOUNDS[6]
    p = WPAL[5]
    bf.wrapped_chrome(f, 5, s, e)
    mid = bf.bar_f(15)
    # Scene A: next frontier
    f.solid([560, 380, 420, 420], hexa(p["accent"], 0.055), radius=210, at=s, dur=mid - s,
            anim=anim_pop(22, 0.86, 0))
    draw_label(f, frontier.get("eyebrow") or "UP NEXT · YOUR FRONTIER", 88, 904, 402, 24,
               p["accent"], p, s + 2, mid - s - 2, tracking=0.14)
    if frontier.get("available"):
        title_lines = [str(t) for t in (frontier.get("title_lines") or []) if str(t)][:2]
        if not title_lines:
            fallback_title = str(frontier.get("title") or "Your next step")
            title_lines = [fallback_title]
        max_line = max(len(t) for t in title_lines)
        if len(title_lines) == 2:
            fsize = fit_text_size("x" * max_line, 960, 118, 58, 0.56)
            f.text(title_lines[0], [60, 462, 960, 136], fsize, p["fg"], font="bold",
                   align="center", valign="center", at=s + 4, dur=mid - s - 4,
                   anim=anim_fade_up(12, 30))
            f.text(title_lines[1], [60, 592, 960, 136], fsize, p["fg"], font="bold",
                   align="center", valign="center", at=s + 8, dur=mid - s - 8,
                   anim=anim_fade_up(12, 30))
        else:
            fsize = fit_text_size(title_lines[0], 960, 108, 54, 0.56)
            f.text(title_lines[0], [60, 490, 960, 150], fsize, p["fg"], font="bold",
                   align="center", valign="center", at=s + 4, dur=mid - s - 4,
                   anim=anim_fade_up(12, 30))
        prereq_pill = str(frontier.get("prereq_pill") or "")
        if prereq_pill:
            pw = min(860, max(320, int(len(prereq_pill) * 32 * 0.58) + 90))
            f.pill((W - pw) // 2, 782, pw, 90, prereq_pill, p["accent"], p["accent_fg"],
                   size=fit_text_size(prereq_pill, pw - 50, 32, 18, 0.58), font="bold",
                   at=s + 14, dur=mid - s - 14, anim=anim_fade_up(12, 22))
        ready_line = str(frontier.get("ready_line") or "")
        if ready_line:
            f.text(ready_line, [88, 900, 904, 44],
                   fit_text_size(ready_line, 880, 28, 16, 0.61), p["muted"], font="mono",
                   align="center", valign="center", at=s + 20, dur=mid - s - 20,
                   anim=anim_fade_up(10, 16), tracking=0.04)
        supporting_line = str(frontier.get("supporting_line") or "")
        if supporting_line:
            f.text(supporting_line, [88, 952, 904, 40],
                   fit_text_size(supporting_line, 880, 24, 14, 0.61), p["muted"], font="mono",
                   align="center", valign="center", at=s + 24, dur=mid - s - 24,
                   anim=anim_fade_up(10, 16), tracking=0.02)
    else:
        fb_title = str(frontier.get("fallback_title") or "Your next step is yours.")
        fsize, flines = layout_paragraph(fb_title, 900, 2, [100, 92, 84, 76, 68, 60], 0.56)
        f.text("\n".join(flines), [60, 500, 960, 260], fsize, p["fg"], font="bold",
               align="center", valign="center", at=s + 4, dur=mid - s - 4,
               anim=anim_fade_up(12, 30), line_height=int(fsize * 1.12))
        fb_cap = str(frontier.get("fallback_caption") or "Keep showing up in 2027.")
        f.text(fb_cap, [88, 800, 904, 70], fit_text_size(fb_cap, 880, 44, 24, 0.55),
               p["muted"], font="medium", align="center", valign="center", at=s + 14,
               dur=mid - s - 14, anim=anim_fade_up(12, 22))
    # ascending unlock path
    pts = [(176, 1310), (356, 1274), (532, 1204), (700, 1188), (850, 1114), (912, 1054)]
    cmds = [["M", pts[0][0], pts[0][1]]] + [["L", x, y] for x, y in pts[1:]]
    f.path([0, 0, W, H], [W, H], cmds, at=s + 16, dur=mid - s - 16, stroke=p["accent"],
           stroke_width=7, trim_end=[{"at": 0, "value": 0, "ease": SMOOTH},
                                     {"at": 24, "value": 100}])
    for i, (x, y) in enumerate(pts):
        d = s + 16 + i * 3
        sz = 72 if i == len(pts) - 1 else 34
        if i == len(pts) - 1:
            f.solid([x - 54, y - 54, 108, 108], hexa(p["accent"], 0.18), radius=54, at=d,
                    dur=mid - d, anim=anim_pop(12, 0.5, 0))
            f.solid([x - 34, y - 34, 68, 68], p["accent"], radius=34, at=d, dur=mid - d,
                    anim=anim_pop(12, 0.5, 0))
            f.solid([x - 11, y - 11, 22, 22], "#ffffff", radius=11, at=d + 5, dur=mid - d - 5,
                    anim=anim_fade(8))
        else:
            f.solid([x - sz // 2, y - sz // 2, sz, sz], p["accent"], radius=sz // 2, at=d,
                    dur=mid - d, anim=anim_pop(10, 0.4, 0))

    # Scene B: keep going close
    close_headline = str(close.get("headline") or "Keep going.")
    close_caption = str(close.get("caption") or "Your next unlock is waiting.")
    close_brand = str(close.get("brand") or "Mathua")
    close_legal = str(close.get("legal") or "Open source · MIT")
    close_url = str(close.get("url") or "mathua.com/wrapped")
    f.solid([130, 860, 220, 220], hexa("#ffd447", 0.16), radius=110, at=mid, dur=e - mid,
            anim=anim_pop(20, 0.86, 0))
    f.text(close_headline, [64, 520, 952, 190],
           fit_text_size(close_headline, 930, 150, 72, 0.55), p["fg"], font="bold",
           align="center", valign="center", at=mid + 1, dur=e - mid - 1, anim=anim_pop(12, 0.9, 26))
    f.text(close_caption, [88, 726, 904, 84],
           fit_text_size(close_caption, 880, 44, 24, 0.54), p["muted"], font="medium",
           align="center", valign="center", at=mid + 5, dur=e - mid - 5, anim=anim_fade_up(10, 20))
    f.text(close_brand, [88, 900, 904, 110], fit_text_size(close_brand, 880, 84, 48, 0.56),
           p["fg"], font="bold", align="center", valign="center", at=mid + 11, dur=e - mid - 11,
           anim=anim_fade_up(10, 20))
    f.text(close_legal, [88, 1018, 904, 38], fit_text_size(close_legal, 880, 24, 14, 0.61),
           p["muted"], font="mono", align="center", valign="center", at=mid + 13,
           dur=e - mid - 13, anim=anim_fade_up(10, 16), tracking=0.08)
    url_w = min(860, max(420, int(len(close_url) * 38 * 0.58) + 90))
    f.pill((W - url_w) // 2, 1094, url_w, 94, close_url, p["accent"], p["accent_fg"],
           size=fit_text_size(close_url, url_w - 50, 38, 20, 0.58), font="bold",
           at=mid + 15, dur=e - mid - 15, anim=anim_pop(12, 0.9, 20))

    return f


def main():
    parser = argparse.ArgumentParser(description="Build the Wrapped v2 film from a WrappedFilmModel JSON file")
    parser.add_argument("--model", default=DEFAULT_MODEL, help="film model JSON path")
    parser.add_argument("--out", default=OUT_PATH, help="output Bloodshot project JSON path")
    args = parser.parse_args()
    model = load_model(args.model)
    f = build_wrapped_v2(model)
    f.save(args.out)


if __name__ == "__main__":
    main()
