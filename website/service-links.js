// Website links use the listing IDs. App-issued share codes are separate.
export function listingLink(ad, type) {
  if (type === 'ad' && ad.link) return ad.link
  const id = type === 'ad' ? ad.id : ad.group
  if (!id) return null
  const url = new URL('https://sathsawari.com/services/')
  url.searchParams.set(type, id)
  return url.href
}

export function sharedListings(ads, params) {
  if (params.has('ad')) return ads.filter(ad => ad.id && String(ad.id) === params.get('ad'))
  if (params.has('service')) return ads.filter(ad => ad.group && String(ad.group) === params.get('service'))
  return ads
}

export function listingPath(search) {
  const params = new URLSearchParams(search)
  const [type, name] = { advertisement: ['ad', 'advertisement_id'], pickdrop: ['service', 'service_id'] }[params.get('page')] || []
  const id = params.get(name)
  return id ? './services/?' + new URLSearchParams({ [type]: id }) : null
}
