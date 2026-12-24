import Reserve from './reserve'
import AppOnly, { appPages } from './app-only'
import Contact from './contact'
import Services from './services.jsx'
import Rides from './rides.jsx'
import carpoolArt from './assets/findride.svg'
import { useEffect, useRef, useState } from 'react'
import { QRCodeSVG } from 'qrcode.react'
import {
  FaApple, FaFacebook, FaInstagram, FaLinkedinIn, FaWhatsapp, FaXTwitter, FaYoutube,
} from 'react-icons/fa6'
import {
  LuArrowRight, LuMoon, LuSun, LuChevronDown, LuDownload, LuGlobe, LuMapPin, LuMail, LuMenu, LuPhone, LuPlus, LuX,
} from 'react-icons/lu'
import { appLink, content, languages } from './content'
import Features, { PhonePreview } from './features'
import logo from './assets/sathsawari.png'
import landscape from './assets/islamabad.webp'
import '@fontsource-variable/plus-jakarta-sans'
import '@fontsource-variable/noto-nastaliq-urdu'
import './styles.css'

const stores = [
  ['Google Play', 'Get it on', 'https://play.google.com/store/apps/details?id=com.sawari.sathsawari'],
  ['App Store', 'Download on the', 'https://apps.apple.com/pk/app/sath-sawari/id6763230394'],
]

const socials = [
  [FaFacebook, 'Facebook', 'https://www.facebook.com/profile.php?id=61587014528042'],
  [FaInstagram, 'Instagram', 'https://www.instagram.com/sathsawari.official'],
  [FaXTwitter, 'X', 'https://x.com/Sathsawari'],
  [FaLinkedinIn, 'LinkedIn', 'https://www.linkedin.com/company/sathsawari'],
  [FaWhatsapp, 'WhatsApp', 'https://whatsapp.com/channel/0029Va8vGhR89incuJRuyR3K'],
  [FaYoutube, 'YouTube', 'https://www.youtube.com/@Sathsawari'],
]

function Brand({ onClick, home }) {
  return (
    <a href={home || "#home"} className="brand" dir="ltr" onClick={onClick}>
      <img width="44" height="44" src={logo} alt="" />
      <span className="wordmark" lang="en">
        SathSawari
        <small>connecting Drivers &amp; Passengers</small>
      </span>
    </a>
  )
}

function ThemeToggle({ t }) {
  const [theme, setTheme] = useState(() => (typeof document === 'undefined' ? null : document.documentElement.dataset.theme) || 'light')
  const dark = theme === 'dark'
  function toggle() {
    const next = dark ? 'light' : 'dark'
    document.documentElement.dataset.theme = next
    setTheme(next)
    try {
      localStorage.setItem('sathsawari-theme', next)
    } catch {
      // The current page still changes without remembering the preference.
    }
  }
  return (
    <button className="theme-toggle" onClick={toggle} aria-label={t.themes[dark ? 0 : 1]} title={t.themes[dark ? 0 : 1]}>
      {dark ? <LuSun aria-hidden="true" /> : <LuMoon aria-hidden="true" />}
    </button>
  )
}

function Header({ lang, setLang, openDownload, t }) {
  const [expanded, setExpanded] = useState(false)
  const [current, setCurrent] = useState('home')
  const menuButton = useRef(null)
  const nav = useRef(null)

  useEffect(() => {
    if (expanded) nav.current.querySelector('a').focus({ preventScroll: true })
  }, [expanded])

  useEffect(() => {
    const sections = Object.keys(t.nav).map(id => document.getElementById(id))
    function trackSection() {
      const atEnd = window.scrollY + window.innerHeight >= document.documentElement.scrollHeight - 2
      const visible = sections.filter(section => section.getBoundingClientRect().top <= 125)
      setCurrent(atEnd ? 'contact' : visible.at(-1)?.id || 'home')
    }
    trackSection()
    window.addEventListener('scroll', trackSection)
    window.addEventListener('resize', trackSection)
    return () => {
      window.removeEventListener('scroll', trackSection)
      window.removeEventListener('resize', trackSection)
    }
  }, [t])

  function closeMenu() {
    setExpanded(false)
  }

  return (
    <header
      onBlur={event => { if (!event.currentTarget.contains(event.relatedTarget)) closeMenu() }}
      onKeyDown={event => {
        if (expanded && event.key === 'Escape') {
          closeMenu()
          menuButton.current.focus()
        }
      }}
    >
      <div className="wrap toolbar">
        <Brand onClick={closeMenu} />
        <nav ref={nav} id="navigation" className={expanded ? 'expanded' : ''} aria-label={t.menu}>
          {Object.entries(t.nav).map(([id, label]) => (
            <a key={id} href={'#' + id} onClick={closeMenu} aria-current={current === id ? 'location' : undefined}>
              {label}
            </a>
          ))}
          <button className="menu-download" onClick={() => { closeMenu(); openDownload() }} aria-haspopup="dialog">
            <LuDownload aria-hidden="true" /> {t.download}
          </button>
        </nav>
        <div className="actions">
          <label className="language">
            <LuGlobe aria-hidden="true" />
            <span aria-hidden="true">{{ en: 'EN', ur: 'اردو', 'ur-Latn': 'Roman' }[lang]}</span>
            <LuChevronDown aria-hidden="true" />
            <select aria-label={t.language} value={lang} onChange={event => {
              closeMenu()
              setLang(event.target.value)
            }}>
              {Object.entries(languages).map(([code, name]) => (
                <option key={code} lang={code} value={code}>{name}</option>
              ))}
            </select>
          </label>
          <ThemeToggle t={t} />
          <button className="primary" onClick={() => { closeMenu(); openDownload() }} aria-haspopup="dialog">
            <LuDownload aria-hidden="true" /> {t.download}
          </button>
          <button ref={menuButton} className="menu" aria-label={expanded ? t.close : t.menu}
            aria-expanded={expanded} aria-controls="navigation" onClick={() => setExpanded(!expanded)}>
            {expanded ? <LuX /> : <LuMenu />}
          </button>
        </div>
      </div>
    </header>
  )
}

function PlayMark() {
  return (
    <svg aria-hidden="true" viewBox="0 0 32 36">
      <path fill="#00d3ff" d="M1 1.2 18 18 1 34.8Q0 34 0 32V4Q0 2 1 1.2Z" />
      <path fill="#00e387" d="M1 1.2Q2.6-.3 5 1L24 11.8 18 18Z" />
      <path fill="#ff4259" d="M1 34.8 18 18 24 24.2 5 35Q2.6 36.3 1 34.8Z" />
      <path fill="#ffce00" d="M18 18 24 11.8 30 15.2Q34 18 30 20.8L24 24.2Z" />
    </svg>
  )
}

function StoreLinks() {
  return (
    <div className="stores" dir="ltr" lang="en">
      {stores.map(([name, label, url]) => (
        <a key={name} href={url} target="_blank" rel="noopener noreferrer">
          <span className="store">
            {name === 'App Store' ? <FaApple aria-hidden="true" /> : <PlayMark />}
            <span><small>{label}</small>{name}</span>
          </span>
        </a>
      ))}
    </div>
  )
}

function Hero({ t }) {
  return (
    <section id="home" className="hero">
      <div className="wrap">
        <div className="intro" id="about">
          <div className="country">
            <svg aria-hidden="true" viewBox="0 0 30 20">
              <path fill="white" d="M0 0h30v20H0z" />
              <path fill="#075638" d="M7.5 0H30v20H7.5z" />
              <circle fill="white" cx="18.75" cy="10" r="6" />
              <circle fill="#075638" cx="20.4" cy="8.55" r="5.5" />
              <path fill="white" d="m21.6 4.4.4 2 2-.2-1.7 1.1.8 1.9-1.6-1.3-1.6 1.2.8-1.9L19 6.1l2 .2z" />
            </svg>
            {t.country}
          </div>
          <h1>{t.title[0]} <span>{t.title[1]}</span></h1>
          <p>{t.intro}</p>
          <div className="find-links">
            <a className="find-ride" href="./rides/">{t.services[0].title} <LuArrowRight /></a>
            <a className="find-ride find-service" href="./services/">{t.findService} <LuArrowRight /></a>
          </div>
          <StoreLinks />
        </div>
      </div>
      <svg className="landscape" viewBox="0 0 1536 1024" preserveAspectRatio="xMidYMax slice" aria-hidden="true">
        <image id="car-scene" href={landscape} width="1536" height="1024" />
        {/* The Urdu layout mirrors the scene. Flip only the lettering back along the plate's tilt. */}
        <clipPath id="plate-face">
          <path d="M466 789 L612 795 V841 L466 834Z" />
        </clipPath>
        <g className="plate-correction" clipPath="url(#plate-face)">
          <use href="#car-scene" transform="translate(539 815) skewY(5) scale(-1 1) translate(-539 -815)" />
        </g>
      </svg>
    </section>
  )
}

function HowItWorks({ t, showGuide }) {
  return (
    <section className="wrap how" id="how">
      <h2>{t.how}</h2>
      <div className="services">
        {[
          { id: 'carpooling', info: t.carpool, image: carpoolArt, guides: [0, 2] },
          { id: 'pick-drop', info: t.commute, image: 'family', guides: [1] },
        ].map(({ id, info, image, guides }) => (
          <article className="service" id={id} key={id}>
            <h3>{info.title}</h3>
            <p>{info.description}</p>
            <div className="guides">
              {id === 'carpooling' && <a className="find-ride" href="./rides/">{t.services[0].title} <LuArrowRight /></a>}
              {id === 'pick-drop' && <a className="find-ride" href="./services/">{t.findService} <LuArrowRight /></a>}
              {guides.map(index => (
                <button key={index} onClick={() => showGuide(t.services[index])} aria-haspopup="dialog">
                  {index !== 2 ? t.steps : t.services[index].title} <LuArrowRight aria-hidden="true" />
                </button>
              ))}
            </div>
            {id === 'pick-drop'
              ? <><PhonePreview screen={image} alt={info.alt} t={t} /><small className="preview-note">{t.sample}</small></>
              : <img loading="lazy" src={image} alt="" />}
          </article>
        ))}
      </div>
    </section>
  )
}

function AppDialog({ t, guide, dismiss }) {
  const ref = useRef(null)
  useEffect(() => { ref.current.showModal() }, [])

  return (
    <dialog ref={ref} aria-labelledby="dialog-title" onClose={dismiss}
      onClick={event => { if (event.target === ref.current) ref.current.close() }}>
      <div className="dialog-body">
        <button className="close" aria-label={t.close} onClick={() => ref.current.close()}><LuX /></button>
        {guide ? (
          <>
            <h2 id="dialog-title">{guide.title}</h2>
            <ol>{guide.steps.map(step => <li key={step}>{step}</li>)}</ol>
          </>
        ) : (
          <>
            <img width="60" height="60" src={logo} alt="" />
            <h2 id="dialog-title">{t.install}</h2>
            <p>{t.scan}</p>
          </>
        )}
        {guide ? <StoreLinks /> : (
          <a className="app-download" href={appLink}>
            <QRCodeSVG value={appLink} size={224} level="M" marginSize={4} aria-hidden="true" />
            <span className="find-ride"><LuDownload aria-hidden="true" />{t.download}</span>
          </a>
        )}
      </div>
    </dialog>
  )
}

function Footer({ t, lang }) {
  const policyLang = lang === 'ur' ? 'ur' : 'en'
  return (
    <footer>
      <div className="wrap">
        <div className="footer-main">
          <div>
            <Brand />
            <p>{t.about}</p>
            <div className="socials">
              {socials.map(([Icon, site, url]) => (
                <a key={site} href={url} target="_blank" rel="noopener noreferrer" aria-label={site}><Icon /></a>
              ))}
            </div>
          </div>
          <div className="contact">
            <h2>{t.contact}</h2>
            <a href="mailto:sathsawariofficial@gmail.com"><LuMail />sathsawariofficial@gmail.com</a>
            <a href="tel:+923065086634"><LuPhone /><bdi>+92 306 5086634</bdi></a>
          </div>
          <div>
            <h2>{t.download}</h2>
            <StoreLinks />
          </div>
        </div>
        <div className="legal">
          <span dir="ltr">© {new Date().getFullYear()} SathSawari (Pvt) Limited</span>
          <a href={'https://sathsawari.com/privacy-policy?lang=' + policyLang}>{t.privacy}</a>
          <a href={'https://sathsawari.com/terms?lang=' + policyLang}>{t.terms}</a>
        </div>
      </div>
    </footer>
  )
}

export default function SathSawariWebsite({ route, search = "", hash = "" }) {
  const [lang, setLang] = useState(() => {
    try {
      if (typeof window === 'undefined') return 'en'
      const saved = localStorage.getItem('sathsawari-language')
      if (Object.hasOwn(languages, saved)) return saved
    } catch {
      // Storage can be disabled in embedded or private browsers.
    }
    return 'en'
  })
  const [dialog, setDialog] = useState(null)
  const t = content[lang]


  useEffect(() => {
    document.documentElement.lang = lang
    document.documentElement.dir = lang === 'ur' ? 'rtl' : 'ltr'
    try {
      localStorage.setItem('sathsawari-language', lang)
    } catch {
      // The current page still works without remembering the preference.
    }
  }, [lang])

  const query = new URLSearchParams(search)
  const expired = query.get('page') === 'expired'
  if (!route && (expired || query.get('page') === 'reserve' || hash === '#reserve')) {
    const key = ['key','shareKey','rideId','ride_id','id','ride','shareId'].map(name => query.get(name)).find(Boolean)
    return <Reserve rideKey={key} expired={expired} lang={lang} brand={<Brand home="./" />} />
  }
  if (!route && appPages.includes(query.get('page'))) {
    return <AppOnly referral={query.get('referral')} lang={lang} brand={<Brand home="./" />} />
  }
  if (route === 'services') return <Services lang={lang} brand={<Brand home="../" />} search={search} />
  if (route === 'rides') return <Rides lang={lang} brand={<Brand home="../" />} search={search} />

  return (
    <>
      <Header lang={lang} setLang={setLang} t={t} openDownload={() => setDialog({})} />
      <main>
        <Hero t={t} />
        <HowItWorks t={t} showGuide={guide => setDialog({ guide })} />
        <section className="wrap city-search" aria-labelledby="city-heading">
          <div>
            <h2 id="city-heading">{t.cityHeading}</h2>
            <p>{t.coverage}</p>
          </div>
          <form action="./rides/" method="get">
            <label><LuMapPin aria-hidden="true" /><input type="search" name="city" aria-label={t.place} placeholder={t.place} maxLength={100} /></label>
            <button className="find-ride">{t.services[0].title}</button>
            <button className="find-ride" formAction="./services/">{t.findService}</button>
          </form>
        </section>
        <Features t={t} />
        <section className="faq wrap" id="faq">
          <h2>{t.questions}</h2>
          {t.faqs.map(([question, answer]) => (
            <details key={question} name="faq">
              <summary>{question}<LuPlus aria-hidden="true" /></summary>
              <p>{answer}</p>
            </details>
          ))}
        </section>
        <Contact lang={lang} title={t.contact} />
      </main>
      <Footer t={t} lang={lang} />
      {dialog && <AppDialog guide={dialog.guide} t={t} dismiss={() => setDialog(null)} />}
    </>
  )
}
