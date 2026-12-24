import { createRoot } from 'react-dom/client'
import SathSawariWebsite from './sathsawari'
import { listingPath } from './service-links'

if (new URLSearchParams(location.search).has('page') || location.hash === '#reserve') {
  document.getElementById('page-schema')?.remove()
}

function redirectLegacyListing() {
  // The API's share links for services and ads arrive as /?page=…
  const listing = listingPath(location.search)
  if (listing) {
    location.replace(listing)
    return true
  }
  if (location.hash === '#rides' || location.hash === '#services') {
    location.replace('./' + location.hash.slice(1) + '/')
    return true
  }
  return false
}

if (document.body.dataset.page || !redirectLegacyListing()) {
  if (!document.body.dataset.page) window.addEventListener('hashchange', redirectLegacyListing)
  createRoot(document.getElementById('root')).render(
    <SathSawariWebsite route={document.body.dataset.page} search={location.search} hash={location.hash} />
  )
}
