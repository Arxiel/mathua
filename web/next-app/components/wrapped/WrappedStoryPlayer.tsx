'use client'

import { useEffect, useMemo, useRef, useState } from 'react'
import LeagueAvatar from '../LeagueAvatar'
import { ChevronLeft, ChevronRight, Pause, Play, RotateCcw } from '../icons'
import { domainLabel } from '../../lib/graphDomains'
import type { WrappedPayload } from '../../lib/wrappedApi'
import type { AvatarFrameTier } from '../../lib/wrappedCardCanvas'
import type { SoundtrackActId } from '../../lib/wrappedSoundtrack'

interface StorySlide {
  id: string
  act: SoundtrackActId
  kicker: string
  hook: string
  heroValue: string
  heroUnit?: string
  detail: string
  subDetail?: string
  showAvatar?: boolean
  isWelcome?: boolean
  bars?: { label: string; value: string; pct: number }[]
  chips?: string[]
  chipsLabel?: string
  watermark?: string
}

interface StoryLook {
  dark: boolean
  bg: string
  glow: string
  secondaryGlow: string
  ink: string
  sub: string
  muted: string
  accent: string
  accentInk: string
  panel: string
  panelStrong: string
  rule: string
  grid: string
}

const STORY_LOOKS: Record<SoundtrackActId, StoryLook> = {
  curiosity: {
    dark: false,
    bg: '#f7f8fa',
    glow: 'rgba(20, 72, 200, 0.16)',
    secondaryGlow: 'rgba(13, 17, 23, 0.05)',
    ink: '#0d1117',
    sub: '#2d3542',
    muted: '#4c5564',
    accent: '#1448c8',
    accentInk: '#ffffff',
    panel: 'rgba(255, 255, 255, 0.72)',
    panelStrong: 'rgba(20, 72, 200, 0.08)',
    rule: 'rgba(13, 17, 23, 0.14)',
    grid: 'rgba(20, 72, 200, 0.07)',
  },
  discovery: {
    dark: true,
    bg: '#0b2444',
    glow: 'rgba(117, 204, 255, 0.22)',
    secondaryGlow: 'rgba(242, 193, 56, 0.12)',
    ink: '#f4f8fc',
    sub: '#cfe2f7',
    muted: '#a2c6ea',
    accent: '#f2c138',
    accentInk: '#0b2444',
    panel: 'rgba(244, 248, 252, 0.08)',
    panelStrong: 'rgba(242, 193, 56, 0.14)',
    rule: 'rgba(244, 248, 252, 0.18)',
    grid: 'rgba(244, 248, 252, 0.07)',
  },
  achievement: {
    dark: true,
    bg: '#1239a8',
    glow: 'rgba(255, 212, 71, 0.22)',
    secondaryGlow: 'rgba(99, 240, 181, 0.12)',
    ink: '#ffffff',
    sub: '#e2ebff',
    muted: '#bdd2ff',
    accent: '#ffd447',
    accentInk: '#0d1a40',
    panel: 'rgba(255, 255, 255, 0.1)',
    panelStrong: 'rgba(255, 212, 71, 0.16)',
    rule: 'rgba(255, 255, 255, 0.2)',
    grid: 'rgba(255, 255, 255, 0.07)',
  },
  intensity: {
    dark: true,
    bg: '#0f1216',
    glow: 'rgba(90, 169, 255, 0.22)',
    secondaryGlow: 'rgba(255, 107, 87, 0.1)',
    ink: '#f5f7fa',
    sub: '#c9d3e0',
    muted: '#9aa8bc',
    accent: '#5aa9ff',
    accentInk: '#0b121c',
    panel: 'rgba(245, 247, 250, 0.07)',
    panelStrong: 'rgba(90, 169, 255, 0.14)',
    rule: 'rgba(245, 247, 250, 0.16)',
    grid: 'rgba(245, 247, 250, 0.055)',
  },
  reflection: {
    dark: false,
    bg: '#f4f8f5',
    glow: 'rgba(13, 110, 79, 0.16)',
    secondaryGlow: 'rgba(20, 72, 200, 0.07)',
    ink: '#0d1117',
    sub: '#2d3542',
    muted: '#4c5564',
    accent: '#0d6e4f',
    accentInk: '#ffffff',
    panel: 'rgba(255, 255, 255, 0.76)',
    panelStrong: 'rgba(13, 110, 79, 0.08)',
    rule: 'rgba(13, 17, 23, 0.14)',
    grid: 'rgba(13, 110, 79, 0.065)',
  },
  optimism: {
    dark: false,
    bg: '#f8faff',
    glow: 'rgba(20, 72, 200, 0.16)',
    secondaryGlow: 'rgba(255, 212, 71, 0.14)',
    ink: '#0a0a0c',
    sub: '#2d3542',
    muted: '#4c5564',
    accent: '#1448c8',
    accentInk: '#ffffff',
    panel: 'rgba(255, 255, 255, 0.82)',
    panelStrong: 'rgba(20, 72, 200, 0.08)',
    rule: 'rgba(13, 17, 23, 0.13)',
    grid: 'rgba(20, 72, 200, 0.065)',
  },
}

interface WrappedStoryPlayerProps {
  payload: WrappedPayload
  avatarUrl?: string
  avatarPreset?: number | null
  frameTier: AvatarFrameTier
  onActChange?: (act: SoundtrackActId) => void
  onStartAudio?: () => void
  onFinishToCards: () => void
}

const SLIDE_DURATION_MS = 5200

function SlideBackdrop({ act, look, year, watermark }: { act: SoundtrackActId; look: StoryLook; year: number; watermark?: string }) {
  return (
    <div aria-hidden="true" className="pointer-events-none absolute inset-0 overflow-hidden">
      <div
        className="absolute -right-24 -top-28 h-72 w-72 rounded-full border"
        style={{ borderColor: look.rule }}
      />
      <div
        className="absolute -right-12 -top-16 h-52 w-52 rounded-full border"
        style={{ borderColor: look.rule }}
      />
      <div
        className="absolute -right-2 -top-6 h-32 w-32 rounded-full"
        style={{ backgroundColor: look.glow }}
      />
      {act === 'intensity' && (
        <div
          className="absolute inset-x-0 top-0 h-36 opacity-60"
          style={{
            backgroundImage: `repeating-linear-gradient(115deg, ${look.rule} 0 1px, transparent 1px 18px)`,
          }}
        />
      )}
      {act === 'discovery' && (
        <svg className="absolute right-0 top-0 h-44 w-44 opacity-40" viewBox="0 0 180 180" fill="none">
          <circle cx="150" cy="40" r="70" stroke={look.rule} strokeDasharray="4 8" />
          <circle cx="150" cy="40" r="42" stroke={look.rule} />
          <path d="M128 144 L144 118 L164 110" stroke={look.accent} strokeWidth="1.5" />
          <circle cx="128" cy="144" r="3.5" fill={look.accent} />
          <circle cx="164" cy="110" r="3.5" fill={look.accent} />
        </svg>
      )}
      {act === 'optimism' && (
        <svg className="absolute bottom-2 right-2 h-36 w-36 opacity-35" viewBox="0 0 220 220" fill="none">
          <path d="M18 190 L68 162 L110 130 L152 118 L196 54" stroke={look.rule} strokeWidth="2" />
          <circle cx="18" cy="190" r="5" fill={look.accent} />
          <circle cx="68" cy="162" r="4" fill={look.accent} opacity="0.75" />
          <circle cx="110" cy="130" r="4" fill={look.accent} opacity="0.6" />
          <circle cx="152" cy="118" r="4" fill={look.accent} opacity="0.45" />
          <circle cx="196" cy="54" r="8" stroke={look.accent} strokeWidth="2" />
        </svg>
      )}
      {act === 'reflection' && (
        <div
          className="absolute bottom-6 right-4 font-serif text-[150px] leading-none opacity-50"
          style={{ color: look.glow }}
        >
          ”
        </div>
      )}
      {act === 'achievement' && (
        <div
          className="absolute -bottom-10 -left-10 h-64 w-64 rotate-12"
          style={{ background: `linear-gradient(135deg, ${look.secondaryGlow}, transparent 70%)` }}
        />
      )}
      <div
        className="absolute bottom-10 left-2 font-serif text-[132px] leading-none tracking-tight opacity-[0.05]"
        style={{ color: look.ink }}
      >
        {watermark ?? String(year).slice(-2)}
      </div>
      <div
        className="absolute inset-0 opacity-70"
        style={{
          backgroundImage: `linear-gradient(${look.grid} 1px, transparent 1px), linear-gradient(90deg, ${look.grid} 1px, transparent 1px)`,
          backgroundSize: '48px 48px',
          maskImage: 'linear-gradient(160deg, rgba(0,0,0,0.65), transparent 55%)',
          WebkitMaskImage: 'linear-gradient(160deg, rgba(0,0,0,0.65), transparent 55%)',
        }}
      />
    </div>
  )
}

export default function WrappedStoryPlayer({
  payload,
  avatarUrl,
  avatarPreset,
  frameTier,
  onActChange,
  onStartAudio,
  onFinishToCards,
}: WrappedStoryPlayerProps) {
  const slides = useMemo<StorySlide[]>(() => {
    const list: StorySlide[] = []
    const h = payload.headline

    // Slide 0: Warm personal welcome
    list.push({
      id: 'welcome',
      act: 'curiosity',
      kicker: `Mathua Wrapped · ${payload.year}`,
      hook: `Welcome, ${payload.identity.display_name}.`,
      heroValue: `Your ${payload.year}`,
      heroUnit: 'in review',
      detail: `Take a moment to look back at everything you worked through in ${payload.year}. Turn sound on if you want the soundtrack, then step through your highlights.`,
      subDetail: 'Swipe or tap Next to move at your own pace.',
      showAvatar: true,
      isWelcome: true,
      watermark: String(payload.year),
    })

    // Act 1: Curiosity & anticipation
    const showingUpChips = [
      h.days_met_daily_goal > 0 ? `${h.days_met_daily_goal} goal days` : '',
      h.longest_streak_days > 0 ? `${h.longest_streak_days}-day streak` : '',
      payload.proofs.reasoning_solved > 0 ? `${payload.proofs.reasoning_solved} proofs solved` : '',
    ].filter(Boolean)
    list.push({
      id: 'curiosity',
      act: 'curiosity',
      kicker: 'Showing up',
      hook: `${payload.identity.display_name}, here is the year you built.`,
      heroValue: `${h.active_days}`,
      heroUnit: h.active_days === 1 ? 'active day' : 'active days',
      detail:
        payload.personal_headline ||
        `${h.total_attempts.toLocaleString()} problems worked through in ${payload.year}.`,
      subDetail: payload.study_rhythm
        ? `${payload.study_rhythm.chronotype} · ${payload.study_rhythm.chronotype_detail}`
        : `${h.active_answer_minutes.toLocaleString()} minutes spent solving.`,
      showAvatar: true,
      chips: showingUpChips,
    })

    // Act 2: Discovery & exploration (domains + consistency)
    if (payload.domains.breakdown.length > 0) {
      const top = payload.domains.breakdown.slice(0, 4)
      const maxAtt = Math.max(1, top[0]?.attempts ?? 1)
      list.push({
        id: 'discovery',
        act: 'discovery',
        kicker: 'Where you spent your time',
        hook: 'These topics pulled you back most.',
        heroValue: domainLabel(payload.domains.top_domain || top[0].domain),
        detail: `Practiced across ${payload.domains.domains_explored} ${payload.domains.domains_explored === 1 ? 'subject' : 'subjects'} with a ${h.longest_streak_days}-day best streak.`,
        bars: top.map((d) => ({
          label: domainLabel(d.domain),
          value: `${d.mastered_in_year} mastered`,
          pct: Math.max(12, Math.round((d.attempts / maxAtt) * 100)),
        })),
      })
    }

    // Act 3: Personal achievement
    const heroAch =
      payload.achievements?.hardest_concept_mastered ||
      payload.achievements?.greatest_accuracy_gain ||
      payload.achievements?.first_proof_completed
    const achievementChips = [
      payload.proofs.reasoning_solved > 0
        ? `${payload.proofs.reasoning_solved} ${payload.proofs.reasoning_solved === 1 ? 'proof' : 'proofs'} solved`
        : '',
      payload.fsrs.reviews_completed > 0
        ? `${payload.fsrs.reviews_completed} reviews completed`
        : '',
      h.net_xp > 0 ? `${h.net_xp.toLocaleString()} Net XP` : '',
    ].filter(Boolean)
    list.push({
      id: 'achievement',
      act: 'achievement',
      kicker: 'Standout moment',
      hook: heroAch ? heroAch.title : 'Steady progress, earned one step at a time.',
      heroValue: heroAch ? heroAch.value : `${h.concepts_mastered}`,
      heroUnit: heroAch ? undefined : h.concepts_mastered === 1 ? 'concept mastered' : 'concepts mastered',
      detail: heroAch
        ? heroAch.detail
        : `${h.net_xp.toLocaleString()} Net XP earned at ${h.accuracy_pct}% accuracy.`,
      subDetail: heroAch
        ? `${h.net_xp.toLocaleString()} Net XP earned at ${h.accuracy_pct}% accuracy.`
        : undefined,
      chips: heroAch
        ? achievementChips
        : payload.mastery.comeback
          ? [`Hardest comeback: ${payload.mastery.comeback.label} (${payload.mastery.comeback.misses_before} tries before it clicked)`]
          : achievementChips,
    })

    // Act 4: Competitive intensity (omitted when private or absent)
    if (
      !payload.competitive.hidden_by_privacy &&
      (payload.competitive.annual_rank > 0 || payload.competitive.league_weeks_competed > 0)
    ) {
      const tierCap = (payload.competitive.peak_league_tier || frameTier).toUpperCase()
      list.push({
        id: 'intensity',
        act: 'intensity',
        kicker: 'On the leaderboard',
        hook:
          payload.competitive.annual_rank > 0 &&
          payload.competitive.top_percentile > 0 &&
          payload.competitive.top_percentile <= 50
            ? `Finished in the top ${payload.competitive.top_percentile}% of learners.`
            : payload.competitive.annual_rank > 0
              ? `Ranked #${payload.competitive.annual_rank} across ${payload.year}.`
              : `Competed across ${payload.competitive.league_weeks_competed} league weeks.`,
        heroValue:
          payload.competitive.annual_rank > 0
            ? `#${payload.competitive.annual_rank}`
            : tierCap,
        heroUnit:
          payload.competitive.annual_rank > 0 ? `${tierCap} LEAGUE` : 'PEAK LEAGUE',
        detail:
          payload.competitive.best_week_xp > 0
            ? `Best week: ${payload.competitive.best_week_xp.toLocaleString()} XP · ${payload.competitive.league_podiums} league ${payload.competitive.league_podiums === 1 ? 'podium' : 'podiums'}.`
            : `${payload.competitive.league_weeks_competed} weeks competed.`,
        chips: payload.competitive.titles.slice(0, 3).map((t) => t.label),
        chipsLabel: payload.competitive.titles.length > 0 ? 'Titles earned' : undefined,
        watermark: payload.competitive.annual_rank > 0 ? `#${payload.competitive.annual_rank}` : tierCap,
      })
    }

    // Act 5: Reflection & resolution (Mathematical Identity)
    if (payload.archetype) {
      list.push({
        id: 'reflection',
        act: 'reflection',
        kicker: `Your ${payload.year} style`,
        hook: 'How your work came together.',
        heroValue: payload.archetype.title,
        detail: payload.archetype.tagline,
        subDetail: payload.archetype.evidence,
        showAvatar: true,
        chips: (payload.archetype.secondary_strengths ?? []).slice(0, 3),
        chipsLabel: (payload.archetype.secondary_strengths ?? []).length > 0 ? 'Also in your mix' : undefined,
      })
    }

    // Act 6: Optimism about future possibilities (Next Frontier)
    if (payload.frontier) {
      list.push({
        id: 'optimism',
        act: 'optimism',
        kicker: 'Up next',
        hook: 'Your foundation opened a new frontier.',
        heroValue: payload.frontier.domain_label,
        detail: payload.frontier.explanation,
        subDetail:
          payload.frontier.ready_concepts.length > 0
            ? `Ready next: ${payload.frontier.ready_concepts.slice(0, 3).map((c) => c.label).join(' · ')}`
            : undefined,
        chips: payload.frontier.ready_concepts.slice(0, 3).map((c) => c.label),
        chipsLabel: payload.frontier.ready_concepts.length > 0 ? 'Ready next' : undefined,
        watermark: String(payload.year).slice(-2),
      })
    }

    return list
  }, [payload, frameTier])

  const [idx, setIdx] = useState(0)
  const [paused, setPaused] = useState(false)
  const [progress, setProgress] = useState(0)
  const [beatTwo, setBeatTwo] = useState(false)
  const [reducedMotion, setReducedMotion] = useState(false)
  const touchStartX = useRef<number | null>(null)

  useEffect(() => {
    if (typeof window === 'undefined' || typeof window.matchMedia !== 'function') return
    const mq = window.matchMedia('(prefers-reduced-motion: reduce)')
    setReducedMotion(mq.matches)
    const onChange = (e: MediaQueryListEvent) => setReducedMotion(e.matches)
    mq.addEventListener?.('change', onChange)
    return () => mq.removeEventListener?.('change', onChange)
  }, [])

  const active = slides[Math.min(idx, slides.length - 1)] ?? slides[0]
  const look = STORY_LOOKS[active.act]

  useEffect(() => {
    if (active && onActChange) {
      onActChange(active.act)
    }
  }, [active, onActChange])

  // Two-beat reveal: headline lands first, hero stat snaps in cleanly 260ms later
  useEffect(() => {
    if (reducedMotion) {
      setBeatTwo(true)
      return
    }
    setBeatTwo(false)
    const t = setTimeout(() => setBeatTwo(true), 240)
    return () => clearTimeout(t)
  }, [idx, reducedMotion])

  // Auto-advance progress timer (hold calmly on the welcome slide until the user starts)
  useEffect(() => {
    if (paused || active?.isWelcome) {
      setProgress(active?.isWelcome ? 100 : 0)
      return
    }
    setProgress(0)
    const start = Date.now()
    const tick = setInterval(() => {
      const pct = Math.min(100, ((Date.now() - start) / SLIDE_DURATION_MS) * 100)
      setProgress(pct)
      if (pct >= 100) {
        clearInterval(tick)
        if (idx < slides.length - 1) {
          setIdx((i) => Math.min(slides.length - 1, i + 1))
        } else {
          onFinishToCards()
        }
      }
    }, 50)
    return () => clearInterval(tick)
  }, [idx, paused, active?.isWelcome, slides.length, onFinishToCards])

  // Keyboard navigation inside Play Story
  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.target instanceof HTMLInputElement || e.target instanceof HTMLTextAreaElement) return
      if (e.key === 'ArrowRight') {
        if (idx < slides.length - 1) setIdx((i) => i + 1)
        else onFinishToCards()
      } else if (e.key === 'ArrowLeft') {
        setIdx((i) => Math.max(0, i - 1))
      } else if (e.key === ' ') {
        e.preventDefault()
        setPaused((p) => !p)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [idx, slides.length, onFinishToCards])

  if (!active) return null

  const heroIsShort = active.heroValue.length <= 12
  const hasChips = Boolean(active.chips && active.chips.length > 0)

  return (
    <section
      aria-label="Mathua Wrapped story player"
      className="space-y-4 border border-mathua-border bg-mathua-surface px-4 py-5 sm:px-8 sm:py-7"
    >
      {/* Top story progress bar */}
      <div
        className="mx-auto max-w-[520px] grid gap-1.5"
        style={{ gridTemplateColumns: `repeat(${slides.length}, minmax(0, 1fr))` }}
      >
        {slides.map((s, i) => {
          const fill = i < idx ? 100 : i === idx ? progress : 0
          return (
            <button
              key={s.id}
              type="button"
              aria-label={`Story slide ${i + 1}: ${s.kicker}`}
              onClick={() => setIdx(i)}
              className="h-1.5 rounded-full bg-mathua-border overflow-hidden text-left"
            >
              <span
                className="block h-full rounded-full bg-mathua-blue transition-[width] duration-75"
                style={{ width: `${fill}%` }}
              />
            </button>
          )
        })}
      </div>

      {/* Centered story theater with per-act palette and full-width swipe on mobile */}
      <div
        className="flex items-center justify-center gap-3 sm:gap-5"
        onTouchStart={(e) => {
          touchStartX.current = e.touches[0]?.clientX ?? null
        }}
        onTouchEnd={(e) => {
          const startX = touchStartX.current
          touchStartX.current = null
          if (startX === null) return
          const endX = e.changedTouches[0]?.clientX ?? startX
          const dx = endX - startX
          if (Math.abs(dx) >= 44) {
            if (dx < 0) {
              if (idx < slides.length - 1) setIdx((i) => i + 1)
              else onFinishToCards()
            } else {
              setIdx((i) => Math.max(0, i - 1))
            }
          }
        }}
      >
        <button
          type="button"
          onClick={() => setIdx((i) => Math.max(0, i - 1))}
          disabled={idx <= 0}
          aria-label="Previous story slide"
          className="hidden sm:flex h-10 w-10 shrink-0 items-center justify-center rounded-full border border-mathua-border bg-mathua-bg text-mathua-secondary hover:border-mathua-blue hover:text-mathua-primary disabled:opacity-30"
        >
          <ChevronLeft size={18} />
        </button>

        <article
          key={active.id}
          className="relative isolate flex min-h-[540px] w-full max-w-[500px] flex-col overflow-hidden border p-5 shadow-[0_28px_70px_-38px_rgba(13,17,23,0.65)] sm:min-h-[580px] sm:p-8"
          style={{
            background: `radial-gradient(circle at 86% 10%, ${look.glow}, transparent 38%), radial-gradient(circle at 8% 92%, ${look.secondaryGlow}, transparent 42%), ${look.bg}`,
            borderColor: look.rule,
            color: look.ink,
          }}
        >
          <SlideBackdrop act={active.act} look={look} year={payload.year} watermark={active.watermark} />

          <div className="relative flex items-center justify-between gap-3">
            <span className="font-mono text-[10px] font-bold uppercase tracking-[0.2em]" style={{ color: look.ink }}>
              Mathua
            </span>
            <span className="font-mono text-[10px] uppercase tracking-[0.18em]" style={{ color: look.muted }}>
              Wrapped {payload.year}
            </span>
          </div>

          <div className="relative mt-6 flex items-start justify-between gap-3">
            <span
              className="inline-flex items-center border px-2.5 py-1 font-mono text-[10px] font-bold uppercase tracking-[0.16em]"
              style={{ borderColor: look.accent, backgroundColor: look.accent, color: look.accentInk }}
            >
              {active.kicker}
            </span>
            <span className="shrink-0 pt-1 font-mono text-[11px] tabular-nums" style={{ color: look.muted }}>
              {String(idx + 1).padStart(2, '0')} / {String(slides.length).padStart(2, '0')}
            </span>
          </div>

          <div className="relative mt-5">
            <p
              className="max-w-[26ch] text-balance font-serif text-xl leading-snug sm:text-[26px]"
              style={{ color: look.ink }}
            >
              {active.hook}
            </p>
            <div
              className="mt-5 h-px w-full"
              style={{ backgroundColor: look.rule }}
            />
          </div>

          <div
            className={`relative my-5 flex-1 space-y-4 transition-all duration-300 ${
              beatTwo ? 'opacity-100 translate-y-0' : 'opacity-0 translate-y-2'
            }`}
          >
            {active.showAvatar && (
              <div className="flex items-center gap-3">
                <span
                  className="flex h-14 w-14 shrink-0 items-center justify-center rounded-full border p-1"
                  style={{ borderColor: look.rule, backgroundColor: look.panel }}
                >
                  <LeagueAvatar
                    tier={frameTier}
                    weeklyXp={Math.max(1, payload.headline.net_xp)}
                    seed={payload.identity.username || payload.identity.display_name}
                    name={payload.identity.display_name}
                    size={44}
                    url={avatarUrl}
                    preset={avatarPreset ?? undefined}
                  />
                </span>
                <div className="min-w-0">
                  <p className="truncate text-sm font-medium" style={{ color: look.ink }}>
                    {payload.identity.display_name}
                  </p>
                  <p className="font-mono text-[10px] uppercase tracking-wider" style={{ color: look.muted }}>
                    {payload.identity.username ? `@${payload.identity.username}` : 'Mathua learner'}
                    {payload.identity.level ? ` · ${payload.identity.level}` : ''}
                  </p>
                </div>
              </div>
            )}

            <div>
              <p
                className={`font-serif leading-[0.98] tracking-tight ${
                  active.showAvatar ? 'text-[42px] sm:text-[54px]' : heroIsShort ? 'text-[64px] sm:text-[82px]' : 'text-[40px] sm:text-[52px]'
                }`}
                style={{ color: active.showAvatar ? look.ink : look.accent }}
              >
                {active.heroValue}
              </p>
              {active.heroUnit && (
                <p className="mt-2 font-mono text-[11px] font-bold uppercase tracking-[0.18em]" style={{ color: look.sub }}>
                  {active.heroUnit}
                </p>
              )}
            </div>

            {active.bars && active.bars.length > 0 && (
              <div className="space-y-3 pt-1">
                {active.bars.map((b) => (
                  <div key={b.label} className="space-y-1.5">
                    <div className="flex items-baseline justify-between gap-2 text-xs">
                      <span className="font-medium capitalize" style={{ color: look.ink }}>{b.label}</span>
                      <span className="font-mono text-[11px]" style={{ color: look.muted }}>{b.value}</span>
                    </div>
                    <div className="h-2.5 overflow-hidden rounded-full" style={{ backgroundColor: look.panelStrong }}>
                      <div
                        className="h-full rounded-full transition-[width] duration-500"
                        style={{ width: `${b.pct}%`, backgroundColor: look.accent }}
                      />
                    </div>
                  </div>
                ))}
              </div>
            )}

            {hasChips && (
              <div className="space-y-2">
                {active.chipsLabel && (
                  <p className="font-mono text-[10px] uppercase tracking-[0.16em]" style={{ color: look.muted }}>
                    {active.chipsLabel}
                  </p>
                )}
                <div className="flex flex-wrap gap-2">
                  {active.chips!.map((chip) => (
                    <span
                      key={chip}
                      className="inline-flex max-w-full items-center rounded-full border px-3 py-1.5 text-[11px] leading-snug"
                      style={{ borderColor: look.rule, backgroundColor: look.panel, color: look.ink }}
                    >
                      {chip}
                    </span>
                  ))}
                </div>
              </div>
            )}

            <p className="text-[13px] leading-relaxed sm:text-sm" style={{ color: look.sub }}>
              {active.detail}
            </p>
            {active.subDetail && (
              <p className="font-mono text-[11px] leading-relaxed" style={{ color: look.muted }}>
                {active.subDetail}
              </p>
            )}
          </div>

          <div className="relative space-y-3">
            {active.isWelcome && slides.length > 1 && (
              <button
                type="button"
                onClick={() => {
                  onStartAudio?.()
                  setIdx(1)
                }}
                className="inline-flex items-center gap-2 border px-5 py-2.5 font-mono text-xs font-bold uppercase tracking-wider transition-opacity hover:opacity-90"
                style={{ backgroundColor: look.accent, borderColor: look.accent, color: look.accentInk }}
              >
                Start my story →
              </button>
            )}
            {idx === slides.length - 1 && (
              <p className="border-t pt-3 text-xs leading-relaxed" style={{ borderColor: look.rule, color: look.sub }}>
                Help more learners find Mathua. Pick a card and share your {payload.year} on the next screen.
              </p>
            )}
            <div
              className="flex items-center justify-between gap-3 border-t pt-3 font-mono text-[10px] uppercase tracking-[0.14em]"
              style={{ borderColor: look.rule, color: look.muted }}
            >
              <span>mathua.com/wrapped</span>
              <span>λ Mathua {payload.year}</span>
            </div>
          </div>
        </article>

        <button
          type="button"
          onClick={() => {
            if (idx < slides.length - 1) setIdx((i) => i + 1)
            else onFinishToCards()
          }}
          aria-label="Next story slide"
          className="hidden sm:flex h-10 w-10 shrink-0 items-center justify-center rounded-full border border-mathua-border bg-mathua-bg text-mathua-secondary hover:border-mathua-blue hover:text-mathua-primary"
        >
          <ChevronRight size={18} />
        </button>
      </div>

      {/* Player transport bar below the stage */}
      <div className="mx-auto flex max-w-[500px] flex-wrap items-center justify-between gap-2 border-t border-mathua-border pt-3 font-mono text-[11px] text-mathua-muted">
        <div className="flex items-center gap-3">
          <button
            type="button"
            onClick={() => setPaused((p) => !p)}
            className="inline-flex items-center gap-1.5 hover:text-mathua-primary"
          >
            {paused ? <Play size={13} /> : <Pause size={13} />}
            <span>{paused ? 'Resume' : 'Pause'}</span>
          </button>
          <button
            type="button"
            onClick={() => setIdx(0)}
            className="inline-flex items-center gap-1 hover:text-mathua-primary"
          >
            <RotateCcw size={12} />
            <span>Restart</span>
          </button>
          <span className="sm:hidden inline-flex items-center gap-1.5">
            <button
              type="button"
              onClick={() => setIdx((i) => Math.max(0, i - 1))}
              disabled={idx <= 0}
              aria-label="Previous slide"
              className="flex h-7 w-7 items-center justify-center border border-mathua-border disabled:opacity-30"
            >
              <ChevronLeft size={13} />
            </button>
            <button
              type="button"
              onClick={() => {
                if (idx < slides.length - 1) setIdx((i) => i + 1)
                else onFinishToCards()
              }}
              aria-label="Next slide"
              className="flex h-7 w-7 items-center justify-center border border-mathua-border"
            >
              <ChevronRight size={13} />
            </button>
          </span>
        </div>
        <button
          type="button"
          onClick={onFinishToCards}
          className="text-mathua-blue hover:underline"
        >
          {idx >= slides.length - 1 ? 'Explore & share cards →' : 'Skip to cards →'}
        </button>
      </div>
    </section>
  )
}
