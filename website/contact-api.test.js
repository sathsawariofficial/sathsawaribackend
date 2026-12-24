import test from 'node:test'
import assert from 'node:assert/strict'
import { Readable } from 'node:stream'
import { contactApi, localNumber } from './contact-api.js'

const fields = { name: ' Example ', email: 'test@example.org', number: '+92 300 1234567', message: 'Hello' }

async function send(data, method='POST') {
  const req = Readable.from([Buffer.from(JSON.stringify(data))])
  req.method = method
  req.headers = { 'content-type': 'application/json' }
  const res = {
    setHeader(){}, writeHead(status){this.status=status; return this},
    end(body){this.sent=JSON.parse(body).sent},
  }
  await contactApi('mock')(req,res)
  return [res.status,res.sent]
}

test('Pakistan phone prefix is applied only once', () => {
  for (const phone of ['03001234567','3001234567','+92 300-1234567','00923001234567']) {
    assert.equal(localNumber(phone),'3001234567')
  }
  assert.equal(localNumber('xyz'),'')
})
test('contact payload matches the old API and cannot change its type', async t => {
  const mock = t.mock.method(globalThis,'fetch',async () => Response.json({code:200}))
  assert.deepEqual(await send({...fields,type:'other'}),[200,true])
  const [url, request] = mock.mock.calls[0].arguments
  assert.equal(url,'https://sathsawari.com/api/v1/approach')
  assert.deepEqual(JSON.parse(request.body),{...fields,name:'Example',number:'3001234567',type:'contact'})
})
test('rejects invalid fields and surfaces delivery failures', async t => {
  const mock=t.mock.method(globalThis,'fetch',async () => Response.json({code:500}))
  assert.deepEqual(await send(fields,'GET'),[405,false])
  for (const key of Object.keys(fields)) assert.deepEqual(await send({...fields,[key]:' '}),[400,false])
  assert.equal(mock.mock.callCount(),0)
  assert.deepEqual(await send(fields),[502,false])
})
