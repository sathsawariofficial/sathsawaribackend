export function groupAds(ads, query, day) {
  const groups = new Map()
  const term = query.trim().toLowerCase()
  for (const ad of ads) {
    if (day && !ad.days.includes(day)) continue
    if (![ad.service, ad.title, ad.description, ...ad.stops.map(s => s.location)]
      .join(' ').toLowerCase().includes(term)) continue
    const key = ad.group || ad.link || ad.title
    if (!groups.has(key)) groups.set(key, [])
    groups.get(key).push(ad)
  }
  return [...groups]
}
