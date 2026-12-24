import test from 'node:test'
import assert from 'node:assert/strict'
import { sharedRide, sharedRidePaths } from './shared-ride.js'

async function lookup(url='/?key=sample') {
  const res = {
    setHeader(){}, writeHead(status){this.status=status; return this},
    end(body){this.body=JSON.parse(body)},
  }
  await sharedRide('test')({url,method:'GET'},res)
  return res
}

test('shared ride requests accept legacy keys and preserve zero seats', async t => {
  const mock=t.mock.method(globalThis,'fetch',async () => Response.json({data:{ride:{
    startLocation:'A',endLocation:'B',availableSeats:0,numberOfSeats:4,
    routePoints:['A',{name:'C'},'B'],driverId:'private',driverMobile:'not-a-number',
  }}}))
  const result = await lookup()
  assert.equal(mock.mock.calls[0].arguments[0],'https://sathsawari.com/api/v1/ride?key=sample&ride_id=sample')
  assert.equal(result.status,200)
  assert.deepEqual(result.body,{start:'A',end:'B',seats:0,stops:['C'],phone:null})
})

test('invalid and expired links do not return contact information', async t => {
  const mock=t.mock.method(globalThis,'fetch',async () => Response.json({data:{status:'completed',driverMobile:'private'}}))
  assert.equal((await lookup('/?key=')).status,400)
  assert.equal(mock.mock.callCount(),0)
  const expired=await lookup()
  assert.equal(expired.status,410)
  assert.deepEqual(expired.body,{})
})

test('old path links route to the reservation page', () => {
  for(const path of ['r','share','reserve']){
    const res={writeHead(code,headers){this.headers=headers},end(){}}
    sharedRidePaths({url:'/'+path+'/sample'},res)
    assert.equal(res.headers.Location,'/?page=reserve&key=sample')
  }
})
