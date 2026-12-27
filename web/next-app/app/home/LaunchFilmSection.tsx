'use client'

import Link from 'next/link'
import { useCallback, useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { Close, Play } from '../../components/icons'

const FILM_SRC = '/films/mathua-launch-film.mp4'
const POSTER_SRC = '/films/mathua-launch-film-poster.jpg'

export default function LaunchFilmSection() {
  const [open, setOpen] = useState(false)
  const videoRef = useRef<HTMLVideoElement | null>(null)

  const closeFilm = useCallback(() => {
    const video = videoRef.current
    if (video) {
      video.pause()
      video.currentTime = 0
    }
    setOpen(false)
  }, [])

  useEffect(() => {
    if (!open) return
    const previousOverflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    const onKey = (event: KeyboardEvent) => {
      if (event.key === 'Escape') closeFilm()
    }
    window.addEventListener('keydown', onKey)
    return () => {
      document.body.style.overflow = previousOverflow
      window.removeEventListener('keydown', onKey)
    }
  }, [open, closeFilm])

  return (
    <section data-reveal aria-labelledby="film-heading" className="border-b border-mathua-division py-12 sm:py-16">
      <div className="grid items-center gap-8 lg:grid-cols-[minmax(0,0.9fr)_minmax(0,1.35fr)] lg:gap-12">
        <div>
          <div className="section-label">( 02 · The Mathua film )</div>
          <h2 id="film-heading" className="mt-3 max-w-[16ch] text-balance font-serif text-2xl leading-tight text-mathua-primary sm:text-3xl">
            Learn math by mastery, in 27 seconds.
          </h2>
          <p className="mt-4 max-w-[46ch] text-[15px] leading-relaxed text-mathua-secondary">
            A checked prerequisite graph, mastery measured from evidence and fresh generated problems with spaced
            review. Watch how the engine works, then try a real check below.
          </p>
          <div className="mt-6 flex flex-wrap items-center gap-3">
            <button
              type="button"
              onClick={() => setOpen(true)}
              className="inline-flex min-h-[44px] items-center justify-center gap-2 bg-mathua-blue px-5 py-2.5 font-mono text-xs text-white transition-colors hover:bg-mathua-blue-hover focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mathua-blue"
            >
              <Play size={14} />
              <span>Watch the film</span>
            </button>
            <a
              href={FILM_SRC}
              download="mathua-launch-film.mp4"
              className="inline-flex min-h-[44px] items-center justify-center border border-mathua-border bg-mathua-bg px-5 py-2.5 font-mono text-xs text-mathua-primary transition-colors hover:border-mathua-blue hover:text-mathua-blue"
            >
              Download MP4
            </a>
          </div>
          <div className="mt-4 flex flex-wrap items-center gap-x-4 gap-y-2 font-mono text-[11px] text-mathua-muted">
            <span>Original score · 108 BPM · 1920 × 1080 · Open source</span>
            <Link href="/wrapped?demo=1" className="text-mathua-blue hover:underline">
              Watch Mathua Wrapped 2026 →
            </Link>
          </div>
        </div>

        <button
          type="button"
          onClick={() => setOpen(true)}
          aria-label="Play the Mathua launch film"
          className="group relative block w-full overflow-hidden border border-mathua-border bg-mathua-bg text-left shadow-[0_24px_60px_-30px_rgba(13,17,23,0.45)] focus:outline-none focus-visible:ring-2 focus-visible:ring-mathua-blue"
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={POSTER_SRC}
            alt="Mathua launch film poster: Mathua, learn math by mastery with 3,030 concepts, 25 domains and 9,090 knowledge points."
            width={1920}
            height={1080}
            loading="lazy"
            className="block aspect-video w-full object-cover transition-transform duration-500 ease-out group-hover:scale-[1.02] motion-reduce:transition-none motion-reduce:group-hover:scale-100"
          />
          <span
            aria-hidden="true"
            className="absolute inset-0 bg-gradient-to-t from-black/25 via-transparent to-transparent transition-opacity duration-300 group-hover:opacity-80"
          />
          <span
            aria-hidden="true"
            className="absolute left-1/2 top-1/2 flex h-16 w-16 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full bg-mathua-blue text-white shadow-xl transition-transform duration-300 group-hover:scale-105"
          >
            <Play size={24} />
          </span>
          <span className="absolute bottom-3 left-3 border border-white/25 bg-black/55 px-2.5 py-1 font-mono text-[10px] uppercase tracking-[0.16em] text-white backdrop-blur-sm">
            Film · 27 seconds
          </span>
        </button>
      </div>

      {open && typeof document !== 'undefined' && createPortal((
        <div
          role="dialog"
          aria-modal="true"
          aria-label="Mathua launch film"
          className="fixed inset-0 z-[80] flex items-center justify-center bg-black/90 p-3 sm:p-6"
          onClick={(event) => {
            if (event.target === event.currentTarget) closeFilm()
          }}
        >
          <div className="flex w-full max-w-[1040px] flex-col">
            <div className="flex items-center justify-between gap-3 pb-3">
              <p className="font-mono text-[11px] uppercase tracking-[0.16em] text-white/70">
                Mathua · Launch film
              </p>
              <button
                type="button"
                onClick={closeFilm}
                aria-label="Close film"
                className="flex h-9 w-9 items-center justify-center border border-white/20 text-white/80 hover:border-white hover:text-white"
              >
                <Close size={16} />
              </button>
            </div>
            <video
              ref={videoRef}
              src={FILM_SRC}
              poster={POSTER_SRC}
              controls
              autoPlay
              playsInline
              preload="metadata"
              className="max-h-[78vh] w-full border border-white/15 bg-black"
            />
            <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
              <p className="font-mono text-[10px] leading-relaxed text-white/55">
                Mathua launch film · 1920 × 1080 · 27 seconds · Original 108 BPM score
              </p>
              <div className="flex flex-wrap items-center gap-2">
                <a
                  href={FILM_SRC}
                  download="mathua-launch-film.mp4"
                  className="inline-flex items-center border border-mathua-blue bg-mathua-blue px-4 py-2 font-mono text-xs text-white hover:bg-mathua-blue-hover"
                >
                  Download MP4
                </a>
                <button
                  type="button"
                  onClick={closeFilm}
                  className="inline-flex items-center border border-white/25 px-4 py-2 font-mono text-xs text-white hover:border-white"
                >
                  Close
                </button>
              </div>
            </div>
          </div>
        </div>
      ), document.body)}
    </section>
  )
}
