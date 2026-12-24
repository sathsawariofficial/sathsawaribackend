import { appLink } from './content'
import { useEffect, useState } from 'react'
import { LuArrowLeft, LuCalendarDays, LuSmartphone, LuRoute, LuTag, LuCar, LuPhone, LuShare2, LuTicket, LuUsers, LuClock3 } from 'react-icons/lu'
import { time } from './rides.jsx'

const translations = {
  en: {
    app:'Open in the SathSawari app', benefit:'Faster booking and live ride updates', open:'Open',
    phone:'Driver phone', plate:'Vehicle number',
    all:'Available Rides', eyebrow:'Shared ride', title:'Reserve your seat', accent:'with the driver',
    help:'Call the driver to agree on a pickup point and get a booking code. Enter the code in SathSawari to confirm your seat.',
    fare:'Fare per seat', seats:'Available seats', start:'Pickup', end:'Estimated arrival', route:'Route',
    call:'Call driver', driver:'Driver', share:'Share ride', copied:'Link copied', copy:'Copy ride link',
    loading:'Loading ride details…', expired:'This ride has ended or is no longer available.',
    missing:'This ride link is invalid or incomplete.', failed:'We couldn’t load this ride.', retry:'Try again',
    full:'This ride is full.', noPhone:'Driver contact unavailable.',
  },
  ur: {
    app:'ساتھ سواری ایپ میں کھولیں', benefit:'فوری بکنگ اور سفر کی تازہ معلومات', open:'کھولیں',
    phone:'ڈرائیور کا فون نمبر', plate:'گاڑی کا نمبر',
    all:'دستیاب رائیڈز', eyebrow:'شیئر کی گئی رائیڈ', title:'ڈرائیور سے رابطہ کریں', accent:'اور سیٹ بک کریں',
    help:'ڈرائیور سے فون پر پک اپ کی جگہ طے کریں اور بکنگ کوڈ لیں۔ سیٹ پکی کرنے کے لیے ساتھ سواری ایپ میں کوڈ درج کریں۔',
    fare:'فی سیٹ کرایہ', seats:'دستیاب سیٹیں', start:'روانگی', end:'متوقع آمد', route:'راستہ',
    call:'ڈرائیور کو کال کریں', driver:'ڈرائیور', share:'رائیڈ شیئر کریں', copied:'لنک کاپی ہو گیا', copy:'لنک کاپی کریں',
    loading:'رائیڈ کی تفصیل لوڈ ہو رہی ہے…', expired:'یہ رائیڈ ختم ہو چکی ہے یا اب دستیاب نہیں۔',
    missing:'رائیڈ کا لنک غلط یا نامکمل ہے۔', failed:'رائیڈ کی تفصیل نہیں مل سکی۔', retry:'دوبارہ کوشش کریں',
    full:'تمام سیٹیں بک ہو چکی ہیں۔', noPhone:'ڈرائیور کا نمبر دستیاب نہیں۔',
  },
  'ur-Latn': {
    app:'SathSawari app mein kholein', benefit:'Jaldi booking aur live ride updates', open:'Kholein',
    phone:'Driver ka number', plate:'Gaari ka number',
    all:'Dastiyab rides', eyebrow:'Shared ride', title:'Driver se raabta karein', accent:'aur seat book karein',
    help:'Driver ko call kar ke pickup ki jagah tay karein aur booking code lein. Seat pakki karne ke liye SathSawari app mein code daalein.',
    fare:'Fi seat kiraya', seats:'Khaali seats', start:'Rawangi', end:'Mutawaqqa amad', route:'Raasta',
    call:'Driver ko call karein', driver:'Driver', share:'Ride share karein', copied:'Link copy ho gaya', copy:'Link copy karein',
    loading:'Ride ki tafseel aa rahi hai…', expired:'Yeh ride khatam ho gayi hai ya ab dastiyab nahi.',
    missing:'Ride ka link ghalat ya adhoora hai.', failed:'Ride load nahi hui.', retry:'Dobara koshish karein',
    full:'Sab seats book ho gayi hain.', noPhone:'Driver ka number dastiyab nahi.',
  },
}

const expiredView = {
  en: {
    badge:'SathSawari ride update', title:['Ride ','Expired',' or Ended'],
    text:'This ride is no longer available for booking or contact.',
    more:'Find more rides on SathSawari', moreText:'Open the SathSawari app to search for available rides on your route.',
    download:'Download SathSawari', home:'Go to Home', stores:'Opens Google Play on Android and the App Store on iPhone.',
  },
  ur: {
    badge:'ساتھ سواری رائیڈ اپڈیٹ', title:['رائیڈ کی ','مدت ختم',' یا سفر مکمل'],
    text:'یہ رائیڈ اب بکنگ یا رابطے کے لیے دستیاب نہیں۔',
    more:'ساتھ سواری پر مزید رائیڈز تلاش کریں', moreText:'اپنے راستے کی دستیاب رائیڈز دیکھنے کے لیے ساتھ سواری ایپ کھولیں۔',
    download:'ساتھ سواری ڈاؤن لوڈ کریں', home:'ہوم پیج پر جائیں', stores:'اینڈرائیڈ پر Google Play اور آئی فون پر App Store کھلتا ہے۔',
  },
  'ur-Latn': {
    badge:'SathSawari ride update', title:['Ride ','Expire',' ya khatam ho gayi'],
    text:'Yeh ride ab booking ya raabtay ke liye dastiyab nahi.',
    more:'SathSawari par aur rides dhoondein', moreText:'Apne raastay ki dastiyab rides dekhne ke liye SathSawari app kholein.',
    download:'SathSawari download karein', home:'Home par jayein', stores:'Android par Google Play aur iPhone par App Store khulta hai.',
  },
}

function Expired({ lang }) {
  const t = expiredView[lang]
  return <div className="ride-expired" role="status">
    <span className="expired-icon" aria-hidden="true"><LuClock3 /></span>
    <span className="expired-badge">{t.badge}</span>
    <h1>{t.title[0]}<span>{t.title[1]}</span>{t.title[2]}</h1>
    <p>{t.text}</p>
    <div className="expired-more"><h2>{t.more}</h2><p>{t.moreText}</p></div>
    <div className="expired-actions">
      <a className="find-ride" href={appLink}>{t.download}</a>
      <a className="find-ride find-service" href="./">{t.home}</a>
    </div>
    <small>{t.stores}</small>
  </div>
}

export default function Reserve({ rideKey, lang, brand, expired }) {
  const t = translations[lang]
  const [ride, setRide] = useState(null)
  const [status, setStatus] = useState(expired ? 'expired' : 'loading')
  const [attempt, retry] = useState(0)
  const [copied, setCopied] = useState(false)

  useEffect(() => {
    document.title = t.eyebrow + ' | SathSawari'
  }, [t])

  useEffect(() => {
    if (expired) return setStatus('expired')
    if (!rideKey) return setStatus('missing')
    const controller = new AbortController()
    async function load() {
      setStatus('loading')
      const response = await fetch('./shared-ride?key=' + encodeURIComponent(rideKey), {
        signal: controller.signal, cache: 'no-store',
      })
      if (controller.signal.aborted) return
      if (response.status === 410) return location.replace('./?page=expired')
      if ([400,404].includes(response.status)) return setStatus('missing')
      if (!response.ok) return setStatus('failed')
      const details = await response.json()
      if (controller.signal.aborted) return
      if (!details?.start || !details.end) return setStatus('failed')
      setRide(details)
      setStatus('ready')
    }
    load().catch(() => { if (!controller.signal.aborted) setStatus('failed') })
    return () => controller.abort()
  }, [rideKey, attempt, expired])

  async function share() {
    const url = 'https://sathsawari.com/?page=reserve&ride_id=' + encodeURIComponent(rideKey)
    try {
      if (navigator.share) return await navigator.share({ title: 'SathSawari', url })
      await navigator.clipboard.writeText(url)
      setCopied(true)
      setTimeout(() => setCopied(false), 2200)
    } catch (error) {
      if (error.name !== 'AbortError') window.prompt(t.copy, url)
    }
  }

  const full = ride?.seats != null && Number(ride.seats) === 0
  return <main className="reserve">
    <meta name="robots" content="noindex, nofollow" />
    <div className="ride-wrap">
      <div className="app-banner">
        {brand}
        <div className="banner-copy"><strong>{t.app}</strong><small>{t.benefit}</small></div>
        <a className="banner-open" href={appLink}><LuSmartphone />{t.open}</a>
      </div>
      {status === 'expired' ? <Expired lang={lang} /> : status !== 'ready' ? <div className="reserve-state" role="status">
        <LuCar size={40} />
        <h1>{t[status]}</h1>
        {status === 'failed' && <button className="find-ride" onClick={() => retry(n => n+1)}>{t.retry}</button>}
        <a className="find-ride" href="./rides/">{t.all}</a>
      </div> : <div className="reserve-body">
        <div className="reserve-intro">
          <div className="country"><LuTicket />{t.eyebrow}</div>
          <h1>{full ? t.full : <>{t.title} <span>{t.accent}</span></>}</h1>
          {full ? <a className="find-ride" href="./rides/">{t.all}</a> : <p>{t.help}</p>}
          {!full && <a className="all-rides" href="./rides/"><LuArrowLeft />{t.all}</a>}
        </div>
        <article className="ride ride-ticket">
          <div className="ticket-driver">
            <span>{(ride.driver || t.driver).trim().charAt(0).toUpperCase()}</span>
            <div>
              <h2 dir="auto">{ride.driver || t.driver}</h2>
              {ride.vehicle && <small>{ride.vehicle}</small>}
            </div>
            <aside className="ticket-share">
              <button onClick={share} aria-live="polite"><LuShare2 />{copied ? t.copied : t.share}</button>
            </aside>
          </div>
          <div className="ticket-body">
            <div className="ticket-identifiers">
              {!full && ride.phone && <div>
                <LuPhone /><small>{t.phone}</small>
                <a dir="ltr" aria-label={t.call + ' ' + ride.phone} href={'tel:' + ride.phone}>{ride.phone}</a>
              </div>}
              {ride.plate && <div>
                <LuCar /><small>{t.plate}</small>
                <strong dir="ltr">{ride.plate}</strong>
              </div>}
              {!full && !ride.phone && <small>{t.noPhone}</small>}
            </div>
            <div className="ticket-route">
              {[[t.start,ride.start,ride.departure],[t.end,ride.end,ride.arrival]].map(([label,place,date]) =>
                <div className="ticket-stop" key={label}>
                  <span aria-hidden="true" />
                  <small>{label}</small><h2 dir="auto">{place}</h2>
                  {date && <time><LuCalendarDays />{time(date,lang)}</time>}
                </div>)}
            </div>
            {(ride.route || ride.stops?.length > 0) && <div className="ticket-stops">
              <LuRoute /><div><small>{t.route}</small>
              {ride.route && <bdi>{ride.route}</bdi>}
              {ride.stops?.length > 0 && <p>{ride.stops.join(' · ')}</p>}
            </div></div>}
            <div className="ticket-stats">
              <div><LuUsers /><small>{t.seats}</small><strong>{ride.seats ?? '—'}</strong></div>
              <div><LuTag /><small>{t.fare}</small><strong dir="ltr">{ride.fare == null ? '—' : 'Rs. ' + Number(ride.fare).toLocaleString('en-PK')}</strong></div>
            </div>
          </div>
        </article>
      </div>}
    </div>
  </main>
}
