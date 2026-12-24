import { content, appLink } from './content'

export default function ListingGuide({ lang, rides = false }) {
  const t = content[lang]
  const info = rides ? t.carpool : t.commute
  return <section className="listing-guide">
    <h2>{info.title}</h2>
    <p>{info.description}</p>
    <h3>{t.how}</h3>
    <ol>{t.services[rides ? 0 : 1].steps.map(step => <li key={step}>{step}</li>)}</ol>
    <div>
      <a className="find-ride" href={appLink}>{t.download}</a>
      <a href={rides ? '../services/' : '../rides/'}>{rides ? t.findService : t.services[0].title}</a>
    </div>
  </section>
}
