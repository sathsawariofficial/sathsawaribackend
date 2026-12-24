import assert from 'node:assert/strict'

const target = new URL(process.argv[2] || 'https://sathsawari.com/')
const domain = 'https://sathsawari.com'
const pages = ['/', '/rides/', '/services/']

async function check(path) {
  const res = await fetch(new URL(path, target), { signal: AbortSignal.timeout(15000) })
  assert.equal(res.status, 200, 'HTTP ' + res.status)
  const text = await res.text()
  if (path === '/robots.txt') {
    assert.ok(text.includes('Sitemap: '+domain+'/sitemap.xml'), 'Missing sitemap declaration')
    assert.doesNotMatch(text,/^Disallow:\s*\/\s*$/mi)
  } else if (path === '/sitemap.xml') {
    assert.match(res.headers.get('content-type') || '', /xml/)
    for (const page of pages) assert.ok(text.includes('<loc>'+domain+page+'</loc>'))
  } else if (pages.includes(path)) {
    assert.equal(new URL(res.url).pathname, path)
    assert.doesNotMatch(res.headers.get('x-robots-tag') || '', /noindex/i)
    assert.doesNotMatch(text, /<meta[^>]+noindex/i)
    assert.ok(text.includes('rel="canonical" href="'+domain+path+'"'), 'Incorrect canonical')
    assert.ok(text.includes('id="page-schema"'), 'Missing structured data')
    assert.ok(text.includes(path === '/' ? 'class="faq wrap"' : 'class="listing-guide"'), 'Missing initial HTML')
  } else {
    const data = JSON.parse(text)
    assert.ok(Array.isArray(path.startsWith('/available-rides') ? data.rides : data.ads))
  }
}
await Promise.all([...pages,'/robots.txt','/sitemap.xml','/available-rides?page=1','/available-services?page=1'].map(async path => {
  try {
    await check(path)
    console.log('PASS',path)
  } catch (error) {
    console.error('FAIL',path,error instanceof SyntaxError ? 'Expected JSON' : error.message)
    process.exitCode = 1
  }
}))
