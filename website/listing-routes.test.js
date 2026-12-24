import { test } from 'node:test'
import assert from 'node:assert/strict'
import { Readable, Writable } from 'node:stream'
import { createServer } from 'vite'

async function request(server, url) {
  const req = Object.assign(Readable.from([]), {
    method: 'GET', url, headers: {host:'localhost',accept:'text/html'}, socket:{},
  })
  const headers = {}
  let body = ''
  const res = Object.assign(new Writable({
    write(chunk, encoding, done) { body += chunk; done() },
  }), {
    statusCode: 200,
    setHeader(k,v) { headers[k] = v },
    getHeader(k) { return headers[k] },
    writeHead(status, values) { this.statusCode = status; Object.assign(headers,values); return this },
  })
  await new Promise((resolve,reject) => {
    res.on('finish',resolve)
    server.middlewares(req,res,err => reject(err || Error('Unhandled '+url)))
  })
  return {body,headers,status:res.statusCode}
}

test('listing routes serve HTML and the rides feed returns card data', async t => {
  const original = process.env.RIDE_OPEN_TOKEN
  process.env.RIDE_OPEN_TOKEN = "test"
  t.after(() => { if (original === undefined) delete process.env.RIDE_OPEN_TOKEN; else process.env.RIDE_OPEN_TOKEN = original })
  const server = await createServer({
    server:{middlewareMode:true,watch:null,ws:false}, optimizeDeps:{noDiscovery:true},
    mode:'test',
  })
  t.after(() => server.close())
  for (const name of ['rides','services']) {
    const redirect = await request(server,'/'+name+'?lang=en')
    assert.equal(redirect.status,308)
    assert.equal(redirect.headers.Location,'/'+name+'/?lang=en')
    const result = await request(server,'/'+name+'/')
    assert.equal(result.status,200)
    assert.match(result.body,new RegExp('data-page="'+name+'"'))
  }
  t.mock.method(globalThis,'fetch',async () => Response.json({
    data:{rides:[{driverName:'Sample',routePoints:['G-9','F-6']}],totalPages:1},
  }))
  const result = await request(server,'/available-rides?page=1')
  assert.equal(result.status,200)
  assert.deepEqual(JSON.parse(result.body).rides[0].stops,['G-9','F-6'])
})
