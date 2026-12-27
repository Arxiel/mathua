#!/usr/bin/env python3
"""Build Bloodshot JSON projects for Mathua Wrapped 2026 and the Mathua launch film."""
import json
import os
import random

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
FPS = 30
BPM = 108
BEAT = 60.0 / BPM


def bar_f(k):
    return int(round(k * 4 * FPS * BEAT))


def hexa(color, alpha):
    a = max(0, min(255, int(round(alpha * 255))))
    return f"{color}{a:02x}"


def even_rect(rect):
    x, y, w, h = [int(round(v)) for v in rect]
    w -= w % 2
    h -= h % 2
    x -= x % 2
    y -= y % 2
    return [x, y, w, h]


# Easing presets: outgoing segment of first key carries the easing.
SMOOTH = "smooth"


def anim_fade_up(dur=16, dy=36):
    return {
        "opacity": [
            {"at": 0, "value": 0, "ease": SMOOTH},
            {"at": dur, "value": 1},
        ],
        "ty": [
            {"at": 0, "value": dy, "ease": "bezier", "bezier": [0.16, 1, 0.3, 1]},
            {"at": dur, "value": 0},
        ],
    }


def anim_fade(dur=12):
    return {
        "opacity": [
            {"at": 0, "value": 0, "ease": SMOOTH},
            {"at": dur, "value": 1},
        ]
    }


def anim_pop(dur=16, s0=0.86, dy=24):
    return {
        "opacity": [
            {"at": 0, "value": 0, "ease": SMOOTH},
            {"at": max(4, int(dur * 0.6)), "value": 1},
        ],
        "scale_x": [
            {"at": 0, "value": s0, "ease": "bezier", "bezier": [0.16, 1, 0.3, 1]},
            {"at": dur, "value": 1},
        ],
        "scale_y": [
            {"at": 0, "value": s0, "ease": "bezier", "bezier": [0.16, 1, 0.3, 1]},
            {"at": dur, "value": 1},
        ],
        "ty": [
            {"at": 0, "value": dy, "ease": "bezier", "bezier": [0.16, 1, 0.3, 1]},
            {"at": dur, "value": 0},
        ],
    }


def anim_grow_y(dur=20):
    return {
        "scale_y": [
            {"at": 0, "value": 0.0, "ease": "bezier", "bezier": [0.16, 1, 0.3, 1]},
            {"at": dur, "value": 1},
        ]
    }


def anim_grow_x(dur=20):
    return {
        "scale_x": [
            {"at": 0, "value": 0.0, "ease": "bezier", "bezier": [0.16, 1, 0.3, 1]},
            {"at": dur, "value": 1},
        ]
    }


class Film:
    def __init__(self, size, frames):
        self.w, self.h = size
        self.frames = frames
        self.rate = "30"
        self.media = {}
        self._media_keys = {}
        self.clips = []
        self._tracks = 0

    def add_media(self, gen):
        key = json.dumps(gen, sort_keys=True, ensure_ascii=False)
        if key in self._media_keys:
            return self._media_keys[key]
        mid = f"m{len(self.media) + 1}"
        self.media[mid] = gen
        self._media_keys[key] = mid
        return mid

    def new_track(self):
        t = self._tracks
        self._tracks += 1
        return t

    def add(self, gen, rect, at, dur, anim=None, track=None, extra_transform=None, opacity=None):
        at = int(round(at))
        dur = int(round(dur))
        if dur <= 0:
            raise ValueError(f"non-positive duration for {gen}")
        if at < 0:
            at = 0
        clip = {
            "id": f"c{len(self.clips) + 1}",
            "src": self.add_media(gen),
            "track": self.new_track() if track is None else track,
            "at": at,
            "in": 0,
            "duration": dur,
            "rect": even_rect(rect),
        }
        tr = {}
        if anim:
            tr.update(anim)
        if extra_transform:
            tr.update(extra_transform)
        if opacity is not None:
            clip["opacity"] = opacity
        if tr:
            clip["transform"] = tr
        self.clips.append(clip)
        return clip

    def text(self, text, rect, size, color, font="medium", align="left", valign="top",
             at=0, dur=None, anim=None, tracking=0.0, line_height=None, opacity=None, gen_extra=None):
        fname = {
            "regular": "fonts/SpaceGrotesk-Regular.ttf",
            "medium": "fonts/SpaceGrotesk-Medium.ttf",
            "bold": "fonts/SpaceGrotesk-Bold.ttf",
            "mono": "fonts/JetBrainsMono-Regular.ttf",
            "monobold": "fonts/JetBrainsMono-Bold.ttf",
        }[font]
        gen = {
            "type": "text",
            "text": text,
            "size": int(size),
            "color": color,
            "font": fname,
            "align": align,
            "valign": valign,
        }
        if tracking:
            gen["tracking_em"] = tracking
        if line_height:
            gen["line_height"] = int(round(line_height))
        if size >= 250:
            # large display text uses the vector text animator (bitmap atlas cell is too small)
            gen["animator"] = {"opacity": 1}
        if gen_extra:
            gen.update(gen_extra)
        if dur is None:
            dur = self.frames - at
        return self.add(gen, rect, at, dur, anim=anim, opacity=opacity)

    def solid(self, rect, color, radius=0, at=0, dur=None, anim=None, extra_transform=None, opacity=None):
        gen = {"type": "solid", "color": color, "radius": int(radius)}
        if dur is None:
            dur = self.frames - at
        return self.add(gen, rect, at, dur, anim=anim, extra_transform=extra_transform, opacity=opacity)

    def gradient(self, rect, c1, c2, angle=140, at=0, dur=None):
        gen = {"type": "gradient", "from": c1, "to": c2, "angle": angle}
        if dur is None:
            dur = self.frames - at
        return self.add(gen, rect, at, dur)

    def path(self, rect, viewbox, commands, at, dur, stroke=None, stroke_width=4, fill=None,
             trim_end=None, trim_start=None, anim=None, track=None):
        gen = {"type": "path", "viewbox": list(viewbox), "commands": commands}
        if fill:
            gen["fill"] = fill
        if stroke:
            gen["stroke"] = stroke
            gen["stroke_width"] = stroke_width
        if trim_end is not None:
            gen["trim_end"] = trim_end
        if trim_start is not None:
            gen["trim_start"] = trim_start
        return self.add(gen, rect, at, dur, anim=anim, track=track)

    def pill(self, x, y, w, h, label, fill, text_color, size=32, font="bold", at=0, dur=None,
             anim=None, radius=None, align="center", pad=24):
        if dur is None:
            dur = self.frames - at
        r = h // 2 if radius is None else radius
        self.solid([x, y, w, h], fill, radius=r, at=at, dur=dur, anim=anim)
        self.text(label, [x + pad, y, w - 2 * pad, h], size, text_color, font=font,
                  align=align, valign="center", at=at, dur=dur, anim=anim)

    def countup(self, values, rect, size, color, font="bold", align="center", valign="center",
                at=0, until=None, step=2, first_anim=None, tracking=0.0, start_track=None):
        if until is None:
            until = self.frames
        track = self.new_track() if start_track is None else start_track
        n = len(values)
        for i, v in enumerate(values):
            s = at + i * step
            e = until if i == n - 1 else min(until, at + (i + 1) * step)
            if s >= until:
                break
            self.text(str(v), rect, size, color, font=font, align=align, valign=valign,
                      at=s, dur=max(1, e - s), anim=first_anim if i == 0 else None,
                      tracking=tracking)
            self.clips[-1]["track"] = track

    def to_json(self):
        return {
            "version": 1,
            "rate": self.rate,
            "size": [self.w, self.h],
            "media": self.media,
            "clips": self.clips,
        }

    def save(self, path):
        data = self.to_json()
        with open(path, "w", encoding="utf-8") as fh:
            json.dump(data, fh, ensure_ascii=False, indent=1)
        print(f"wrote {path}: {len(self.clips)} clips, {len(self.media)} media, {self._tracks} tracks")


# ---------------------------------------------------------------------------
# Wrapped 2026: vertical 1080x1920, 16 bars @ 108 BPM
# ---------------------------------------------------------------------------

W, H = 1080, 1920
WRAPPED_FRAMES = 1067
ACT_BOUNDS = [0, bar_f(2), bar_f(5), bar_f(8), bar_f(11), bar_f(14), WRAPPED_FRAMES]

WPAL = [
    {"bg1": "#f7f8fa", "bg2": "#e3ebff", "fg": "#0d1117", "muted": "#596274", "accent": "#1448c8", "accent_fg": "#ffffff"},
    {"bg1": "#0b2444", "bg2": "#123a66", "fg": "#f4f8fc", "muted": "#a4bddb", "accent": "#f2c138", "accent_fg": "#0b2444"},
    {"bg1": "#1239a8", "bg2": "#0a2774", "fg": "#ffffff", "muted": "#c6d4ff", "accent": "#ffd447", "accent_fg": "#0a1d5c"},
    {"bg1": "#0f1216", "bg2": "#1c2531", "fg": "#f5f7fa", "muted": "#9aa8ba", "accent": "#5aa9ff", "accent_fg": "#06101f"},
    {"bg1": "#f7f8fa", "bg2": "#e7f2ec", "fg": "#0d1117", "muted": "#5b6a63", "accent": "#0d6e4f", "accent_fg": "#ffffff"},
    {"bg1": "#ffffff", "bg2": "#eef1ff", "fg": "#0a0a0c", "muted": "#59606e", "accent": "#1448c8", "accent_fg": "#ffffff"},
]
W_ACTS = ["Curiosity", "Discovery", "Achievement", "Intensity", "Reflection", "Optimism"]


def wrapped_chrome(f, act, start, end):
    p = WPAL[act]
    f.gradient([0, 0, W, H], p["bg1"], p["bg2"], angle=160, at=start, dur=end - start)
    # top chrome
    f.text("MATHUA", [88, 120, 320, 56], 36, p["fg"], font="bold", align="left", valign="center",
           at=start, dur=end - start, tracking=0.02)
    f.text("WRAPPED 2026", [560, 124, 432, 48], 22, p["muted"], font="mono", align="right",
           valign="center", at=start, dur=end - start, tracking=0.1)
    # footer
    f.text(f"0{act + 1} / {W_ACTS[act].upper()}", [88, 1704, 520, 40], 21, p["muted"], font="mono",
           align="left", valign="center", at=start, dur=end - start, tracking=0.1)
    f.text("2026", [800, 1704, 192, 40], 21, p["muted"], font="mono", align="right",
           valign="center", at=start, dur=end - start, tracking=0.1)
    # 6 segment progress bar
    x0, y0, w, h, gap = 88, 1770, 140, 10, 13
    for i in range(6):
        if i == act:
            col = p["accent"]
        elif i < act:
            col = hexa(p["fg"], 0.42)
        else:
            col = hexa(p["fg"], 0.14)
        f.solid([x0 + i * (w + gap), y0, w, h], col, radius=5, at=start, dur=end - start)


def build_wrapped():
    f = Film((W, H), WRAPPED_FRAMES)

    # --- Act 0: Curiosity (bars 0-1, frames 0..133) -------------------------
    s, e = ACT_BOUNDS[0], ACT_BOUNDS[1]
    p = WPAL[0]
    wrapped_chrome(f, 0, s, e)
    # soft decorative circles
    f.solid([230, 520, 620, 620], hexa(p["accent"], 0.07), radius=310, at=s, dur=e - s,
            anim=anim_pop(26, 0.86, 0))
    f.solid([700, 860, 220, 220], hexa(p["accent"], 0.06), radius=110, at=s, dur=e - s,
            anim=anim_pop(30, 0.86, 0))
    f.text("A YEAR ON MATHUA", [88, 618, 904, 40], 24, p["accent"], font="mono", align="center",
           valign="center", at=4, dur=e - 4, anim=anim_fade_up(14, 20), tracking=0.16)
    f.text("2026", [40, 660, 1000, 430], 360, p["fg"], font="bold", align="center",
           valign="center", at=4, dur=e - 4, anim=anim_pop(20, 0.88, 40))
    f.text("Mathua Wrapped", [88, 1116, 904, 84], 58, p["fg"], font="medium", align="center",
           valign="center", at=18, dur=e - 18, anim=anim_fade_up(16, 30))
    f.solid([480, 1232, 120, 5], p["accent"], radius=2, at=28, dur=e - 28,
            extra_transform={"scale_x": [{"at": 0, "value": 0, "ease": SMOOTH}, {"at": 14, "value": 1}]})
    f.pill(290, 1276, 500, 84, "Emmy Noether · @emmy", p["accent"], p["accent_fg"],
           size=32, font="bold", at=34, dur=e - 34, anim=anim_fade_up(14, 24))

    # --- Act 1: Discovery (bars 2-4, frames 133..333) -----------------------
    s, e = ACT_BOUNDS[1], ACT_BOUNDS[2]
    p = WPAL[1]
    wrapped_chrome(f, 1, s, e)
    # Scene A: 133..200
    mid = bar_f(3)
    f.solid([180, 500, 720, 720], hexa("#ffffff", 0.04), radius=360, at=s, dur=mid - s,
            anim=anim_fade(20))
    f.text("SHOWING UP", [88, 540, 904, 44], 24, p["accent"], font="mono", align="center",
           valign="center", at=s + 4, dur=mid - s - 4, anim=anim_fade_up(12, 18), tracking=0.16)
    f.countup([0, 33, 72, 104, 127, 143, 157], [60, 600, 960, 480], 400, p["fg"], font="bold",
              align="center", valign="center", at=s, until=mid, step=2, first_anim=anim_fade(4))
    f.text("days you showed up", [88, 1100, 904, 80], 56, p["fg"], font="medium", align="center",
           valign="center", at=s + 12, dur=mid - s - 12, anim=anim_fade_up(14, 26))
    # Scene B: 200..333
    f.text("YEAR IN PIXELS", [88, 350, 904, 40], 26, p["accent"], font="mono", align="center",
           valign="center", at=mid, dur=e - mid, anim=anim_fade_up(12, 16), tracking=0.16)
    cols, rows, cell, gap = 14, 12, 48, 10
    grid_w = cols * cell + (cols - 1) * gap
    grid_h = rows * cell + (rows - 1) * gap
    gx = (W - grid_w) // 2
    gy = 430
    # deterministic goal-day pattern with 138 goal days and max 16-day run
    rng = random.Random(7)
    non_goal = None
    for seed in range(1, 5000):
        r = random.Random(seed)
        cand = sorted(r.sample(range(157), 19))
        goals = [i for i in range(157) if i not in set(cand)]
        run = 1
        best = 1
        best_start = 0
        cur_start = 0
        for j in range(1, len(goals)):
            if goals[j] == goals[j - 1] + 1:
                run += 1
                if run > best:
                    best = run
                    best_start = cur_start
            else:
                run = 1
                cur_start = goals[j]
        if best == 16:
            non_goal = cand
            streak_start = best_start
            break
    if non_goal is None:
        raise RuntimeError("no goal pattern found")
    non_goal_set = set(non_goal)
    streak_set = set(range(streak_start, streak_start + 16))
    goal_alphas = (0.5, 0.62, 0.74, 0.86)
    rows_per_band = 4
    for band in range(3):
        groups = {}
        for r in range(band * rows_per_band, (band + 1) * rows_per_band):
            for c in range(cols):
                idx = r * cols + c
                if idx >= 157:
                    col = hexa(p["fg"], 0.06)
                elif idx in non_goal_set:
                    col = hexa(p["muted"], 0.42)
                elif idx in streak_set:
                    col = p["accent"]
                else:
                    col = hexa(p["accent"], goal_alphas[(idx * 37 + idx // cols) % len(goal_alphas)])
                x = gx + c * (cell + gap)
                y = gy + r * (cell + gap)
                groups.setdefault(col, []).append((x, y))
        band_at = mid + band * 4
        for col, cells in groups.items():
            cmds = []
            for cx, cy in cells:
                cmds.extend([["M", cx, cy], ["L", cx + cell, cy],
                             ["L", cx + cell, cy + cell], ["L", cx, cy + cell], ["Z"]])
            f.path([0, 0, W, H], [W, H], cmds, at=band_at, dur=e - band_at, fill=col,
                   anim={"opacity": [{"at": 0, "value": 0, "ease": SMOOTH}, {"at": 10, "value": 1}]})
    f.text("138 goal days", [88, 1168, 904, 130], 100, p["fg"], font="bold", align="center",
           valign="center", at=mid + 12, dur=e - mid - 12, anim=anim_fade_up(14, 28))
    f.text("out of 157 days shown", [88, 1300, 904, 44], 26, p["muted"], font="mono", align="center",
           valign="center", at=mid + 22, dur=e - mid - 22, anim=anim_fade_up(12, 18), tracking=0.04)
    f.pill(280, 1386, 520, 84, "16-day longest run", p["accent"], p["accent_fg"], size=32,
           font="bold", at=mid + 32, dur=e - mid - 32, anim=anim_fade_up(14, 24))

    # --- Act 2: Achievement (bars 5-7, frames 333..533) ---------------------
    s, e = ACT_BOUNDS[2], ACT_BOUNDS[3]
    p = WPAL[2]
    wrapped_chrome(f, 2, s, e)
    mid = bar_f(6)
    # Scene A: 333..400 (1 bar)
    f.solid([250, 480, 580, 580], hexa(p["accent"], 0.07), radius=290, at=s, dur=mid - s,
            anim=anim_fade(18))
    f.text("XP EARNED", [88, 520, 904, 42], 24, p["accent"], font="mono", align="center",
           valign="center", at=s + 4, dur=mid - s - 4, anim=anim_fade_up(10, 16), tracking=0.16)
    f.countup([0, "2,140", "5,480", "9,110", "12,760", "14,980", "16,020"],
              [40, 584, 1000, 310], 264, p["fg"], font="bold", align="center", valign="center",
              at=s, until=mid, step=3, first_anim=anim_fade(4))
    f.text("XP earned in 2026", [88, 924, 904, 76], 54, p["fg"], font="medium", align="center",
           valign="center", at=s + 12, dur=mid - s - 12, anim=anim_fade_up(12, 22))
    f.pill(88, 1080, 432, 96, "23 mastered", hexa("#ffffff", 0.16), p["fg"], size=34,
           at=s + 22, dur=mid - s - 22, anim=anim_fade_up(12, 22))
    f.pill(560, 1080, 432, 96, "8 proofs solved", hexa("#ffffff", 0.16), p["fg"], size=34,
           at=s + 30, dur=mid - s - 30, anim=anim_fade_up(12, 22))
    # Scene B: 400..533 (2 bars)
    f.text("MASTERY", [88, 522, 904, 42], 24, p["accent"], font="mono", align="center",
           valign="center", at=mid, dur=e - mid, anim=anim_fade_up(12, 16), tracking=0.16)
    f.text("23 concepts mastered", [60, 578, 960, 110], 82, p["fg"], font="bold", align="center",
           valign="center", at=mid + 4, dur=e - mid - 4, anim=anim_fade_up(14, 28))
    f.text("83.8% mastery", [88, 760, 440, 48], 34, p["fg"], font="bold", align="left",
           valign="center", at=mid + 14, dur=e - mid - 14, anim=anim_fade_up(12, 16))
    f.text("of your frontier", [552, 760, 440, 48], 26, p["muted"], font="mono", align="right",
           valign="center", at=mid + 14, dur=e - mid - 14, anim=anim_fade_up(12, 16))
    f.solid([88, 826, 904, 24], hexa("#ffffff", 0.20), radius=12, at=mid + 8, dur=e - mid - 8)
    fill_w = int(round(904 * 0.838))
    f.solid([88, 826, fill_w, 24], p["accent"], radius=12, at=mid + 8, dur=e - mid - 8,
            extra_transform={"anchor_x": 88, "anchor_y": 838, **anim_grow_x(22)})
    # domain bars
    rows_data = [("Linear Algebra", 18, 962), ("Algebra", 5, 1114)]
    for i, (name, val, ry) in enumerate(rows_data):
        delay = 18 + i * 12
        f.text(name, [88, ry, 560, 48], 34, p["fg"], font="medium", align="left", valign="center",
               at=mid + delay, dur=e - mid - delay, anim=anim_fade_up(12, 16))
        f.text(str(val), [800, ry, 192, 48], 36, p["accent"], font="bold", align="right",
               valign="center", at=mid + delay, dur=e - mid - delay, anim=anim_fade_up(12, 16))
        by = ry + 58
        f.solid([88, by, 904, 16], hexa("#ffffff", 0.18), radius=8, at=mid + delay, dur=e - mid - delay)
        bw = int(round(904 * val / 23.0))
        f.solid([88, by, max(bw, 16), 16], p["accent"], radius=8, at=mid + delay, dur=e - mid - delay,
                extra_transform={"anchor_x": 88, "anchor_y": by + 8, **anim_grow_x(20)})

    # --- Act 3: Intensity (bars 8-10, frames 533..733) ----------------------
    s, e = ACT_BOUNDS[3], ACT_BOUNDS[4]
    p = WPAL[3]
    wrapped_chrome(f, 3, s, e)
    mid = bar_f(9)
    # Scene A: 533..600 (1 bar)
    f.text("LONGEST RUN", [88, 520, 904, 42], 24, p["accent"], font="mono", align="center",
           valign="center", at=s + 4, dur=mid - s - 4, anim=anim_fade_up(10, 16), tracking=0.16)
    f.countup([0, 4, 9, 13, 15, 16], [240, 560, 600, 480], 440, p["fg"], font="bold",
              align="center", valign="center", at=s, until=mid, step=2, first_anim=anim_fade(4))
    f.text("days in a row", [88, 1056, 904, 80], 56, p["fg"], font="medium", align="center",
           valign="center", at=s + 10, dur=mid - s - 10, anim=anim_fade_up(12, 24))
    block, bgap = 34, 12
    total = 16 * block + 15 * bgap
    bx = (W - total) // 2
    for i in range(16):
        d = int(round(i * 1.1))
        f.solid([bx + i * (block + bgap), 1196, block, block], p["accent"], radius=8,
                at=s + 16 + d, dur=mid - s - 16 - d,
                anim={"opacity": [{"at": 0, "value": 0, "ease": SMOOTH}, {"at": 6, "value": 1}]})
    # Scene B: 600..733 (2 bars)
    f.text("YOUR PEAK WINDOW", [88, 360, 904, 42], 24, p["accent"], font="mono", align="center",
           valign="center", at=mid, dur=e - mid, anim=anim_fade_up(10, 16), tracking=0.16)
    f.countup([0, 34, 68, 89, 97, "100%"], [60, 404, 960, 310], 280, p["fg"], font="bold",
              align="center", valign="center", at=mid, until=e, step=2, first_anim=anim_fade(4))
    f.text("of attempts landed", [88, 734, 904, 70], 52, p["fg"], font="medium", align="center",
           valign="center", at=mid + 10, dur=e - mid - 10, anim=anim_fade_up(12, 22))
    f.text("17:00–22:59 UTC", [60, 830, 960, 96], 76, p["accent"], font="bold", align="center",
           valign="center", at=mid + 18, dur=e - mid - 18, anim=anim_fade_up(12, 22))
    # 24 hour strip
    hb, hgap = 30, 8
    hx = 88
    hy = 1096
    for i in range(24):
        active = 17 <= i <= 22
        col = p["accent"] if active else hexa(p["fg"], 0.13)
        d = int(round(i * 0.45))
        f.solid([hx + i * (hb + hgap), hy, hb, 76], col, radius=8, at=mid + 16 + d,
                dur=e - mid - 16 - d,
                anim={"opacity": [{"at": 0, "value": 0, "ease": SMOOTH}, {"at": 8, "value": 1}]})
    f.text("00:00", [88, 1190, 160, 36], 22, p["muted"], font="mono", align="left",
           valign="center", at=mid + 26, dur=e - mid - 26, anim=anim_fade(10))
    f.text("23:00", [832, 1190, 160, 36], 22, p["muted"], font="mono", align="right",
           valign="center", at=mid + 26, dur=e - mid - 26, anim=anim_fade(10))
    f.pill(290, 1310, 500, 86, "Peaking on Mondays", p["accent"], p["accent_fg"], size=34,
           font="bold", at=mid + 34, dur=e - mid - 34, anim=anim_fade_up(14, 24))

    # --- Act 4: Reflection (bars 11-13, frames 733..933) --------------------
    s, e = ACT_BOUNDS[4], ACT_BOUNDS[5]
    p = WPAL[4]
    wrapped_chrome(f, 4, s, e)
    f.solid([330, 420, 420, 420], hexa(p["accent"], 0.05), radius=210, at=s, dur=e - s,
            anim=anim_fade(20))
    f.text("THE TAKEAWAY", [88, 392, 904, 42], 24, p["accent"], font="mono", align="center",
           valign="center", at=s + 4, dur=e - s - 4, anim=anim_fade_up(12, 16), tracking=0.16)
    f.text("You didn't cram.", [64, 520, 952, 132], 110, p["fg"], font="bold", align="center",
           valign="center", at=s + 10, dur=e - s - 10, anim=anim_fade_up(14, 30))
    f.text("You kept", [64, 650, 952, 132], 110, p["fg"], font="bold", align="center",
           valign="center", at=s + 18, dur=e - s - 18, anim=anim_fade_up(14, 30))
    f.text("showing up.", [64, 780, 952, 132], 110, p["accent"], font="bold", align="center",
           valign="center", at=s + 26, dur=e - s - 26, anim=anim_fade_up(14, 30))
    cap_at = bar_f(12)
    second = bar_f(13)
    f.text("Your 2026 in three numbers", [88, 1010, 904, 44], 26, p["muted"], font="mono",
           align="center", valign="center", at=cap_at, dur=e - cap_at, anim=anim_fade_up(12, 16),
           tracking=0.04)
    stats = [("157", "days shown"), ("138", "goal days"), ("16", "day run")]
    cw, cgap = 288, 20
    cx0 = 88
    for i, (num, label) in enumerate(stats):
        x = cx0 + i * (cw + cgap)
        y = 1108
        a = cap_at + 4 + i * 10
        anim = anim_fade_up(14, 28)
        f.solid([x, y, cw, 196], hexa(p["fg"], 0.06), radius=28, at=a, dur=e - a, anim=anim)
        f.text(num, [x, y + 26, cw, 96], 78, p["accent"], font="bold", align="center",
               valign="center", at=a, dur=e - a, anim=anim)
        f.text(label, [x, y + 122, cw, 44], 24, p["muted"], font="mono", align="center",
               valign="center", at=a, dur=e - a, anim=anim, tracking=0.04)
    # subtle continuous drift on caption area is skipped; chips land on beats

    # --- Act 5: Optimism (bars 14-15, frames 933..1067) ---------------------
    s, e = ACT_BOUNDS[5], ACT_BOUNDS[6]
    p = WPAL[5]
    wrapped_chrome(f, 5, s, e)
    f.solid([560, 460, 440, 440], hexa(p["accent"], 0.05), radius=220, at=s, dur=e - s,
            anim=anim_pop(28, 0.86, 0))
    f.solid([130, 850, 220, 220], hexa("#ffd447", 0.14), radius=110, at=s, dur=e - s,
            anim=anim_pop(26, 0.86, 0))
    f.text("Keep going.", [64, 570, 952, 210], 158, p["fg"], font="bold", align="center",
           valign="center", at=s + 4, dur=e - s - 4, anim=anim_pop(18, 0.9, 34))
    f.text("Your next unlock is waiting.", [88, 806, 904, 70], 48, p["muted"], font="medium",
           align="center", valign="center", at=s + 18, dur=e - s - 18, anim=anim_fade_up(14, 24))
    # ascending unlock path
    pts = [(176, 1122), (346, 1092), (512, 1022), (676, 1010), (828, 944), (906, 884)]
    cmds = [["M", pts[0][0], pts[0][1]]] + [["L", x, y] for x, y in pts[1:]]
    f.path([0, 0, W, H], [W, H], cmds, at=s + 24, dur=e - s - 24, stroke=p["accent"],
           stroke_width=8, trim_end=[{"at": 0, "value": 0, "ease": SMOOTH}, {"at": 26, "value": 100}])
    for i, (x, y) in enumerate(pts):
        d = s + 24 + i * 4
        sz = 72 if i == len(pts) - 1 else 40
        if i == len(pts) - 1:
            f.solid([x - 56, y - 56, 112, 112], hexa(p["accent"], 0.18), radius=56, at=d,
                    dur=e - d, anim=anim_pop(14, 0.5, 0))
            f.solid([x - 36, y - 36, 72, 72], p["accent"], radius=36, at=d, dur=e - d,
                    anim=anim_pop(14, 0.5, 0))
            f.solid([x - 12, y - 12, 24, 24], "#ffffff", radius=12, at=d + 6, dur=e - d - 6,
                    anim=anim_fade(8))
        else:
            f.solid([x - sz // 2, y - sz // 2, sz, sz], p["accent"], radius=sz // 2, at=d,
                    dur=e - d, anim=anim_pop(12, 0.4, 0))
    f.text("Mathua", [88, 1186, 904, 120], 96, p["fg"], font="bold", align="center",
           valign="center", at=s + 52, dur=e - s - 52, anim=anim_fade_up(14, 24))
    f.text("Open source · MIT", [88, 1314, 904, 42], 26, p["muted"], font="mono", align="center",
           valign="center", at=s + 52, dur=e - s - 52, anim=anim_fade_up(12, 18), tracking=0.08)
    f.pill(230, 1404, 620, 96, "mathua.com/wrapped", p["accent"], p["accent_fg"], size=40,
           font="bold", at=bar_f(15), dur=e - bar_f(15), anim=anim_pop(14, 0.9, 22))

    return f


# ---------------------------------------------------------------------------
# Launch film: landscape 1920x1080, 12 bars @ 108 BPM, 800 frames
# ---------------------------------------------------------------------------

LW, LH = 1920, 1080
LAUNCH_FRAMES = 800


class LScene:
    def __init__(self, f, bounds, palette, section_label, progress_index, progress_total=5,
                 top_right="OPEN SOURCE · ADAPTIVE MATH", footer_right="MATHUA.COM"):
        self.f = f
        self.s, self.e = bounds
        self.p = palette
        self.m = 104
        self.top_right = top_right
        self.section_label = section_label
        self.progress_index = progress_index
        self.progress_total = progress_total
        self.footer_right = footer_right

    def begin(self):
        f, s, e, p = self.f, self.s, self.e, self.p
        f.gradient([0, 0, LW, LH], p["bg1"], p["bg2"], angle=150, at=s, dur=e - s)
        # top chrome
        f.text("MATHUA", [self.m, 46, 280, 44], 30, p["fg"], font="bold", align="left",
               valign="center", at=s, dur=e - s, tracking=0.02)
        f.text(self.top_right, [960, 50, 856, 38], 20, p["muted"], font="mono", align="right",
               valign="center", at=s, dur=e - s, tracking=0.08)
        # footer
        f.text(self.section_label, [self.m, 976, 1000, 34], 18, p["muted"], font="mono",
               align="left", valign="center", at=s, dur=e - s, tracking=0.1)
        f.text(self.footer_right, [1060, 976, 756, 34], 18, p["muted"], font="mono",
               align="right", valign="center", at=s, dur=e - s, tracking=0.1)
        # progress segments
        total_w = 1712
        gap = 13
        w = (total_w - gap * (self.progress_total - 1)) // self.progress_total
        y = 1028
        for i in range(self.progress_total):
            if i == self.progress_index:
                col = p["accent"]
            elif i < self.progress_index:
                col = hexa(p["fg"], 0.42)
            else:
                col = hexa(p["fg"], 0.14)
            f.solid([self.m + i * (w + gap), y, w, 8], col, radius=4, at=s, dur=e - s)


def launch_chrome_palette(bg1, bg2, fg, muted, accent, accent_fg="", extra=None):
    p = {"bg1": bg1, "bg2": bg2, "fg": fg, "muted": muted, "accent": accent, "accent_fg": accent_fg or fg}
    if extra:
        p.update(extra)
    return p


def build_launch():
    f = Film((LW, LH), LAUNCH_FRAMES)
    light = launch_chrome_palette("#f7f8fa", "#e2eaff", "#0d1117", "#566072", "#1448c8", "#ffffff")
    light2 = launch_chrome_palette("#f7f8fa", "#e8eeff", "#0d1117", "#566072", "#1448c8", "#ffffff")
    light3 = launch_chrome_palette("#f9fafe", "#e9f0ff", "#0d1117", "#566072", "#1448c8", "#ffffff")
    cta = launch_chrome_palette("#1239a8", "#0a2774", "#ffffff", "#c3d2ff", "#ffd447", "#0a1d5c")
    yellow = "#ffd447"

    # --- Scene 0: Title (bars 0-1, frames 0..133) ---------------------------
    s, e = 0, bar_f(2)
    sc = LScene(f, (s, e), light, "00 / MATHUA", 0, top_right="OPEN SOURCE · ADAPTIVE MATH")
    sc.begin()
    p = light
    f.solid([1210, 180, 680, 680], hexa(p["accent"], 0.06), radius=340, at=s, dur=e - s,
            anim=anim_pop(26, 0.86, 0))
    # left title block
    f.text("OPEN SOURCE · ADAPTIVE MATH", [104, 198, 700, 44], 22, p["accent"], font="mono",
           align="left", valign="center", at=4, dur=e - 4, tracking=0.12, anim=anim_fade_up(12, 14))
    f.text("Mathua", [100, 252, 1000, 250], 220, p["fg"], font="bold", align="left",
           valign="center", at=4, dur=e - 4, anim=anim_pop(18, 0.9, 36))
    f.text("Learn math by mastery.", [104, 516, 1100, 90], 68, p["fg"], font="medium",
           align="left", valign="center", at=16, dur=e - 16, anim=anim_fade_up(14, 26))
    f.text("An adaptive engine with a checked prerequisite graph.", [108, 616, 1100, 48], 32,
           p["muted"], font="regular", align="left", valign="center", at=26, dur=e - 26,
           anim=anim_fade_up(14, 20))
    # mini constellation right
    pts = [(1300, 540), (1440, 438), (1584, 512), (1712, 366), (1790, 470)]
    cmds = [["M", pts[0][0], pts[0][1]]] + [["L", x, y] for x, y in pts[1:]]
    f.path([0, 0, LW, LH], [LW, LH], cmds, at=16, dur=e - 16, stroke=hexa(p["accent"], 0.55),
           stroke_width=5, trim_end=[{"at": 0, "value": 0, "ease": SMOOTH}, {"at": 34, "value": 100}])
    extra_edges = [(pts[1], (1584, 300)), (pts[2], (1790, 360)), ((1440, 438), (1584, 300))]
    for a, b in extra_edges:
        f.path([0, 0, LW, LH], [LW, LH], [["M", a[0], a[1]], ["L", b[0], b[1]]],
               at=26, dur=e - 26, stroke=hexa(p["accent"], 0.28), stroke_width=4,
               trim_end=[{"at": 0, "value": 0, "ease": SMOOTH}, {"at": 26, "value": 100}])
    for i, (x, y) in enumerate(pts + [(1584, 300), (1790, 360)]):
        d = 18 + i * 4
        sz = 42 if i % 2 == 0 else 34
        col = p["accent"] if i in (3, 6) else p["fg"]
        f.solid([x - sz // 2, y - sz // 2, sz, sz], col, radius=sz // 2, at=d, dur=e - d,
                anim=anim_pop(12, 0.4, 0))
    # stat cards
    cards = [("3,030", "concepts"), ("25", "domains"), ("9,090", "knowledge points")]
    cw, cgap = 552, 28
    cy = 760
    for i, (num, label) in enumerate(cards):
        x = 104 + i * (cw + cgap)
        a = 36 + i * 10
        anim = anim_fade_up(16, 30)
        f.solid([x, cy + 10, cw, 172], hexa("#0d1117", 0.08), radius=28, at=a, dur=e - a, anim=anim)
        f.solid([x, cy, cw, 172], "#ffffff", radius=28, at=a, dur=e - a, anim=anim)
        f.text(num, [x + 34, cy + 24, cw - 68, 88], 64, p["accent"], font="bold", align="left",
               valign="center", at=a, dur=e - a, anim=anim)
        f.text(label, [x + 34, cy + 112, cw - 68, 40], 24, p["muted"], font="mono", align="left",
               valign="center", at=a, dur=e - a, anim=anim, tracking=0.04)

    # --- Scene 1: Proof 1, prerequisite graph (bars 2-3, frames 133..267) ---
    s, e = bar_f(2), bar_f(4)
    sc = LScene(f, (s, e), light2, "01 / CHECKED PREREQUISITE GRAPH", 1)
    sc.begin()
    p = light2
    f.text("01 · PREREQUISITE GRAPH", [104, 196, 760, 40], 22, p["accent"], font="mono",
           align="left", valign="center", at=s + 4, dur=e - s - 4, tracking=0.12, anim=anim_fade_up(12, 14))
    f.text("The graph\nis enforced.", [100, 258, 840, 250], 112, p["fg"], font="bold",
           align="left", valign="top", at=s + 4, dur=e - s - 4, line_height=118,
           anim=anim_pop(18, 0.92, 30))
    f.text("A concept unlocks only when\nevery prerequisite is mastered.", [104, 564, 780, 120], 38,
           p["muted"], font="regular", align="left", valign="top", at=s + 16, dur=e - s - 16,
           line_height=50, anim=anim_fade_up(16, 24))
    f.pill(104, 766, 486, 70, "No cycles · checked at build time", hexa(p["accent"], 0.12),
           p["accent"], size=26, font="bold", at=s + 32, dur=e - s - 32, anim=anim_fade_up(14, 20))
    # graph card
    f.solid([950, 200, 810, 690], hexa("#0d1117", 0.06), radius=40, at=s + 6, dur=e - s - 6,
            anim=anim_fade_up(18, 26))
    f.solid([950, 190, 810, 690], "#ffffff", radius=40, at=s + 6, dur=e - s - 6,
            anim=anim_fade_up(18, 26))
    nodes = {
        "A": (1080, 360), "B": (1080, 560), "C": (1080, 760),
        "D": (1350, 440), "E": (1350, 660),
        "F": (1590, 360), "G": (1590, 650),
        "T": (1720, 520),
    }
    edges = [("A", "D"), ("B", "D"), ("B", "E"), ("C", "E"), ("D", "F"), ("E", "G"), ("D", "E"), ("F", "T"), ("G", "T")]
    for i, (a, b) in enumerate(edges):
        (x1, y1), (x2, y2) = nodes[a], nodes[b]
        f.path([0, 0, LW, LH], [LW, LH], [["M", x1, y1], ["L", x2, y2]],
               at=s + 10 + i * 2, dur=e - (s + 10 + i * 2), stroke=hexa(p["accent"], 0.55),
               stroke_width=5,
               trim_end=[{"at": 0, "value": 0, "ease": SMOOTH}, {"at": 20, "value": 100}])
    order = ["A", "B", "C", "D", "E", "F", "G", "T"]
    for i, key in enumerate(order):
        x, y = nodes[key]
        d = s + 16 + i * 4
        sz = 54 if key == "T" else 42
        if key == "T":
            f.solid([x - 46, y - 46, 92, 92], hexa(p["accent"], 0.18), radius=46, at=d,
                    dur=e - d, anim=anim_pop(14, 0.5, 0))
        f.solid([x - sz // 2, y - sz // 2, sz, sz], p["accent"] if key in "TEFG" else p["fg"],
                radius=sz // 2, at=d, dur=e - d, anim=anim_pop(12, 0.4, 0))
    # small card caption
    f.text("concepts", [1000, 806, 200, 36], 22, p["muted"], font="mono", align="left",
           valign="center", at=s + 26, dur=e - s - 26, anim=anim_fade(12))
    f.text("prerequisites", [1490, 806, 220, 36], 22, p["muted"], font="mono", align="right",
           valign="center", at=s + 26, dur=e - s - 26, anim=anim_fade(12))

    # --- Scene 2: Proof 2, mastery evidence (bars 4-6, frames 267..467) -----
    s, e = bar_f(4), bar_f(7)
    sc = LScene(f, (s, e), light3, "02 / EVIDENCE-BASED MASTERY", 2)
    sc.begin()
    p = light3
    f.text("02 · MASTERY", [104, 196, 760, 40], 22, p["accent"], font="mono", align="left",
           valign="center", at=s + 4, dur=e - s - 4, tracking=0.12, anim=anim_fade_up(12, 14))
    f.text("Mastery is\nevidence.", [100, 258, 840, 250], 112, p["fg"], font="bold",
           align="left", valign="top", at=s + 4, dur=e - s - 4, line_height=118,
           anim=anim_pop(18, 0.92, 30))
    f.text("Measured from your last six attempts.\nNot a streak. Not a guess.", [104, 564, 800, 120], 38,
           p["muted"], font="regular", align="left", valign="top", at=s + 16, dur=e - s - 16,
           line_height=50, anim=anim_fade_up(16, 24))
    f.pill(104, 766, 510, 70, "Six attempts. One clear signal.", hexa(p["accent"], 0.12),
           p["accent"], size=26, font="bold", at=s + 32, dur=e - s - 32, anim=anim_fade_up(14, 20))
    # chart card
    f.solid([950, 200, 810, 690], hexa("#0d1117", 0.06), radius=40, at=s + 6, dur=e - s - 6,
            anim=anim_fade_up(18, 26))
    f.solid([950, 190, 810, 690], "#ffffff", radius=40, at=s + 6, dur=e - s - 6,
            anim=anim_fade_up(18, 26))
    f.text("LAST SIX ATTEMPTS", [1000, 232, 480, 40], 22, p["muted"], font="mono", align="left",
           valign="center", at=s + 14, dur=e - s - 14, anim=anim_fade(12), tracking=0.08)
    # threshold line (dashed path)
    base_y = 752
    thresh_y = base_y - int(0.6 * 400)
    dash_cmds = []
    x = 982
    while x < 1722:
        dash_cmds.append(["M", x, thresh_y])
        dash_cmds.append(["L", min(x + 46, 1722), thresh_y])
        x += 68
    f.path([0, 0, LW, LH], [LW, LH], dash_cmds, at=s + 14, dur=e - s - 14,
           stroke=hexa(p["fg"], 0.38), stroke_width=3, anim=anim_fade(14))
    f.text("0.6 mastery line", [1420, thresh_y - 44, 300, 36], 22, p["muted"], font="mono",
           align="right", valign="center", at=s + 20, dur=e - s - 20, anim=anim_fade(12))
    vals = [0.54, 0.66, 0.72, 0.80, 0.88, 0.94]
    bw, bgap = 92, 28
    bx0 = 1004
    for i, val in enumerate(vals):
        bh = int(round(val * 400))
        col = hexa(p["fg"], 0.28) if val < 0.6 else (p["accent"] if i >= 2 else hexa(p["accent"], 0.62))
        d = s + 28 + i * 8
        f.solid([bx0 + i * (bw + bgap), base_y - bh, bw, bh], col, radius=18, at=d, dur=e - d,
                extra_transform={"anchor_x": bx0 + i * (bw + bgap) + bw // 2, "anchor_y": base_y,
                                 **anim_grow_y(18)})
        f.text(str(i + 1), [bx0 + i * (bw + bgap), base_y + 18, bw, 36], 22, p["muted"],
               font="mono", align="center", valign="center", at=d, dur=e - d, anim=anim_fade(10))
    f.pill(1478, 228, 230, 58, "Mastered", p["accent"], p["accent_fg"], size=26, font="bold",
           at=s + 94, dur=e - (s + 94), anim=anim_pop(14, 0.8, 12))

    # --- Scene 3: Proof 3, generated problems + spaced review (bars 7-8) ----
    s, e = bar_f(7), bar_f(9)
    sc = LScene(f, (s, e), light2, "03 / GENERATED PROBLEMS + FSRS-6 REVIEW", 3)
    sc.begin()
    p = light2
    f.text("03 · PRACTICE", [104, 196, 760, 40], 22, p["accent"], font="mono", align="left",
           valign="center", at=s + 4, dur=e - s - 4, tracking=0.12, anim=anim_fade_up(12, 14))
    f.text("Fresh problems.\nRight review.", [100, 258, 850, 230], 94, p["fg"], font="bold",
           align="left", valign="top", at=s + 4, dur=e - s - 4, line_height=102,
           anim=anim_pop(18, 0.92, 28))
    f.text("Generated problems with recomputed answers.\nFSRS-6 spaced review picks what's next.",
           [104, 552, 800, 110], 33, p["muted"], font="regular", align="left", valign="top",
           at=s + 16, dur=e - s - 16, line_height=46, anim=anim_fade_up(16, 24))
    f.pill(104, 700, 430, 68, "Answer recomputed · tested", hexa(p["accent"], 0.12),
           p["accent"], size=25, font="bold", at=s + 30, dur=e - s - 30, anim=anim_fade_up(14, 20))
    # two cards
    card_y, card_h, card_w = 200, 660, 395
    c1x, c2x = 950, 1365
    for cx, a in ((c1x, s + 6), (c2x, s + 14)):
        f.solid([cx, card_y + 10, card_w, card_h], hexa("#0d1117", 0.06), radius=36, at=a,
                dur=e - a, anim=anim_fade_up(18, 26))
        f.solid([cx, card_y, card_w, card_h], "#ffffff", radius=36, at=a, dur=e - a,
                anim=anim_fade_up(18, 26))
    # generated problem card
    f.text("GENERATED PROBLEM", [c1x + 28, card_y + 40, card_w - 56, 34], 19, p["muted"],
           font="mono", align="center", valign="center", at=s + 12, dur=e - s - 12,
           anim=anim_fade(12), tracking=0.08)
    f.text("2x + 5 = 17", [c1x + 24, card_y + 120, card_w - 48, 92], 54, p["fg"], font="bold",
           align="center", valign="center", at=s + 16, dur=e - s - 16, anim=anim_fade_up(14, 22))
    f.solid([c1x + 40, card_y + 242, card_w - 80, 3], hexa(p["accent"], 0.25), radius=1,
            at=s + 22, dur=e - s - 22)
    f.text("ANSWER", [c1x + 28, card_y + 272, card_w - 56, 34], 19, p["muted"], font="mono",
           align="center", valign="center", at=s + 26, dur=e - s - 26, anim=anim_fade(12),
           tracking=0.1)
    f.text("x = 6", [c1x + 24, card_y + 310, card_w - 48, 130], 86, p["accent"], font="bold",
           align="center", valign="center", at=s + 36, dur=e - s - 36, anim=anim_pop(16, 0.86, 24))
    # check badge
    cx0, cy0 = c1x + card_w // 2 - 34, card_y + 486
    f.solid([cx0, cy0, 68, 68], p["accent"], radius=34, at=s + 54, dur=e - s - 54, anim=anim_pop(14, 0.5, 0))
    f.path([cx0, cy0, 68, 68], [68, 68], [["M", 18, 35], ["L", 29, 46], ["L", 50, 22]],
           at=s + 58, dur=e - s - 58, stroke="#ffffff", stroke_width=7,
           trim_end=[{"at": 0, "value": 0, "ease": SMOOTH}, {"at": 12, "value": 100}])
    f.text("answer recomputed", [c1x + 24, card_y + 584, card_w - 48, 36], 22, p["muted"],
           font="mono", align="center", valign="center", at=s + 58, dur=e - s - 58, anim=anim_fade(12))
    # spaced review card
    f.text("SPACED REVIEW", [c2x + 28, card_y + 40, card_w - 56, 34], 19, p["muted"], font="mono",
           align="center", valign="center", at=s + 18, dur=e - s - 18, anim=anim_fade(12),
           tracking=0.08)
    f.text("FSRS-6", [c2x + 24, card_y + 96, card_w - 48, 88], 62, p["accent"], font="bold",
           align="center", valign="center", at=s + 24, dur=e - s - 24, anim=anim_fade_up(14, 22))
    f.text("spaced review", [c2x + 24, card_y + 180, card_w - 48, 40], 26, p["muted"],
           font="medium", align="center", valign="center", at=s + 30, dur=e - s - 30, anim=anim_fade(12))
    # timeline
    tl_x = c2x + 92
    tl_y0, tl_y1 = card_y + 262, card_y + 560
    f.path([0, 0, LW, LH], [LW, LH], [["M", tl_x, tl_y0], ["L", tl_x, tl_y1]],
           at=s + 30, dur=e - s - 30, stroke=hexa(p["accent"], 0.35), stroke_width=4,
           trim_end=[{"at": 0, "value": 0, "ease": SMOOTH}, {"at": 24, "value": 100}])
    labels = [("Today", 0), ("3 days", 1), ("7 days", 2), ("21 days", 3)]
    for i, (lab, _) in enumerate(labels):
        yy = tl_y0 + i * ((tl_y1 - tl_y0) // 3)
        d = s + 34 + i * 8
        f.solid([tl_x - 14, yy - 14, 28, 28], p["accent"] if i == 0 else "#ffffff",
                radius=14, at=d, dur=e - d, anim=anim_pop(12, 0.4, 0))
        if i != 0:
            f.solid([tl_x - 10, yy - 10, 20, 20], p["accent"], radius=10, at=d, dur=e - d)
        f.text(lab, [tl_x + 36, yy - 24, 210, 48], 32, p["fg"], font="medium", align="left",
               valign="center", at=d, dur=e - d, anim=anim_fade_up(12, 18))
    f.text("illustrative intervals", [c2x + 28, card_y + 596, card_w - 56, 32], 19, p["muted"],
           font="mono", align="center", valign="center", at=s + 60, dur=e - s - 60,
           anim=anim_fade(12), tracking=0.02)

    # --- Scene 4: CTA (bars 9-11, frames 600..800) --------------------------
    s, e = bar_f(9), LAUNCH_FRAMES
    sc = LScene(f, (s, e), cta, "OPEN SOURCE · MIT", 4, top_right="OPEN SOURCE · ADAPTIVE MATH",
                footer_right="MATHUA.COM")
    sc.begin()
    p = cta
    f.solid([1440, 470, 720, 720], hexa(p["accent"], 0.07), radius=360, at=s, dur=e - s,
            anim=anim_pop(28, 0.86, 0))
    f.solid([1150, 140, 320, 320], hexa("#ffffff", 0.05), radius=160, at=s, dur=e - s,
            anim=anim_pop(24, 0.86, 0))
    # left
    f.text("Mathua", [100, 236, 900, 220], 200, p["fg"], font="bold", align="left",
           valign="center", at=s + 6, dur=e - s - 6, anim=anim_pop(18, 0.92, 30))
    f.text("Learn math by mastery.", [104, 476, 860, 84], 60, p["fg"], font="medium",
           align="left", valign="center", at=s + 16, dur=e - s - 16, anim=anim_fade_up(14, 26))
    f.text("Open-source adaptive math learning.\nGo + Next.js. MIT licensed.", [108, 584, 860, 104],
           32, p["muted"], font="regular", align="left", valign="top", at=s + 26, dur=e - s - 26,
           line_height=44, anim=anim_fade_up(14, 22))
    f.text("github.com/mathua-com/mathua", [108, 748, 860, 44], 28, p["accent"], font="mono",
           align="left", valign="center", at=s + 88, dur=e - s - 88, anim=anim_fade_up(12, 18),
           tracking=0.02)
    # right tiles
    t1x, t1y, t1w, t1h = 1096, 300, 700, 170
    a1 = s + 26
    anim1 = anim_fade_up(16, 28)
    f.solid([t1x, t1y + 10, t1w, t1h], hexa("#0a1d5c", 0.25), radius=36, at=a1, dur=e - a1, anim=anim1)
    f.solid([t1x, t1y, t1w, t1h], p["accent"], radius=36, at=a1, dur=e - a1, anim=anim1)
    f.text("Start learning at", [t1x, t1y + 26, t1w, 44], 30, p["accent_fg"], font="bold",
           align="center", valign="center", at=a1, dur=e - a1, anim=anim1)
    f.text("mathua.com", [t1x, t1y + 76, t1w, 76], 56, p["accent_fg"], font="bold",
           align="center", valign="center", at=a1, dur=e - a1, anim=anim1)
    t2x, t2y, t2w, t2h = 1096, 502, 700, 170
    a2 = s + 72
    anim2 = anim_fade_up(16, 28)
    f.solid([t2x, t2y, t2w, t2h], hexa("#ffffff", 0.12), radius=36, at=a2, dur=e - a2, anim=anim2)
    f.text("Mathua Wrapped 2026", [t2x, t2y + 28, t2w, 52], 38, p["fg"], font="bold",
           align="center", valign="center", at=a2, dur=e - a2, anim=anim2)
    f.text("mathua.com/wrapped", [t2x, t2y + 92, t2w, 48], 30, p["accent"], font="mono",
           align="center", valign="center", at=a2, dur=e - a2, anim=anim2, tracking=0.02)
    f.text("Open source · MIT", [1096, 718, 700, 42], 24, p["muted"], font="mono",
           align="center", valign="center", at=s + 110, dur=e - s - 110, anim=anim_fade(14),
           tracking=0.08)

    return f


def main():
    os.makedirs(ROOT, exist_ok=True)
    wrapped = build_wrapped()
    wrapped.save(os.path.join(ROOT, "wrapped.json"))
    launch = build_launch()
    launch.save(os.path.join(ROOT, "launch.json"))


if __name__ == "__main__":
    main()
