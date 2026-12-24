import { test } from 'node:test'
import assert from 'node:assert/strict'
import { publicAds, serviceFeed } from './service-feed.js'
import { groupAds } from './group-ads.js'

const example = {
  serviceName: 'School Van', serviceId: 'one', title: 'Morning route', ownerMobile: 'private',
  daysOfWeek: [4, 1, 4], locations: [{ location: 'Blue Area', time: '08:00', lat: 33 }],
  openUrl: 'https://sathsawari.com/ad/abc',
}
const {ads} = publicAds({ advertisements: [
  example, {...example, title: 'Afternoon', daysOfWeek:[2], openUrl:'https://example.org'},
  {serviceId: 'two', serviceName: 'Metro Van'},
] })

test('only public listing fields and official ad links reach the client', () => {
  assert.deepEqual(ads[0].stops, [{location:'Blue Area', time:'08:00'}])
  assert.equal(ads[0].ownerMobile, undefined)
  assert.equal(ads[0].link, example.openUrl)
  assert.equal(ads[1].link, null)
  assert.deepEqual(ads[0].days,[1,4])
})
test('groups by service and combines weekday and text filters', () => {
  assert.equal(groupAds(ads,'',0).length,2)
  assert.equal(groupAds(ads,' SCHOOL ',0)[0][1].length,2)
  assert.equal(groupAds(ads,'blue area',2)[0][1][0].title,'Afternoon')
  assert.equal(groupAds(ads,'route',2).length,0)
  assert.equal(groupAds(ads,'metro',0).length,1)
})
test('the public feed passes page numbers and reports empty results', async t => {
  t.mock.method(globalThis,'fetch', async url => {
    assert.equal(url,'https://sathsawari.com/api/v1/pickdrop/advertisements/search?page=2')
    return Response.json({data:{totalPages:2,advertisements:[]}})
  })
  let result
  await serviceFeed('test')({method:'GET',url:'/?page=2'}, {
    setHeader(){}, end(body){result=JSON.parse(body)},
  })
  assert.deepEqual(result,{pages:2,ads:[]})
})

import { listingLink, sharedListings } from './service-links.js'

test('website share links select the whole service or one specific ad', () => {
  const {ads} = publicAds({advertisements:[
    {...example,id:'first',openUrl:null},
    {...example,id:'second',openUrl:null},
    {serviceId:'two',id:'third'},
  ]})
  for (const type of ['service','ad']) {
    const url = new URL(listingLink(ads[1],type))
    assert.equal(url.origin,'https://sathsawari.com')
    assert.equal(url.pathname,'/services/')
    assert.deepEqual(sharedListings(ads,url.searchParams),type==='service'?ads.slice(0,2):[ads[1]])
  }
  assert.deepEqual(sharedListings(ads,new URLSearchParams('ad=removed')),[])
  assert.equal(listingLink({link:example.openUrl},'ad'),example.openUrl)
})

test('share links for services and ads open the listing page', async () => {
  const { listingPath } = await import('./service-links.js')
  assert.equal(listingPath('?page=advertisement&advertisement_id=a1'), './services/?ad=a1')
  assert.equal(listingPath('?page=pickdrop&service_id=s1'), './services/?service=s1')
  for (const search of ['', '?page=reserve&ride_id=1', '?page=advertisement', '?page=shift&shift_id=1']) {
    assert.equal(listingPath(search), null)
  }
})
