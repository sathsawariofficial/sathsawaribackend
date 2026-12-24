import { useRef, useState, useSyncExternalStore } from 'react'
import {
  LuZoomIn, LuZoomOut, LuX, LuSearch, LuCar, LuQrCode, LuCalendarClock, LuChartNoAxesColumn, LuChevronDown,
  LuMapPinned, LuMessageCircleMore, LuUsers, LuChevronLeft, LuChevronRight,
} from 'react-icons/lu'

const icons = {
  search: LuSearch,
  offer: LuCar,
  ticket: LuQrCode,
  tracking: LuMapPinned,
  chat: LuMessageCircleMore,
  polls: LuChartNoAxesColumn,
  family: LuUsers,
  repeat: LuCalendarClock,
}

const groups = {
  carpool: ['search', 'offer', 'ticket', 'chat', 'repeat'],
  commute: ['tracking', 'family', 'polls'],
}

// The first screens in each set follow the order of that group's features.
const screens = {
  carpool: ['carpool-find', 'carpool-offer', 'carpool-ticket', 'carpool-chat', 'carpool-repeat', 'carpool-bookings'],
  commute: ['trip', 'family', 'poll', 'owner', 'riders', 'find'],
}

const files = import.meta.glob('./assets/previews/*.svg', { eager: true, import: 'default' })

function watchTheme(changed) {
  const observer = new MutationObserver(changed)
  observer.observe(document.documentElement, { attributeFilter: ['data-theme'] })
  return () => observer.disconnect()
}

// Each screen has a light and a dark image. Follow the theme of the page.
function useScreen() {
  const dark = useSyncExternalStore(watchTheme, () => document.documentElement.dataset.theme === 'dark', () => false)
  return name => files['./assets/previews/' + name + (dark ? '-dark' : '') + '.svg']
}

export function PhonePreview({ screen, alt, t }) {
  const file = useScreen()
  const dialog = useRef(null)
  const [zoomed, setZoomed] = useState(false)
  const photo = (
    <span className="phone-frame">
      <img loading="lazy" src={file(screen)} width="1170" height="2532" alt={alt} />
    </span>
  )
  return (
    <>
      <button className="phone-open" aria-haspopup="dialog" aria-label={t.zoom[0] + ' · ' + alt}
        onClick={() => dialog.current.showModal()}>
        {photo}<LuZoomIn aria-hidden="true" />
      </button>
      <dialog className="phone-view" ref={dialog} aria-label={alt} onClose={() => setZoomed(false)}>
        <div className="phone-controls">
          <b>{alt}</b>
          <button aria-label={t.zoom[zoomed ? 1 : 0]} onClick={() => setZoomed(!zoomed)}>
            {zoomed ? <LuZoomOut /> : <LuZoomIn />}
          </button>
          <button aria-label={t.close} onClick={() => dialog.current.close()}><LuX /></button>
        </div>
        <div className="phone-scroll" key={String(zoomed)} tabIndex={0}>
          <div className={zoomed ? 'magnified' : ''}>{photo}</div>
        </div>
      </dialog>
    </>
  )
}

function Gallery({ t, group, selected, select }) {
  const images = screens[group]
  const file = useScreen()
  const labels = group === 'carpool' ? t.carpoolScreens : t.screens
  const touch = useRef(null)
  const step = by => select((selected + by + images.length) % images.length)
  // In right-to-left languages "next" is towards the left.
  const forward = () => document.documentElement.dir === 'rtl' ? -1 : 1
  // The zoomed view inside the carousel scrolls on its own, so leave it alone.
  const zooming = event => event.target.closest('dialog')

  return (
    <div className="app-gallery">
      <figure aria-live="polite">
        <div className="carousel"
          onKeyDown={event => {
            const by = { ArrowLeft: -1, ArrowRight: 1 }[event.key]
            if (!by || zooming(event)) return
            event.preventDefault()
            step(by * forward())
          }}
          onTouchStart={event => {
            touch.current = !zooming(event) && event.touches.length === 1 ? event.touches[0] : null
          }}
          onTouchEnd={event => {
            if (!touch.current) return
            const x = event.changedTouches[0].clientX - touch.current.clientX
            const y = event.changedTouches[0].clientY - touch.current.clientY
            touch.current = null
            if (Math.abs(x) > 40 && Math.abs(x) > Math.abs(y)) step((x < 0 ? 1 : -1) * forward())
          }}>
          <button className="carousel-arrow" aria-label={t.slides[0]} onClick={() => step(-1)}><LuChevronLeft aria-hidden="true" /></button>
          <div className="carousel-slide">
            <PhonePreview screen={images[selected]} alt={labels[selected]} t={t} />
          </div>
          <button className="carousel-arrow" aria-label={t.slides[1]} onClick={() => step(1)}><LuChevronRight aria-hidden="true" /></button>
        </div>
        <figcaption>{labels[selected]} · <bdi>{selected + 1} / {images.length}</bdi><small className="preview-note">{t.sample}</small></figcaption>
      </figure>
      <div className="screen-picker" role="group" aria-label={t[group].title}>
        {images.map((src, index) => (
          <button key={src} aria-label={labels[index]} aria-pressed={selected === index} onClick={() => select(index)}>
            <img src={file(src)} alt="" width="1170" height="2532" />
          </button>
        ))}
      </div>
    </div>
  )
}

export default function Features({ t }) {
  const [selected, select] = useState(0)
  const [group, setGroup] = useState('carpool')
  const [active, setActive] = useState(groups.carpool[0])

  return (
    <section id="features">
      <div className="wrap feature-layout">
        <div className="feature-list">
          <h2>{t.features}</h2>
          <div className="feature-switch" role="group" aria-label={t.features}>
            {Object.keys(groups).map(key => (
              <button key={key} aria-pressed={key === group} onClick={() => {
                if (key === group) return
                select(0)
                setGroup(key)
                setActive(groups[key][0])
              }}>{t[key].title}</button>
            ))}
          </div>
          {groups[group].map(id => {
            const [title, description] = t.tools[id]
            const Icon = icons[id]
            return (
              <div className="feature" key={id}>
                <h3>
                  <button aria-expanded={active === id} aria-controls={id} onClick={() => {
                    if (active !== id) select(groups[group].indexOf(id))
                    setActive(active === id ? null : id)
                  }}>
                    <Icon aria-hidden="true" />{title}<LuChevronDown aria-hidden="true" />
                  </button>
                </h3>
                <p hidden={active !== id} id={id}>{description}</p>
              </div>
            )
          })}
        </div>
        <div className="preview">
          <Gallery t={t} group={group} selected={selected} select={select} />
        </div>
      </div>
    </section>
  )
}
