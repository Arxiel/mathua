'use client'

import { Suspense, useEffect, useMemo, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { useSearchParams } from 'next/navigation'
import Link from 'next/link'
import AppShell from '../../../components/app-shell'
import Footer from '../../../components/Footer'
import LeagueAvatar from '../../../components/LeagueAvatar'
import Loading from '../../../components/Loading'
import ConsistencyCalendar from '../../../components/wrapped/ConsistencyCalendar'
import { domainColor, domainLabel } from '../../../lib/graphDomains'
import { useTheme } from '../../../hooks/useTheme'
import { getPublicWrappedShare, type WrappedPublicShare } from '../../../lib/wrappedApi'
import { Play, Close } from '../../../components/icons'
import {
  CARD_THEME_OPTIONS,
  availableCardLayouts,
  cardInputFromPublicShare,
  collectAchievementsList,
  downloadWrappedCardPng,
  resolveAvatarFrameTier,
  type CardArtTheme,
  type CardFormat,
  type CardLayout,
  type CardVisualMode,
} from '../../../lib/wrappedCardCanvas'

function WrappedShareContent() {
  const searchParams = useSearchParams()
  const token = searchParams.get('token') || ''
  const { theme } = useTheme()

  const [share, setShare] = useState<WrappedPublicShare | null>(null)
  const [error, setError] = useState('')
  const [loading, setLoading] = useState(true)
  const [exporting, setExporting] = useState(false)
  const [layout, setLayout] = useState<CardLayout>('year')
  const [cardTheme, setCardTheme] = useState<CardArtTheme>(theme === 'light' ? 'chalk' : 'carbon')
  const [visualMode, setVisualMode] = useState<CardVisualMode>('skyline')
  const [filmOpen, setFilmOpen] = useState(false)
  const filmVideoRef = useRef<HTMLVideoElement | null>(null)
  const film = share?.video
  const filmReady = Boolean(film && film.status === 'ready' && film.can_play && film.film_url && film.poster_url)
  const filmPending = film?.status === 'queued' || film?.status === 'rendering'

  useEffect(() => {
    if (!token) {
      setError('Missing Wrapped share token.')
      setLoading(false)
      return
    }
    let active = true
    getPublicWrappedShare(token)
      .then((res) => {
        if (!active) return
        if (!res) setError('This Wrapped share link is invalid or has been revoked.')
        else setShare(res)
      })
      .catch((e) => {
        if (active) setError(e instanceof Error ? e.message : 'Failed to load shared Wrapped card.')
      })
      .finally(() => {
        if (active) setLoading(false)
      })
    return () => {
      active = false
    }
  }, [token])

  useEffect(() => {
    if (!token || !share || (film?.status !== 'queued' && film?.status !== 'rendering')) return
    let active = true
    const timer = window.setTimeout(() => {
      getPublicWrappedShare(token)
        .then((res) => {
          if (active && res) setShare(res)
        })
        .catch(() => {})
    }, 8000)
    return () => {
      active = false
      window.clearTimeout(timer)
    }
  }, [token, share, film?.status])

  const closeFilm = () => {
    const video = filmVideoRef.current
    if (video) {
      video.pause()
      video.currentTime = 0
    }
    setFilmOpen(false)
  }

  useEffect(() => {
    if (!filmOpen) return
    const previous = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        const video = filmVideoRef.current
        if (video) {
          video.pause()
          video.currentTime = 0
        }
        setFilmOpen(false)
      }
    }
    window.addEventListener('keydown', onKey)
    return () => {
      document.body.style.overflow = previous
      window.removeEventListener('keydown', onKey)
    }
  }, [filmOpen])

  const cardInput = useMemo(() => (share ? cardInputFromPublicShare(share) : null), [share])
  const layouts = useMemo(() => (cardInput ? availableCardLayouts(cardInput) : []), [cardInput])

  useEffect(() => {
    if (layouts.length > 0 && !layouts.some((l) => l.id === layout)) {
      setLayout(layouts[0].id)
    }
  }, [layouts, layout])

  const exportCard = async (format: CardFormat) => {
    if (!cardInput) return
    setExporting(true)
    try {
      await downloadWrappedCardPng(cardInput, { format, theme: cardTheme, layout, visualMode })
    } finally {
      setExporting(false)
    }
  }

  const achievements = collectAchievementsList(share?.achievements)

  return (
    <AppShell>
      <div className="mx-auto w-full max-w-[840px] px-4 sm:px-6 py-8 sm:py-12 pb-[calc(112px+env(safe-area-inset-bottom))] lg:pb-12">
        {loading ? (
          <div className="py-12 text-center">
            <Loading label="LOADING WRAPPED SHARE" />
          </div>
        ) : error || !share ? (
          <div className="border border-mathua-border bg-mathua-surface p-8 text-center space-y-3">
            <p className="text-sm text-mathua-muted">{error || 'Share link unavailable.'}</p>
            <Link href="/" className="inline-block font-mono text-xs text-mathua-blue hover:underline">
              ← Back home
            </Link>
          </div>
        ) : (
          <div className="space-y-6">
            <header className="border border-mathua-border bg-mathua-surface p-6 sm:p-8">
              <div className="flex items-center gap-4">
                <LeagueAvatar
                  tier={resolveAvatarFrameTier(share.league_tier || share.competitive?.peak_league_tier, share.level)}
                  weeklyXp={Math.max(1, share.headline?.net_xp ?? 1)}
                  seed={share.display_name}
                  name={share.display_name}
                  size={60}
                  url={cardInput?.avatarUrl}
                  preset={cardInput?.avatarPreset ?? undefined}
                />
                <div>
                  <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-mathua-blue">
                    λ Mathua Wrapped · {share.year} · Shared Summary
                  </p>
                  <h1 className="mt-1.5 font-serif text-3xl text-mathua-primary">{share.display_name}</h1>
                  {share.personal_headline && (
                    <p className="mt-1 text-sm text-mathua-secondary">{share.personal_headline}</p>
                  )}
                  <p className="mt-1 font-mono text-xs text-mathua-muted">
                    {share.level} · UTC {share.window_start.slice(0, 10)} to {share.window_end.slice(0, 10)}
                  </p>
                </div>
              </div>

              {share.study_rhythm && (
                <p className="mt-4 border-t border-mathua-border pt-3 font-mono text-xs text-mathua-secondary">
                  {share.study_rhythm.chronotype} · {share.study_rhythm.chronotype_detail}
                </p>
              )}

              {share.archetype && (
                <div className="mt-5 border border-mathua-blue bg-mathua-blue-faint p-4">
                  <p className="font-mono text-[10px] uppercase tracking-wider text-mathua-blue">Learner Identity</p>
                  <p className="mt-1 font-serif text-xl text-mathua-primary">{share.archetype.title}</p>
                  <p className="mt-1 text-xs text-mathua-secondary">{share.archetype.tagline}</p>
                  {share.archetype.secondary_strengths && share.archetype.secondary_strengths.length > 0 && (
                    <p className="mt-2 font-mono text-[11px] text-mathua-green">
                      Secondary strengths: {share.archetype.secondary_strengths.join(' · ')}
                    </p>
                  )}
                </div>
              )}
            </header>

            {filmReady && film && (
              <section aria-label={`Mathua Wrapped ${share.year} shared film`} className="border border-mathua-border bg-mathua-surface px-4 py-5 sm:px-7 sm:py-6">
                <div className="flex flex-col items-center gap-5 sm:flex-row sm:items-center sm:gap-7">
                  <button
                    type="button"
                    onClick={() => setFilmOpen(true)}
                    aria-label={`Play Mathua Wrapped ${share.year} film for ${share.display_name}`}
                    className="group relative block w-full max-w-[220px] shrink-0 cursor-pointer overflow-hidden border border-mathua-border bg-mathua-bg focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mathua-blue"
                  >
                    <img src={film.poster_url} alt={`Mathua Wrapped ${share.year} film poster for ${share.display_name}`} width={1080} height={1920} loading="lazy" className="block w-full" />
                    <span className="absolute inset-0 flex items-center justify-center bg-black/0 transition-colors duration-200 group-hover:bg-black/10 motion-reduce:transition-none">
                      <span className="flex h-14 w-14 items-center justify-center rounded-full bg-mathua-blue text-white transition-colors duration-200 group-hover:bg-mathua-blue-hover motion-reduce:transition-none">
                        <Play size={20} />
                      </span>
                    </span>
                  </button>
                  <div className="w-full max-w-[420px] text-center sm:text-left">
                    <h2 className="font-serif text-2xl text-mathua-primary sm:text-3xl">Your {share.year} Wrapped film, in 36 seconds</h2>
                    <p className="mt-2 text-sm leading-relaxed text-mathua-secondary">Shared recap set to the 108 BPM Mathua score.</p>
                    <div className="mt-4 flex flex-wrap items-center justify-center gap-2.5 sm:justify-start">
                      <button
                        type="button"
                        onClick={() => setFilmOpen(true)}
                        className="inline-flex min-h-[44px] cursor-pointer items-center gap-1.5 border border-mathua-blue bg-mathua-blue px-3.5 py-2 font-mono text-xs text-white transition-colors duration-200 hover:bg-mathua-blue-hover focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mathua-blue"
                      >
                        <Play size={13} />
                        Watch film
                      </button>
                      <a
                        href={film.download_url || film.film_url}
                        download={`mathua-wrapped-${share.year}.mp4`}
                        className="inline-flex min-h-[44px] items-center border border-mathua-border bg-mathua-surface px-3.5 py-2 font-mono text-xs text-mathua-primary transition-colors duration-200 hover:border-mathua-blue hover:text-mathua-blue focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mathua-blue"
                      >
                        Download MP4
                      </a>
                    </div>
                  </div>
                </div>
              </section>
            )}

            {filmPending && (
              <p className="border border-mathua-border bg-mathua-surface px-4 py-3 text-xs text-mathua-secondary">
                Your shared film is being prepared. The summary below is ready now.
              </p>
            )}

            {share.headline && (
              <section className="grid grid-cols-2 sm:grid-cols-4 gap-3">
                <div className="border border-mathua-border bg-mathua-surface p-4">
                  <p className="font-mono text-[10px] uppercase text-mathua-muted">Net XP</p>
                  <p className="mt-1 font-serif text-2xl text-mathua-primary">{share.headline.net_xp.toLocaleString()}</p>
                </div>
                <div className="border border-mathua-border bg-mathua-surface p-4">
                  <p className="font-mono text-[10px] uppercase text-mathua-muted">Mastered</p>
                  <p className="mt-1 font-serif text-2xl text-mathua-primary">{share.headline.concepts_mastered.toLocaleString()}</p>
                </div>
                <div className="border border-mathua-border bg-mathua-surface p-4">
                  <p className="font-mono text-[10px] uppercase text-mathua-muted">Best Streak</p>
                  <p className="mt-1 font-serif text-2xl text-mathua-primary">{share.headline.longest_streak_days}d</p>
                </div>
                <div className="border border-mathua-border bg-mathua-surface p-4">
                  <p className="font-mono text-[10px] uppercase text-mathua-muted">Accuracy</p>
                  <p className="mt-1 font-serif text-2xl text-mathua-primary">{share.headline.accuracy_pct}%</p>
                </div>
              </section>
            )}

            {share.activity_heatmap && share.activity_heatmap.length > 0 && (
              <ConsistencyCalendar
                year={share.year}
                heatmap={share.activity_heatmap}
                theme={theme === 'light' ? 'light' : 'dark'}
                activeDays={share.headline?.active_days ?? share.activity_heatmap.length}
                consistencyPct={share.headline?.consistency_pct}
                longestStreakDays={share.headline?.longest_streak_days ?? 0}
                longestStreakStart={share.headline?.longest_streak_start}
                longestStreakEnd={share.headline?.longest_streak_end}
              />
            )}

            {share.transformation && share.transformation.available && (share.transformation.metrics?.length ?? 0) > 0 && (
              <section className="border border-mathua-border bg-mathua-surface p-6 space-y-3">
                <h2 className="font-mono text-xs uppercase tracking-wider text-mathua-blue">
                  Learning Transformation ({share.transformation.baseline_label} → {share.transformation.end_label})
                </h2>
                <div className="grid sm:grid-cols-2 gap-3">
                  {share.transformation.metrics?.map((m) => {
                    const fmt = (v: number) => (m.unit === 'pct' ? `${v.toFixed(1)}%` : String(Math.round(v)))
                    return (
                      <div key={m.key} className="border border-mathua-border bg-mathua-bg p-3.5 flex items-baseline justify-between gap-2">
                        <div>
                          <p className="font-mono text-[10px] uppercase text-mathua-muted">{m.label}</p>
                          <p className="mt-1 font-serif text-lg text-mathua-primary">
                            {fmt(m.start_val)} → {fmt(m.end_val)}
                          </p>
                        </div>
                        <span className="font-mono text-xs text-mathua-green">
                          {m.delta >= 0 ? '+' : ''}{fmt(m.delta)}
                        </span>
                      </div>
                    )
                  })}
                </div>
              </section>
            )}

            {achievements.length > 0 && (
              <section className="border border-mathua-border bg-mathua-surface p-6 space-y-3">
                <h2 className="font-mono text-xs uppercase tracking-wider text-mathua-blue">Greatest Achievements</h2>
                <div className="grid sm:grid-cols-2 gap-3">
                  {achievements.slice(0, 6).map((item) => (
                    <div key={item.key} className="border border-mathua-border bg-mathua-bg p-3.5">
                      <p className="font-mono text-[10px] uppercase text-mathua-muted">{item.title}</p>
                      <p className="mt-1 font-serif text-lg text-mathua-primary">{item.value}</p>
                      <p className="mt-0.5 text-xs text-mathua-secondary">{item.detail}</p>
                    </div>
                  ))}
                </div>
              </section>
            )}

            {share.domains && share.domains.breakdown.length > 0 && (
              <section className="border border-mathua-border bg-mathua-surface p-6 space-y-3">
                <h2 className="font-mono text-xs uppercase tracking-wider text-mathua-blue">Top Domains</h2>
                {share.domains.breakdown.map((d) => {
                  const maxA = Math.max(1, share.domains?.breakdown[0]?.attempts ?? 1)
                  const pct = Math.max(8, Math.round((d.attempts / maxA) * 100))
                  return (
                    <div key={d.domain} className="space-y-1">
                      <div className="flex justify-between text-xs">
                        <span className="text-mathua-primary">{domainLabel(d.domain)}</span>
                        <span className="font-mono text-mathua-muted">{d.mastered_in_year} mastered</span>
                      </div>
                      <div className="h-2 bg-mathua-surface-elevated">
                        <div
                          className="h-2"
                          style={{ width: `${pct}%`, backgroundColor: domainColor(d.domain, theme === 'light' ? 'light' : 'dark') }}
                        />
                      </div>
                    </div>
                  )
                })}
              </section>
            )}

            {share.frontier && (
              <section className="border border-mathua-green bg-mathua-surface p-6 space-y-2">
                <h2 className="font-mono text-xs uppercase tracking-wider text-mathua-green">Next Frontier</h2>
                <p className="font-serif text-2xl text-mathua-primary">{share.frontier.domain_label}</p>
                <p className="text-sm text-mathua-secondary">{share.frontier.explanation}</p>
              </section>
            )}

            {share.competitive && !share.competitive.hidden_by_privacy && (share.competitive.annual_rank > 0 || share.competitive.peak_league_tier || share.competitive.titles.length > 0) && (
              <section className="border border-mathua-border bg-mathua-surface p-6 space-y-3">
                <h2 className="font-mono text-xs uppercase tracking-wider text-mathua-blue">Competitive Legacy</h2>
                <p className="font-serif text-lg text-mathua-primary">
                  {[
                    share.competitive.annual_rank > 0
                      ? share.competitive.top_percentile > 0 && share.competitive.top_percentile <= 50
                        ? `#${share.competitive.annual_rank} · Top ${share.competitive.top_percentile}% of learners`
                        : `Ranked #${share.competitive.annual_rank}`
                      : null,
                    share.competitive.peak_league_tier ? `Peak ${share.competitive.peak_league_tier.toUpperCase()} League` : null,
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </p>
                {share.competitive.titles.length > 0 && (
                  <div className="flex flex-wrap gap-2">
                    {share.competitive.titles.map((t) => (
                      <span key={`${t.title_key}-${t.period_key}`} className="border border-mathua-blue bg-mathua-blue-faint px-2 py-0.5 font-mono text-xs text-mathua-blue">
                        {t.label} · {t.period_key}{t.shared_tie ? ' (shared #1)' : ''}
                      </span>
                    ))}
                  </div>
                )}
              </section>
            )}

            <div className="space-y-3 border-t border-mathua-border pt-4">
              {layouts.length > 1 && (
                <div className="flex flex-wrap gap-1.5">
                  {layouts.map((opt) => (
                    <button
                      key={opt.id}
                      type="button"
                      onClick={() => setLayout(opt.id)}
                      aria-label={`${opt.shortLabel} (${opt.label})`}
                      className={`border px-2.5 py-1 font-mono text-[11px] ${
                        layout === opt.id
                          ? 'border-mathua-blue bg-mathua-blue-faint text-mathua-blue'
                          : 'border-mathua-border text-mathua-secondary hover:border-mathua-blue'
                      }`}
                    >
                      {opt.shortLabel}
                    </button>
                  ))}
                </div>
              )}
              <div className="flex flex-wrap gap-1.5">
                {CARD_THEME_OPTIONS.map((t) => (
                  <button
                    key={t.id}
                    type="button"
                    onClick={() => setCardTheme(t.id)}
                    className={`border px-2.5 py-1 font-mono text-[11px] ${
                      cardTheme === t.id
                        ? 'border-mathua-blue bg-mathua-blue-faint text-mathua-blue'
                        : 'border-mathua-border text-mathua-secondary hover:border-mathua-blue'
                    }`}
                  >
                    {t.label}
                  </button>
                ))}
              </div>
              {(layout === 'year' || layout === 'studio') && share.activity_heatmap && share.activity_heatmap.length > 0 && (
                <div className="flex flex-wrap gap-1.5">
                  {(['skyline', 'calendar'] as CardVisualMode[]).map((mode) => (
                    <button
                      key={mode}
                      type="button"
                      onClick={() => setVisualMode(mode)}
                      className={`border px-2.5 py-1 font-mono text-[11px] ${
                        visualMode === mode
                          ? 'border-mathua-blue bg-mathua-blue-faint text-mathua-blue'
                          : 'border-mathua-border text-mathua-secondary hover:border-mathua-blue'
                      }`}
                    >
                      {mode === 'skyline' ? 'Landscape: 3D Skyline' : 'Landscape: Yearly Calendar'}
                    </button>
                  ))}
                </div>
              )}
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div className="flex flex-wrap gap-2">
                  <button
                    type="button"
                    disabled={exporting}
                    onClick={() => void exportCard('landscape')}
                    className="border border-mathua-blue px-3.5 py-2 font-mono text-xs text-mathua-blue hover:bg-mathua-blue-faint disabled:opacity-50"
                  >
                    Download 1200×630 PNG
                  </button>
                  <button
                    type="button"
                    disabled={exporting}
                    onClick={() => void exportCard('carousel')}
                    className="border border-mathua-border px-3.5 py-2 font-mono text-xs text-mathua-secondary hover:border-mathua-blue hover:text-mathua-blue disabled:opacity-50"
                  >
                    Download 1080×1350 PNG (4:5)
                  </button>
                  <button
                    type="button"
                    disabled={exporting}
                    onClick={() => void exportCard('story')}
                    className="border border-mathua-border px-3.5 py-2 font-mono text-xs text-mathua-secondary hover:border-mathua-blue hover:text-mathua-blue disabled:opacity-50"
                  >
                    Download story PNG (1080×1920)
                  </button>
                </div>
                <Link href="/wrapped" className="font-mono text-xs text-mathua-blue hover:underline">
                  View your own Wrapped →
                </Link>
              </div>
            </div>

            <section className="border border-mathua-blue bg-mathua-blue-faint p-5 flex flex-wrap items-center justify-between gap-4">
              <div>
                <p className="font-serif text-lg text-mathua-primary">
                  Master mathematics from first principles on Mathua.
                </p>
                <p className="mt-1 text-xs text-mathua-secondary">
                  Adaptive practice, spaced repetition and Reasoning Lab proofs. Free to start, no account needed.
                </p>
              </div>
              <div className="flex flex-wrap gap-2">
                <Link
                  href="/diagnose"
                  className="border border-mathua-blue bg-mathua-blue px-4 py-2 font-mono text-xs text-white hover:bg-mathua-blue-hover"
                >
                  Start learning free →
                </Link>
                <Link
                  href={`/wrapped?demo=1&year=${share.year}`}
                  className="border border-mathua-border bg-mathua-surface px-3.5 py-2 font-mono text-xs text-mathua-primary hover:border-mathua-blue"
                >
                  Preview Wrapped
                </Link>
              </div>
            </section>
          </div>
        )}
      </div>
      <Footer />
      {filmOpen && filmReady && film && typeof document !== 'undefined' && createPortal((
        <div
          role="dialog"
          aria-modal="true"
          aria-label={`Mathua Wrapped ${share.year} shared film`}
          className="fixed inset-0 z-[60] flex items-center justify-center bg-black/90 p-3 sm:p-6"
          onClick={closeFilm}
        >
          <div className="flex w-fit max-w-full flex-col sm:max-w-[440px]" onClick={(event) => event.stopPropagation()}>
            <div className="mb-2.5 flex items-center justify-between gap-3 text-white">
              <p className="font-serif text-lg text-white">
                Mathua Wrapped {share.year} film
              </p>
              <button
                type="button"
                onClick={closeFilm}
                aria-label="Close film"
                className="flex h-11 w-11 shrink-0 cursor-pointer items-center justify-center border border-white/20 text-white/80 transition-colors duration-200 hover:border-white/60 hover:text-white focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
              >
                <Close size={16} />
              </button>
            </div>
            <video
              ref={filmVideoRef}
              src={film.film_url}
              poster={film.poster_url}
              controls
              autoPlay
              playsInline
              preload="metadata"
              className="max-h-[72vh] w-auto max-w-full border border-white/15 bg-black"
            />
            <div className="mt-3 flex flex-wrap items-stretch gap-2.5">
              <a
                href={film.download_url || film.film_url}
                download={`mathua-wrapped-${share.year}.mp4`}
                className="inline-flex min-h-[44px] items-center border border-mathua-blue bg-mathua-blue px-3.5 py-2 font-mono text-xs text-white transition-colors duration-200 hover:bg-mathua-blue-hover focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
              >
                Download MP4
              </a>
              <button
                type="button"
                onClick={closeFilm}
                className="inline-flex min-h-[44px] cursor-pointer items-center border border-white/25 px-3.5 py-2 font-mono text-xs text-white/80 transition-colors duration-200 hover:border-white/60 hover:text-white focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white"
              >
                Close
              </button>
            </div>
            <p className="mt-2.5 text-xs leading-relaxed text-white/75">
              Shared film. 1080 × 1920. Privacy-scoped to the sections shared on this page.
            </p>
          </div>
        </div>
      ), document.body)}
    </AppShell>
  )
}

export default function WrappedSharePage() {
  return (
    <Suspense
      fallback={
        <AppShell>
          <div className="py-16 text-center">
            <Loading label="LOADING WRAPPED SHARE" />
          </div>
        </AppShell>
      }
    >
      <WrappedShareContent />
    </Suspense>
  )
}
