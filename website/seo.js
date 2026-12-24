import { appLink } from './content.js'

const home = 'https://sathsawari.com/'
const brand = 'SathSawari'
const org = { '@id': home + '#organization' }
const site = { '@id': home + '#website' }
const app = { '@id': home + '#app' }
const pakistan = { '@type': 'Country', name: 'Pakistan' }
const services = [
  {
    '@type': 'Service', '@id': home + 'rides/#service', url: home + 'rides/',
    name: 'Carpooling in Pakistan', serviceType: 'Carpool matching',
    description: 'Find a shared ride or offer spare seats to passengers travelling your way.',
    areaServed: pakistan, provider: org,
  },
  {
    '@type': 'Service', '@id': home + 'services/#service', url: home + 'services/',
    name: 'Pick & Drop in Pakistan', serviceType: 'Pick & Drop service discovery',
    description: 'Compare advertised routes, schedules and fares for school, college and office travel.',
    areaServed: pakistan, provider: org,
  },
]

export function structuredData(url) {
  const service = services.find(item => item.url === url)
  const graph = [
    { ...org, '@type': 'Organization', name: brand, url: home, logo: home + 'sathsawari.png',
      email: 'sathsawariofficial@gmail.com', telephone: '+923065086634', areaServed: pakistan,
      sameAs: [
        'https://www.facebook.com/profile.php?id=61587014528042',
        'https://www.instagram.com/sathsawari.official',
        'https://x.com/Sathsawari',
        'https://www.linkedin.com/company/sathsawari',
        'https://www.youtube.com/@Sathsawari',
      ],
    },
    { ...site, '@type': 'WebSite', url: home, name: brand, publisher: org, inLanguage: ['en','ur','ur-Latn'] },
  ]
  if (service) {
    const breadcrumb = { '@id': url + '#breadcrumb' }
    graph.push(service, {
      ...breadcrumb, '@type': 'BreadcrumbList', itemListElement: [
        { '@type':'ListItem', position:1, name:brand, item:home },
        { '@type':'ListItem', position:2, name:service.name, item:url },
      ],
    }, {
      '@type':'CollectionPage', '@id':url + '#page', url, name:service.name,
      isPartOf:site, breadcrumb, about:{ '@id':service['@id'] },
    })
  } else {
    graph.push(...services, {
      ...app, '@type':['SoftwareApplication','MobileApplication'], name:brand,
      applicationCategory:'TravelApplication', operatingSystem:['Android','iOS'],
      url:home, downloadUrl:appLink, publisher:org, image:home + 'sathsawari.png',
      description:'A nationwide ride sharing app connecting drivers and passengers for carpooling and daily Pick & Drop in Pakistan.',
      installUrl:['https://play.google.com/store/apps/details?id=com.sawari.sathsawari','https://apps.apple.com/pk/app/sath-sawari/id6763230394'],
    }, {
      '@type':'WebPage', '@id':home + '#page', name:brand, url:home, isPartOf:site, mainEntity:app,
      about: services.map(item => ({ '@id':item['@id'] })),
    })
  }
  return { '@context':'https://schema.org', '@graph':graph }
}

// Emit JSON-LD in the HTML response, including for crawlers that don't run React.
export const seoPlugin = {
  name:'sathsawari-seo',
  transformIndexHtml(html) {
    const url = html.match(/<link rel="canonical" href="([^"]+)"/)?.[1]
    if (!url || (url !== home && !services.some(s => s.url === url))) return
    return [
      { tag:'script', injectTo:'head', attrs:{type:'application/ld+json',id:'page-schema'}, children:JSON.stringify(structuredData(url)) },
      ...Object.entries({
        'og:site_name':brand, 'og:type':'website', 'og:url':url,
        'og:title':html.match(/<title>([^<]+)<\/title>/)[1],
        'og:description':html.match(/<meta name="description" content="([^"]+)"/)[1],
        'og:image':home + 'sathsawari.png',
      }).map(([property,content]) => ({tag:'meta',injectTo:'head',attrs:{property,content:content.replaceAll('&amp;', '&')}})),
    ]
  },
}
