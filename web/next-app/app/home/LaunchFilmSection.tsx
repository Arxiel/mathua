'use client'

import Link from 'next/link'
import { useCallback, useEffect, useRef, useState } from 'react'
import { createPortal } from 'react-dom'
import { Close, Play } from '../../components/icons'

const FILM_SRC = '/films/mathua-launch-film.mp4'
const POSTER_SRC = '/films/mathua-launch-film-poster.jpg'

const FOCUS_ON_LIGHT =
  'focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-mathua-blue'
const FOCUS_ON_DARK =
  'focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white'

export default function LaunchFilmSection() {
  const [open, setOpen] = useState(false)
  const videoRef = useRef<HTMLVideoElement | null>(null)
  const triggerRef = useRef<HTMLButtonElement | null>(null)

  const closeFilm = useCallback(() => {
    const video = videoRef.current
    if (video) {
      video.pause()
      video.currentTime = 0
    }
    setOpen(false)
    triggerRef.current?.focus()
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
    <section aria-labelledby="film-heading" className="border-b border-mathua-division py-12 sm:py-16">
      <div className="grid items-center gap-8 lg:grid-cols-[minmax(0,0.85fr)_minmax(0,1.35fr)] lg:gap-12">
        <div>
          <h2 id="film-heading" className="max-w-[16ch] text-balance font-serif text-2xl leading-tight text-mathua-primary sm:text-3xl">
            Learn math by mastery, in 27 seconds.
          </h2>
          <p className="mt-4 max-w-[46ch] text-base leading-relaxed text-mathua-secondary">
            A checked prerequisite graph, mastery measured from evidence and fresh generated problems with spaced
            review. Watch how the engine works, then try a real check below.
          </p>
          <div className="mt-6 flex flex-wrap items-center gap-3">
            <button
              ref={triggerRef}
              type="button"
              onClick={() => setOpen(true)}
              className={`inline-flex min-h-[44px] cursor-pointer items-center justify-center gap-2 bg-mathua-blue px-5 py-2.5 font-mono text-xs text-white transition-colors duration-200 hover:bg-mathua-blue-hover ${FOCUS_ON_LIGHT}`}
            >
              <Play size={14} />
              <span>Watch the film</span>
            </button>
            <a
              href={FILM_SRC}
              download="mathua-launch-film.mp4"
              className={`inline-flex min-h-[44px] items-center justify-center border border-mathua-border bg-mathua-bg px-5 py-2.5 font-mono text-xs text-mathua-primary transition-colors duration-200 hover:border-mathua-blue hover:text-mathua-blue ${FOCUS_ON_LIGHT}`}
            >
              Download MP4
            </a>
          </div>
          <p className="mt-4 text-xs leading-relaxed text-mathua-muted">
            Original score at 108 BPM. 1920 × 1080. Open source.
          </p>
          <p className="mt-2 text-xs leading-relaxed">
            <Link
              href="/wrapped?demo=1"
              className={`text-mathua-primary underline underline-offset-4 transition-colors duration-200 hover:text-mathua-blue ${FOCUS_ON_LIGHT}`}
            >
              Watch Mathua Wrapped 2026
            </Link>
          </p>
        </div>

        <button
          type="button"
          onClick={() => setOpen(true)}
          aria-label="Play the Mathua launch film"
          className={`group relative block w-full cursor-pointer overflow-hidden border border-mathua-border bg-mathua-bg text-left ${FOCUS_ON_LIGHT}`}
        >
          {/* eslint-disable-next-line @next/next/no-img-element */}
          <img
            src={POSTER_SRC}
            alt="Mathua launch film poster: Mathua, learn math by mastery with 3,030 concepts, 25 domains and 9,090 knowledge points."
            width={1920}
            height={1080}
            loading="lazy"
            className="block aspect-video w-full object-cover"
          />
          <span
            aria-hidden="true"
            className="absolute left-1/2 top-1/2 flex h-16 w-16 -translate-x-1/2 -translate-y-1/2 items-center justify-center rounded-full bg-mathua-blue text-white transition-colors duration-200 group-hover:bg-mathua-blue-hover motion-reduce:transition-none"
          >
            <Play size={24} />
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
              <p className="font-mono text-xs text-white/80">
                Mathua launch film
              </p>
              <button
                type="button"
                autoFocus
                onClick={closeFilm}
                aria-label="Close film"
                className={`flex h-11 w-11 cursor-pointer items-center justify-center border border-white/25 text-white/85 transition-colors duration-200 hover:border-white hover:text-white ${FOCUS_ON_DARK}`}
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
              className="max-h-[78vh] w-full border border-white/20 bg-black"
            />
            <div className="mt-3 flex flex-wrap items-center justify-between gap-3">
              <p className="font-mono text-xs leading-relaxed text-white/75">
                27 seconds. 1920 × 1080. Original 108 BPM score.
              </p>
              <div className="flex flex-wrap items-center gap-2">
                <a
                  href={FILM_SRC}
                  download="mathua-launch-film.mp4"
                  className={`inline-flex min-h-[44px] cursor-pointer items-center border border-mathua-blue bg-mathua-blue px-4 py-2 font-mono text-xs text-white transition-colors duration-200 hover:bg-mathua-blue-hover ${FOCUS_ON_DARK}`}
                >
                  Download MP4
                </a>
                <button
                  type="button"
                  onClick={closeFilm}
                  className={`inline-flex min-h-[44px] cursor-pointer items-center border border-white/25 px-4 py-2 font-mono text-xs text-white transition-colors duration-200 hover:border-white ${FOCUS_ON_DARK}`}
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
