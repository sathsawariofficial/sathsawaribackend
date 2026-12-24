import ListingGuide from './listing-guide'
import ShareDialog from './share-dialog'
import { LuQrCode, LuShare2 } from 'react-icons/lu'
import { listingLink, sharedListings } from './service-links'
import { groupAds } from './group-ads'
import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { LuArrowLeft, LuArrowUpRight, LuBusFront, LuMapPin, LuChevronDown, LuClock, LuRefreshCw, LuSearch } from 'react-icons/lu'
import { content } from './content'

const labels = {
  en: {
    serviceShare: 'Share service', adShare: 'Share ad', scan: 'Scan to open on your phone', copy: 'Copy link', copied: 'Link copied', share: 'Share', all: 'All services', gone: 'This listing is no longer available.',
    back: 'Back to Home', refresh: 'Refresh', search: 'Search city, service, route or stop',
    any: 'Any day', days: ['Mon','Tue','Wed','Thu','Fri','Sat','Sun'],
    ads: 'Public ads', services: 'Services', open: 'View ad', stops: 'Stops',
    loading: 'Loading services…', empty: 'There are no public service ads right now.',
    error: 'Couldn’t load services. Please refresh.', none: 'No matching ads.', clear: 'Clear filters',
  },
  ur: {
    serviceShare: 'سروس شیئر کریں', adShare: 'اشتہار شیئر کریں', scan: 'فون پر کھولنے کے لیے اسکین کریں', copy: 'لنک کاپی کریں', copied: 'لنک کاپی ہو گیا', share: 'شیئر کریں', all: 'تمام سروسز', gone: 'یہ اندراج اب دستیاب نہیں ہے۔',
    back: 'ہوم پر واپس', refresh: 'دوبارہ دیکھیں', search: 'شہر، سروس یا اسٹاپ تلاش کریں',
    any: 'کوئی بھی دن', days: ['پیر','منگل','بدھ','جمعرات','جمعہ','ہفتہ','اتوار'],
    ads: 'عوامی اشتہارات', services: 'سروسز', open: 'اشتہار دیکھیں', stops: 'اسٹاپ',
    loading: 'سروسز تلاش ہو رہی ہیں…', empty: 'فی الحال کسی سروس کا اشتہار دستیاب نہیں۔',
    error: 'سروسز لوڈ نہیں ہو سکیں۔ دوبارہ کوشش کریں۔', none: 'کوئی اشتہار نہیں ملا۔', clear: 'فلٹر ہٹائیں',
  },
  'ur-Latn': {
    serviceShare: 'Service share karein', adShare: 'Ad share karein', scan: 'Phone par kholne ke liye scan karein', copy: 'Link copy karein', copied: 'Link copy ho gaya', share: 'Share karein', all: 'Sab services', gone: 'Yeh listing ab dastiyab nahi.',
    back: 'Home par wapas', refresh: 'Dobara dekhein', search: 'Shehar, service ya stop dhoondein',
    any: 'Koi bhi din', days: ['Peer','Mangal','Budh','Jumeraat','Jumma','Hafta','Itwaar'],
    ads: 'Public ads', services: 'Services', open: 'Ad dekhein', stops: 'Stops',
    loading: 'Services load ho rahi hain…', empty: 'Abhi koi service ad dastiyab nahi.',
    error: 'Services load nahi huin. Dobara koshish karein.', none: 'Koi ad nahi mili.', clear: 'Filters hatayein',
  },
}

function clock(time) {
  const match = /^(\d{1,2}):(\d{2})(?::\d{2})?$/.exec(time)
  if (!match) return time
  const hour = Number(match[1])
  return (hour % 12 || 12) + ':' + match[2] + (hour >= 12 ? ' PM' : ' AM')
}

function ServiceGrid({ children }) {
  const grid = useRef(null)
  useLayoutEffect(() => {
    const element = grid.current
    if (!window.ResizeObserver) return
    // Let each column advance independently, including when a stop list expands.
    const rowHeight = 4
    const gap = 16
    function fit(card, height) {
      card.style.gridRowEnd = 'span ' + Math.ceil((height + gap) / rowHeight)
    }
    const observer = new ResizeObserver(entries => {
      for (const entry of entries) fit(entry.target, entry.borderBoxSize[0].blockSize)
    })
    element.style.gridAutoRows = rowHeight + 'px'
    for (const card of element.children) {
      fit(card, card.getBoundingClientRect().height)
      observer.observe(card, {box:'border-box'})
    }
    return () => observer.disconnect()
  }, [children])
  return <div className="service-grid" ref={grid}>{children}</div>
}

function ShareButton({ ad, type, t, onOpen }) {
  const url = listingLink(ad, type)
  if (!url) return null
  const label = type === 'service' ? t.serviceShare : t.adShare
  const title = type === 'service' ? ad.service : ad.title || ad.service
  return <button className="listing-share" aria-haspopup="dialog" aria-label={label + ' · ' + title}
    onClick={() => onOpen({title, url, label})}>
    <LuShare2 />{label}<LuQrCode />
  </button>
}

function Ad({ ad, t, onOpen, expanded }) {
  const hours = [ad.start, ad.end].filter(Boolean).map(clock).join(' – ')
  return <div className="service-ad">
    <div className="ad-title">
      <h3 dir="auto">{ad.title || ad.service}</h3>
      {ad.fare != null && <strong dir="ltr">Rs. {Number(ad.fare).toLocaleString('en-PK')}</strong>}
    </div>
    {ad.description && <p dir="auto">{ad.description}</p>}
    {hours && <div className="ad-line"><LuClock /><bdi>{hours}</bdi></div>}
    {!!ad.days.length && <div className="ad-days">
      {ad.days.map(n => <span key={n}>{t.days[n-1]}</span>)}
    </div>}
    {!!ad.stops.length && <details open={expanded}>
      <summary><LuMapPin />{t.stops} ({ad.stops.length})<LuChevronDown /></summary>
      <ol>{ad.stops.map(({location,time},i) => <li key={i}><bdi>{location}</bdi><bdi>{clock(time)}</bdi></li>)}</ol>
    </details>}
    <div className="ad-actions">
      {ad.link && <a href={ad.link} target="_blank" rel="noopener noreferrer">{t.open}<LuArrowUpRight /></a>}
      <ShareButton type="ad" ad={ad} t={t} onOpen={onOpen} />
    </div>
  </div>
}

export default function Services({ lang, brand, search: locationSearch = "" }) {
  const t = labels[lang]
  const [sharing,setSharing] = useState(null)
  const params = new URLSearchParams(locationSearch)
  const focused = params.has('service') || params.has('ad')
  const [query,setQuery] = useState(() => new URLSearchParams(locationSearch).get('city')?.trim() || '')
  const [day,setDay] = useState(0)
  const [ads,setAds] = useState(null)
  const [revision,refresh] = useState(0)

  useEffect(() => {
    const controller = new AbortController()
    window.scrollTo({top:0,behavior:'instant'})
    setAds(null)
    async function load() {
      const all = []
      for (let page = 1; ; page++) {
        const res = await fetch('../available-services?page=' + page, {signal: controller.signal})
        if (!res.ok) throw new Error('Feed unavailable')
        const result = await res.json()
        all.push(...result.ads)
        if (!result.ads.length || page >= result.pages) break
      }
      if (!controller.signal.aborted) setAds(all)
    }
    load().catch(() => { if (!controller.signal.aborted) setAds(false) })
    return () => controller.abort()
  }, [revision])

  const groups = groupAds(sharedListings(ads || [], params), query, day)
  const status = ads === null ? t.loading : !ads ? t.error : focused && !groups.length ? t.gone : !ads.length ? t.empty : !groups.length ? t.none :
    t.services + ' · ' + groups.length + '　' + t.ads + ' · ' + groups.reduce((n,[,items]) => n + items.length,0)

  return <main className={focused ? 'rides focused-listing' : 'rides'}>
    {sharing && <ShareDialog item={sharing} t={t} closeLabel={content[lang].close} dismiss={() => setSharing(null)} />}
    <div className="ride-wrap">
      <div className="ride-top">{brand}<a href="../"><LuArrowLeft />{t.back}</a></div>
      <div className="ride-heading">
        <h1>{content[lang].findService}</h1>
        <button disabled={ads === null} onClick={() => refresh(n => n+1)}><LuRefreshCw />{t.refresh}</button>
      </div>
      {focused ? <a className="all-rides" href="./"><LuArrowLeft />{t.all}</a> : <div className="ride-filters service-filters">
        <label><LuSearch /><input type="search" aria-label={t.search} placeholder={t.search} value={query} onChange={e => setQuery(e.target.value)} /></label>
        <select aria-label={t.any} value={day} onChange={e => setDay(Number(e.target.value))}>
          <option value="0">{t.any}</option>
          {t.days.map((name,i) => <option key={name} value={i+1}>{name}</option>)}
        </select>
      </div>}
      <div className="ride-status">
        <p role="status">{status}</p>
        {(query || day > 0) && <button onClick={() => {setQuery(''); setDay(0)}}>{t.clear}</button>}
      </div>
      <ServiceGrid>
        {groups.map(([key,items]) => <article className="ride service-result" key={key}>
          <div className="service-heading">
            <LuBusFront aria-hidden="true" />
            <h2 dir="auto">{items[0].service || content[lang].commute.title}</h2>
            <ShareButton type="service" ad={items[0]} t={t} onOpen={setSharing} />
          </div>
          {items.map((ad,i) => <Ad key={ad.id || ad.link || i} ad={ad} t={t} expanded={focused} onOpen={setSharing} />)}
        </article>)}
      </ServiceGrid>
      {!focused && <ListingGuide lang={lang} />}
    </div>
  </main>
}
