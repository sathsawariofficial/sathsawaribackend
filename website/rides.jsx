import ListingGuide from './listing-guide'
import ShareDialog from './share-dialog'
import { content } from './content'
import { useEffect, useState } from 'react'
import { LuQrCode, LuRefreshCw, LuSearch, LuUsers, LuArrowLeft, LuChevronDown, LuShare2, LuArrowUpRight, LuCalendarDays } from 'react-icons/lu'

const labels = {
  en: ['Available Rides','Back to Home','Refresh Rides','Loading rides…','Couldn’t load rides. Please refresh.','No rides available right now.','Rides on this page','Route Details','Pickup','Drop-off','Pickup Points / Route','Vehicle','Registration No','Available Seats','Fare Per Seat','Route','Driver','View Ride','Share this Ride','Copied!','Previous','Next'],
  ur: ['دستیاب رائیڈز','ہوم پر واپس','دوبارہ دیکھیں','رائیڈز تلاش ہو رہی ہیں…','رائیڈز لوڈ نہیں ہو سکیں۔ دوبارہ کوشش کریں۔','فی الحال کوئی رائیڈ دستیاب نہیں۔','اس صفحے پر رائیڈز','روٹ کی تفصیل','روانگی','منزل','پک اپ پوائنٹس اور روٹ','گاڑی','رجسٹریشن نمبر','دستیاب سیٹیں','فی سیٹ کرایہ','روٹ','ڈرائیور','رائیڈ دیکھیں','رائیڈ شیئر کریں','کاپی ہو گیا','پچھلا','اگلا'],
  'ur-Latn': ['Dastiyab rides','Home par wapas','Dobara dekhein','Rides mil rahi hain…','Rides load nahi huin. Dobara koshish karein.','Abhi koi ride dastiyab nahi.','Is safhay par rides','Route ki tafseel','Pickup','Drop-off','Pickup points aur route','Gaari','Registration number','Khaali seats','Fi seat kiraya','Route','Driver','Ride dekhein','Ride share karein','Copy ho gaya','Pichla','Agla'],
}

const feedErrors = {
  en: { missing: 'The ride feed is missing on this website.', access: 'The ride service denied this website access.', unavailable: 'The ride service is unavailable. Please try again.' },
  ur: { missing: 'اس ویب سائٹ پر رائیڈز کی فہرست دستیاب نہیں۔', access: 'رائیڈ سروس نے ویب سائٹ کو رسائی نہیں دی۔', unavailable: 'رائیڈ سروس دستیاب نہیں۔ دوبارہ کوشش کریں۔' },
  'ur-Latn': { missing: 'Is website par rides ki feed maujood nahi.', access: 'Ride service ne website ko access nahi diya.', unavailable: 'Ride service dastiyab nahi. Dobara koshish karein.' },
}

async function loadRides(page, signal) {
  const response = await fetch('../available-rides?page=' + page, { signal, cache: 'no-store' })
  if (response.status === 404 || response.headers.get('content-type')?.includes('text/html')) return 'missing'
  const result = await response.json()
  if (response.ok && Array.isArray(result?.rides)) return result
  if (result?.error === 'configuration') return 'missing'
  return result?.error === 'access' ? 'access' : 'unavailable'
}

const filters = {
  en: ['Search city, pickup or destination', 'Any seats', 'Sort by', 'Earliest departure', 'Lowest fare', 'Most seats', 'Clear filters', 'No rides match these filters.'],
  ur: ['شہر، روانگی یا منزل تلاش کریں', 'تمام سیٹیں', 'ترتیب', 'پہلے روانگی', 'کم کرایہ', 'زیادہ سیٹیں', 'فلٹر ہٹائیں', 'ان شرائط پر کوئی رائیڈ نہیں ملی۔'],
  'ur-Latn': ['Shehar, pickup ya manzil dhoondein', 'Sab seats', 'Tarteeb', 'Pehle rawangi', 'Kam kiraya', 'Zyada seats', 'Filters hatayein', 'In filters par koi ride nahi mili.'],
}

export function time(value, lang, part) {
  if (!value) return ''
  const date = new Date(value.replace(' ', 'T') + (/^\d{4}-\d\d-\d\d[ T]\d\d:\d\d(:\d\d)?$/.test(value) ? '+05:00' : ''))
  return isNaN(date) ? value : date.toLocaleString(lang === 'ur' ? 'ur-PK' : 'en-GB', {
    timeZone: 'Asia/Karachi',
    ...(part !== 'clock' && {weekday:'short', day:'numeric', month:'short'}),
    ...(part !== 'day' && {hour:'numeric', minute:'2-digit', hour12:true}),
  })
}

function reserveLink(link) {
  const key = new URL(link).pathname.split('/')[2]
  return '../?page=reserve&key=' + encodeURIComponent(decodeURIComponent(key))
}

const qrLabels = {
  en: { label:'Ride QR code', scan:'Scan to open this ride in SathSawari.', copy:'Copy link', copied:'Link copied', share:'Share' },
  ur: { label:'رائیڈ کا کیو آر کوڈ', scan:'ساتھ سواری میں یہ رائیڈ کھولنے کے لیے اسکین کریں۔', copy:'لنک کاپی کریں', copied:'لنک کاپی ہو گیا', share:'شیئر کریں' },
  'ur-Latn': { label:'Ride ka QR code', scan:'SathSawari mein yeh ride kholne ke liye scan karein.', copy:'Link copy karein', copied:'Link copy ho gaya', share:'Share karein' },
}

function Ride({ ride: r, lang, showQR }) {
  const [, , , , , , , details, pickup, drop, points, vehicle, plate, seats, fare, route, driver, view, share, copied] = labels[lang]
  const [feedback, setFeedback] = useState('')
  const stops = r.stops.length ? r.stops : [r.start, r.end].filter(Boolean)
  const price = r.fare == null ? '—' : 'Rs. ' + r.fare
  const departure = time(r.departure, lang)
  async function send() {
    const text = [r.start + ' → ' + r.end, departure, fare + ' ' + price, r.link].filter(Boolean).join('\n')
    try {
      if (navigator.share) return await navigator.share({ text })
      await navigator.clipboard.writeText(text)
      setFeedback(copied)
      setTimeout(() => setFeedback(''), 2200)
    } catch (error) {
      if (error.name !== 'AbortError') window.prompt(share, text)
    }
  }
  return <article className="ride">
    <div className="ride-meta">
      <span><LuCalendarDays />{time(r.departure,lang,'day')}</span>
      <span className="capacity"><LuUsers />{r.seats ?? '—'} {seats}</span>
    </div>
    <div className="journey">
      <div>
        {[[pickup,r.start,r.departure],[drop,r.end,r.arrival]].map(([label,place,date]) =>
          <div key={label} className="waypoint">
            <small>{label} · {time(date,lang,date === r.arrival && date?.slice(0,10) !== r.departure?.slice(0,10) ? undefined : 'clock')}</small>
            <h2 dir="auto">{place || '—'}</h2>
          </div>)}
      </div>
      <div className="price"><strong dir="ltr">{price}</strong><small>{fare}</small></div>
    </div>
    <details>
      <summary>{details}<LuChevronDown /></summary>
      <b>{points}</b>
      <ol>{stops.map((stop,i) => <li key={i}>{stop}</li>)}</ol>
      <dl>{[[route,r.route],[vehicle,r.vehicle],[plate,r.plate]].map(([label,value]) =>
        <div key={label}><dt>{label}</dt><dd>{value || '—'}</dd></div>)}</dl>
    </details>
    <div className="ride-bottom">
      <div className="driver"><span>{r.driver?.[0]}</span><div><b>{r.driver || driver}</b><small>{r.vehicle}</small></div></div>
      <div className="ride-actions">
        {r.link && <button className="ride-qr" aria-haspopup="dialog" title={qrLabels[lang].label}
          aria-label={qrLabels[lang].label + ' · ' + r.start + ' → ' + r.end}
          onClick={() => showQR({title: r.start + ' → ' + r.end, url: r.link, label: qrLabels[lang].label})}>
          <LuQrCode aria-hidden="true" /> QR
        </button>}
        <button onClick={send} aria-label={feedback || share} title={share}><LuShare2 />{feedback}</button>
        {r.link && <a href={reserveLink(r.link)}>{view}<LuArrowUpRight /></a>}
      </div>
    </div>
  </article>
}

export default function Rides({ lang, brand, search: locationSearch = "" }) {
  const [title,back,refresh,loading,error,empty,count] = labels[lang]
  const [prev,next] = labels[lang].slice(-2)
  const [qr,setQR] = useState(null)
  const [page,setPage] = useState(1)
  const [revision,reload] = useState(0)
  const [data,setData] = useState(null)
  useEffect(() => {
    const controller = new AbortController()
    window.scrollTo({top:0,behavior:'instant'})
    setData(null)
    loadRides(page, controller.signal)
      .then(result => { if (!controller.signal.aborted) setData(result) })
      .catch(() => { if (!controller.signal.aborted) setData('unavailable') })
    return () => controller.abort()
  }, [page,revision])
  const [query, setQuery] = useState(() => new URLSearchParams(locationSearch).get('city')?.trim() || '')
  const [minimum, setMinimum] = useState(0)
  const [sort, setSort] = useState('departure')
  const [search, any, order, earliest, cheapest, most, clear, none] = filters[lang]
  const term = query.trim().toLowerCase()
  const results = (data?.rides || []).filter(r =>
    (!minimum || r.seats >= minimum) &&
    [r.start, r.end, r.route, ...r.stops].join(' ').toLowerCase().includes(term)
  ).sort((a,b) => {
    if (sort === 'fare') return (a.fare ?? Infinity) - (b.fare ?? Infinity)
    if (sort === 'seats') return b.seats - a.seats
    return (a.departure || 'Z').localeCompare(b.departure || 'Z')
  })
  return <main className="rides">
    {qr && <ShareDialog item={qr} t={qrLabels[lang]} closeLabel={content[lang].close} dismiss={() => setQR(null)} />}
    <div className="ride-wrap">
      <div className="ride-top">{brand}<a href="../"><LuArrowLeft />{back}</a></div>
      <div className="ride-heading">
        <h1>{title}</h1>
        <button disabled={data === null} onClick={() => reload(n => n+1)}><LuRefreshCw/> {refresh}</button>
      </div>
      <div className="ride-filters">
        <label><LuSearch /><input type="search" aria-label={search} placeholder={search} value={query} onChange={e => setQuery(e.target.value)} /></label>
        <select aria-label={labels[lang][13]} value={minimum} onChange={e => setMinimum(Number(e.target.value))}>
          <option value="0">{any}</option>
          {[1,2,3,4,5,6].map(n => <option key={n} value={n}>{n}+ {labels[lang][13]}</option>)}
        </select>
        <select aria-label={order} value={sort} onChange={e => setSort(e.target.value)}>
          <option value="departure">{earliest}</option>
          <option value="fare">{cheapest}</option>
          <option value="seats">{most}</option>
        </select>
      </div>
      <div className="ride-status">
        <p role="status">{data === null ? loading : typeof data === 'string' ? feedErrors[lang][data] || error : !data.rides.length ? empty : !results.length ? none : count + ' · ' + results.length}</p>
        {(query || minimum > 0) && <button onClick={() => {setQuery(''); setMinimum(0)}}>{clear}</button>}
      </div>
      <div className="ride-grid">
        {results.map((ride,i) => <Ride key={ride.link || i} ride={ride} lang={lang} showQR={setQR}/>)}
      </div>
      {data?.pages > 1 && <div className="ride-pages">
        <button disabled={page <= 1} onClick={() => setPage(page-1)}>{prev}</button>
        <span>{page} / {data.pages}</span>
        <button disabled={page >= data.pages} onClick={() => setPage(page+1)}>{next}</button>
      </div>}
      <ListingGuide lang={lang} rides />
    </div>
  </main>
}
