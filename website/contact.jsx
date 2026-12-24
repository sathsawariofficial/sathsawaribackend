import { useState } from 'react'
import { LuMail, LuUser, LuMapPin, LuPhone } from 'react-icons/lu'
import { localNumber } from './contact-api'

const copy = {
  en: {
    intro: 'Reach out to the SathSawari team anytime.', location: 'Location', country: 'Pakistan',
    name: 'Full Name', nameHint: 'Name', email: 'Email', emailHint: 'Enter your email',
    phone: 'Phone', phoneHint: 'Phone Number', message: 'Message', messageHint: 'Enter your message',
    send: 'Send', sending: 'Sending…', sent: 'Your message has been sent.',
    invalid: 'Check your name, email, phone number and message. Enter 10 digits after +92.',
    failed: 'We couldn’t confirm delivery. Please try again or email us directly.',
    limited: 'You have already sent a message. You can send another one only after an hour.',
  },
  ur: {
    intro: 'ساتھ سواری کی ٹیم سے کسی بھی وقت رابطہ کریں۔', location: 'مقام', country: 'پاکستان',
    name: 'پورا نام', nameHint: 'نام', email: 'ای میل', emailHint: 'اپنی ای میل درج کریں',
    phone: 'فون', phoneHint: 'فون نمبر', message: 'پیغام', messageHint: 'اپنا پیغام لکھیں',
    send: 'بھیجیں', sending: 'بھیجا جا رہا ہے…', sent: 'آپ کا پیغام بھیج دیا گیا ہے۔',
    invalid: 'نام، ای میل، فون نمبر اور پیغام چیک کریں۔ +92 کے بعد دس ہندسے درج کریں۔',
    failed: 'پیغام کی ترسیل کی تصدیق نہیں ہو سکی۔ دوبارہ کوشش کریں یا ہمیں ای میل کریں۔',
    limited: 'آپ پہلے ہی پیغام بھیج چکے ہیں۔ اگلا پیغام ایک گھنٹے بعد ہی بھیجا جا سکتا ہے۔',
  },
  'ur-Latn': {
    intro: 'SathSawari ki team se kisi bhi waqt raabta karein.', location: 'Jagah', country: 'Pakistan',
    name: 'Poora naam', nameHint: 'Naam', email: 'Email', emailHint: 'Apni email likhein',
    phone: 'Phone', phoneHint: 'Phone number', message: 'Paigham', messageHint: 'Apna paigham likhein',
    send: 'Bhejein', sending: 'Bhej rahe hain…', sent: 'Aap ka paigham bhej diya gaya hai.',
    invalid: 'Naam, email, phone aur paigham check karein. +92 ke baad 10 hindse likhein.',
    failed: 'Paigham ki tasdeeq nahi hui. Dobara koshish karein ya hamein email karein.',
    limited: 'Aap pehle hi paigham bhej chuke hain. Agla paigham ek ghante baad hi bheja ja sakta hai.',
  },
}

export default function Contact({ lang, title }) {
  const t = copy[lang]
  const [status, setStatus] = useState('')
  const busy = status === 'sending'
  async function submit(event) {
    event.preventDefault()
    if (busy) return
    const form = event.currentTarget
    const fields = Object.fromEntries(new FormData(form))
    if (!localNumber(fields.number) || !fields.name.trim() || !fields.message.trim()) {
      setStatus('invalid')
      return
    }
    setStatus('sending')
    try {
      const response = await fetch('./contact-message', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(fields),
      })
      if (response.ok && (await response.json()).sent === true) {
        form.reset()
        setStatus('sent')
      } else setStatus({ 400: 'invalid', 429: 'limited' }[response.status] || 'failed')
    } catch {
      setStatus('failed')
    }
  }
  return <section id="contact" className="wrap contact-section">
    <div>
      <h2>{title}</h2>
      <p>{t.intro}</p>
      <a href="mailto:sathsawariofficial@gmail.com"><LuMail /><span>{t.email}<bdi>sathsawariofficial@gmail.com</bdi></span></a>
      <a href="tel:+923065086634"><LuPhone /><span>{t.phone}<bdi>+92 306 5086634</bdi></span></a>
      <div><LuMapPin /><span>{t.location}<bdi>{t.country}</bdi></span></div>
    </div>
    <form method="post" onSubmit={submit} onChange={() => setStatus('')}>
      <label>{t.name}
        <span><LuUser /><input name="name" autoComplete="name" dir="auto" required maxLength={100} readOnly={busy} placeholder={t.nameHint} /></span>
      </label>
      <label>{t.email}
        <span><LuMail /><input type="email" name="email" autoComplete="email" dir="ltr" required maxLength={254} readOnly={busy} placeholder={t.emailHint} /></span>
      </label>
      <label>{t.phone}
        <span dir="ltr"><bdi>🇵🇰 +92</bdi><input type="tel" name="number" autoComplete="tel-national" required maxLength={24} readOnly={busy} placeholder={t.phoneHint} /></span>
      </label>
      <label>{t.message}
        <textarea name="message" dir="auto" required maxLength={2000} rows={4} readOnly={busy} placeholder={t.messageHint} />
      </label>
      <button type="submit" disabled={busy}>{busy ? t.sending : t.send}</button>
      <p role="status">{!busy && t[status]}</p>
    </form>
  </section>
}
