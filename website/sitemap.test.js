import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync, existsSync } from 'node:fs'

test('robots, sitemap and built pages agree on public URLs', () => {
  const origin = 'https://sathsawari.com'
  const read = path => readFileSync('dist/' + path, 'utf8')
  assert.ok(read('robots.txt').includes('Sitemap: ' + origin + '/sitemap.xml'))
  const urls = [...read('sitemap.xml').matchAll(/<loc>([^<]+)<\/loc>/g)].map(match => match[1])
  assert.deepEqual(urls.sort(), ['/', '/rides/', '/services/'].map(path => origin + path))
  const titles = new Set()
  for (const url of urls) {
    const html = read(new URL(url).pathname.slice(1) + 'index.html')
    assert.ok(html.includes('<link rel="canonical" href="' + url + '"'))
    assert.match(html, /<meta name="description" content="[^"]+"/)
    titles.add(html.match(/<title>(.+)<\/title>/)[1])
    for (const [,src] of html.matchAll(/(?:src|href)="([^"]*assets\/[^"]+)"/g)) {
      assert.ok(existsSync('dist' + new URL(src, url).pathname), src)
    }
  }
  assert.equal(titles.size, urls.length)
})

test('built pages describe nationwide coverage and use canonical breadcrumb links', () => {
  for (const path of ['', 'rides/', 'services/']) {
    const html = readFileSync('dist/'+path+'index.html','utf8')
    const json = html.match(/<script type="application\/ld\+json" id="page-schema">([\s\S]+?)<\/script>/)[1]
    const graph = JSON.parse(json)['@graph']
    const nodes = type => graph.filter(n => [n['@type']].flat().includes(type))
    assert.equal(nodes('Organization')[0].areaServed.name,'Pakistan')
    assert.equal(nodes('WebSite')[0].url,'https://sathsawari.com/')
    assert.equal(nodes('Service').length,path ? 1 : 2)
    for (const service of nodes('Service')) assert.equal(service.areaServed.name,'Pakistan')
    if (path) {
      const crumbs = nodes('BreadcrumbList')[0].itemListElement
      assert.equal(crumbs.at(-1).item,'https://sathsawari.com/'+path)
    } else {
      assert.equal(nodes('SoftwareApplication')[0].downloadUrl,'https://sathsawari.onelink.me/rxTq/30l3okmu')
    }
  }
})

test('visitors can read guidance and follow links before JavaScript loads', () => {
  const home = readFileSync('dist/index.html','utf8')
  assert.match(home,/id="faq"/)
  assert.match(home,/every city in Pakistan/)
  for (const page of ['rides','services']) {
    assert.ok(home.includes('href="./'+page+'/"'))
    const listing = readFileSync('dist/'+page+'/index.html','utf8')
    assert.match(listing,/class="listing-guide"/)
    assert.match(listing,/href="https:\/\/sathsawari.onelink.me\//)
    assert.ok(listing.includes(page === 'rides' ? 'href="../services/"' : 'href="../rides/"'))
    assert.doesNotMatch(listing,/class="ride ride-ticket"/)
  }
})
