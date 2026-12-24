import { appLink } from './content'

// Shares of these open in the app. The website has no page that shows them.
export const appPages = ['shift', 'shiftrequests', 'seatrequests', 'signup']

const copy = {
  en: {
    title: 'Open this in the SathSawari app', text: 'This link works in the app. Install it, then open the link again.',
    signup: 'You were invited to SathSawari', code: 'Enter this referral code when you sign up:',
    download: 'Download SathSawari', home: 'Go to Home',
  },
  ur: {
    title: 'اسے ساتھ سواری ایپ میں کھولیں', text: 'یہ لنک ایپ میں کھلتا ہے۔ ایپ انسٹال کریں، پھر لنک دوبارہ کھولیں۔',
    signup: 'آپ کو ساتھ سواری پر مدعو کیا گیا ہے', code: 'سائن اپ کرتے وقت یہ ریفرل کوڈ درج کریں:',
    download: 'ساتھ سواری ڈاؤن لوڈ کریں', home: 'ہوم پیج پر جائیں',
  },
  'ur-Latn': {
    title: 'Isay SathSawari app mein kholein', text: 'Yeh link app mein khulta hai. App install karein, phir link dobara kholein.',
    signup: 'Aap ko SathSawari par bulaya gaya hai', code: 'Sign up karte waqt yeh referral code likhein:',
    download: 'SathSawari download karein', home: 'Home par jayein',
  },
}

export default function AppOnly({ lang, brand, referral }) {
  const t = copy[lang]
  return <main className="reserve">
    <meta name="robots" content="noindex, nofollow" />
    <div className="ride-wrap">
      <div className="app-banner">{brand}</div>
      <div className="reserve-state">
        <h1>{referral ? t.signup : t.title}</h1>
        {referral && <><p>{t.code}</p><p><strong dir="ltr">{referral}</strong></p></>}
        <p>{t.text}</p>
        <a className="find-ride" href={appLink}>{t.download}</a>
        <a className="find-ride find-service" href="./">{t.home}</a>
      </div>
    </div>
  </main>
}
