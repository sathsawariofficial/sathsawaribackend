// Website illustrations based on the Compose light and dark themes, with fictional data.
const fs = require('node:fs')
const {createElement} = require('react')
const {renderToStaticMarkup} = require('react-dom/server')
const icons = require('react-icons/lu')
const {QRCodeSVG} = require('qrcode.react')

const base = process.argv[2] + '/composeApp/src/commonMain/'
const read = path => fs.readFileSync(base + path, 'utf8')
const colors = read('kotlin/com/sawari/sathsawari/presentation/theme/Color.kt')
const palette = [...colors.matchAll(/^val (\w+) = Color\(0xFF(\w{6})\)/gm)]
  .map(([,key,value]) => '--'+key+':#'+value).join(';')
// The templates use the light names, so the dark set takes their place.
const darkPalette = [...colors.matchAll(/^val Dark(\w+) = Color\(0xFF(\w{6})\)/gm)]
  .map(([,key,value]) => (key.startsWith('Primary') && !key.endsWith('Container') ? '--' : '--Light')+key+':#'+value).join(';')
// Surfaces and accents the templates spell out directly.
const darkCss = `svg.preview-root{${darkPalette}}
.bar,header,section,.hero.hero,.field,.bubble,.outline{background-color:var(--LightSurface)}
.hero.hero{background-color:var(--Primary)}
.field,.chips span,.qr{border-color:var(--LightOutline)}
.chips span.solid{border-color:var(--Primary)}
.bubble.mine{background:var(--Primary)}
.stop:last-child .tag{background:#331420}`
const strings = Object.fromEntries([...read('composeResources/values/strings.xml')
  .matchAll(/<string name="(\w+)">([^<]+)<\/string>/g)].map(([,key,value]) => [key,value]))
const t = (key,...args) => {
  if (!strings[key]) throw Error('Missing string: '+key)
  return strings[key].replace(/%(\d+)\$[ds]/g, (_,n)=>args[n-1])
}
const icon = name => renderToStaticMarkup(createElement(icons['Lu'+name],{size:20}))
const css = `
${[400,600,700,800].map((weight,i)=>{
 const file = ['regular','semibold','bold','extrabold'][i]
 const font = fs.readFileSync(base+'composeResources/font/plus_jakarta_sans_'+file+'.ttf','base64')
 return '@font-face{font-family:Jakarta;font-weight:'+weight+';src:url(data:font/ttf;base64,'+font+')}'
}).join('')}
svg.preview-root{${palette}}
*{box-sizing:border-box}
.canvas{height:100%;margin:0;background:var(--LightBackground);color:var(--LightOnBackground);font:600 14px/1.5 Jakarta}
main{padding:16px;display:grid;gap:14px}
header,.bar,.row,.tabs,.btn,aside{display:flex;align-items:center;gap:12px}
.bar,header{background:white;padding:8px 22px}
.bar{justify-content:space-between;font-size:13px;padding:12px 25px 2px}
.bar svg{width:16px;margin-left:5px}
header{height:64px;font-size:18px;font-weight:800}
header svg:first-child{width:35px;height:35px;border-radius:50%;border:1px solid var(--LightOutline);padding:7px}
section,.hero{border:1px solid var(--LightOutline);background:white;padding:16px;border-radius:20px}
.hero{background:linear-gradient(120deg,var(--Primary),var(--PrimaryPressed));color:white;padding:18px}
.hero small{color:#eee5ff}
h1,h2,p{margin:0}h1{font-size:25px;letter-spacing:-.8px;margin:5px 0}h2{font-size:16px;letter-spacing:-.35px}
small{display:block;color:var(--LightOnSurfaceMuted);font-size:12px;margin-top:3px}
.row{padding:11px 0}.row+.row{border-top:1px solid var(--LightOutlineVariant)}
.row div,header div{flex:1}
section>.row:first-child{padding-top:0}section>.row:last-child{padding-bottom:0}
aside,.pill,.btn,.tabs{border-radius:14px;color:var(--Primary);background:var(--LightPrimaryContainer);font-weight:700}
aside{justify-content:center;width:40px;height:40px}
.pill{padding:5px 10px;font-size:11px}
.green{color:var(--LightSuccess);background:var(--LightSuccessContainer)}
.btn{padding:14px;justify-content:center;background:var(--Primary);color:white}
.tabs{padding:5px;gap:4px}
.tabs b{flex:1;text-align:center;padding:9px 0;border-radius:10px;font-size:13px}
.tabs b:last-child{background:var(--Primary);color:white}
.grid,.stats{display:grid;grid-template-columns:1fr 1fr;gap:10px}
.stats{grid-template-columns:repeat(3,1fr);margin-top:14px;text-align:center}
.stats div{padding:10px 0;border-radius:12px;background:var(--LightSurfaceRaised)}
.hero .stats div{background:#ffffff20}
.stats b{font-size:18px;font-weight:800}
.grid aside{margin-bottom:14px}
.field{padding:11px 15px;background:white;border:1px solid #d9d4e8;border-radius:14px}
.field small{margin:0 0 3px;color:var(--Primary)}
aside svg,.bar svg,header svg,.btn svg{vertical-align:middle}.purple{color:var(--Primary)}
.ride{display:grid;gap:10px}
.split{display:flex;justify-content:space-between;align-items:center;gap:10px}
.route{display:grid;gap:8px}
.stop{display:flex;align-items:center;gap:10px}
.stop i{width:11px;height:11px;border-radius:50%;border:3px solid var(--Primary);flex:none}
.stop:last-child i{border-color:var(--Error);border-radius:3px}
.tag{font-size:11px;padding:1px 7px;border-radius:6px;color:var(--LightSuccess);background:var(--LightSuccessContainer)}
.stop:last-child .tag{color:var(--Error);background:#fde9ef}
.meta{display:flex;gap:6px;align-items:center;color:var(--LightOnSurfaceMuted);font-size:12px}
.meta svg,.pill svg,.tag svg{width:14px;height:14px;vertical-align:middle}
.fare{font-size:19px;font-weight:800;color:var(--Primary)}
.solid{color:white;background:var(--Primary)}
.outline{background:white;color:var(--Primary);border:1px solid var(--Primary)}
.chips{display:grid;grid-template-columns:repeat(3,1fr);gap:8px;text-align:center}
.chips span{border:1px solid #d9d4e8;border-radius:30px;padding:7px;font-size:12px}
.chips span.solid{border-color:var(--Primary)}
.ticket{padding:0;overflow:hidden}
.ticket>.split{background:var(--Primary);color:white;padding:12px 16px}
.ticket>.ride{padding:14px 16px}
.qr{display:grid;justify-items:center;gap:6px;border-top:2px dashed #d9d4e8;padding-top:12px}
.bubble{max-width:80%;background:white;border:1px solid var(--LightOutline);padding:10px 14px;border-radius:18px 18px 18px 4px}
.bubble.mine{justify-self:end;background:var(--Primary);color:white;border-radius:18px 18px 4px 18px}
.bubble.mine small{color:#e6dcff}
.thread{display:grid;gap:10px;align-content:end;min-height:590px}
.composer{display:flex;justify-content:space-between;align-items:center}
`
const pill=(text,green=false)=>`<span class="pill ${green?'green':''}">${text}</span>`
const row=(lead,title,sub='',tail=icon('ChevronRight'))=>`<div class="row"><aside>${lead}</aside><div><b>${title}</b><small>${sub}</small></div>${tail}</div>`
const card=body=>'<section>'+body+'</section>'
const hero=body=>'<div class="hero">'+body+'</div>'
const btn=(name,key)=>'<div class="btn">'+icon(name)+t(key)+'</div>'
const field=(label,value)=>'<div class="field"><small>'+t(label)+'</small>'+value+'</div>'
const stats=items=>'<div class="stats">'+items.map(([n,label])=>'<div><b>'+n+'</b><small>'+label+'</small></div>').join('')+'</div>'
const stops=['G-9 Markaz','Peshawar Mor','Blue Area','F-6 Markaz']
const times=['7:20 AM','7:35 AM','7:50 AM','8:05 AM']
const hub=(key,name,sub)=>card('<aside>'+icon(name)+'</aside><b>'+t('pdd_hub_'+key)+'</b><small>'+sub+'</small>')
const service=(initials,name,owner,desc,n)=>card(row(initials,name,t('pdd_find_owner',owner))+
  desc+stats([[n,'Drivers'],[n,'Vehicles'],[n*8,'Passengers']])+'<br>'+btn('Megaphone','pax_view_service_ads'))
const screens = {
  trip:[t('pax_trip_details'),
    hero('<small>Today · Wednesday</small><h1>7:20 AM – 8:05 AM</h1>'+t('trip_banner_next',stops[1])+'<br><br>'+t('pax_attendance_value',t('trip_travelling')))+
    btn('MapPin', 'pickdrop_track_van')+
    card(row('AH','Ali Hassan',t('ticket_driver')+' · ISB 204',icon('Phone')))+
    card('<h2>'+t('route_title')+'</h2>'+stops.map((stop,i)=>row(i+1,stop,[t('trip_stop_reached'),t('pax_riders_boarding',2),t('pax_riders_boarding',3),t('route_final_stop')][i],i===1?pill(t('trip_your_stop')):times[i])).join(''))],
  family:['Sana Ahmed',
    '<div class="tabs"><b>Carpooling</b><b>Pick &amp; Drop</b></div>'+
    card('<h2>'+t('family_today_title')+'</h2>'+row('ZA','Zoya Ahmed',t('family_today_on_the_way',1,4))+row('HA','Hamza Ahmed',t('family_today_pickup','8:15 AM')))+
    '<h2>'+t('home_pax_your_services')+'</h2>'+
    hero('<small>'+t('pax_pick_drop_service')+'</small><h1>Capital School Van</h1>G-9 Markaz → F-6 Markaz'+stats([['2','Riders'],['4','Stops'],['7:20','AM']]))+
    card(row(icon('BusFront'),t('pax_join_another_service'),t('pax_dash_join_caption'))+row(icon('History'),t('home_past_services_title'),t('home_past_services_subtitle')))],
  poll:[t('chat_new_poll'),
    '<b class="purple">'+icon('Bookmark')+' '+t('chat_poll_start_from_template')+'</b>'+
    field('chat_poll_question',t('chat_poll_question_default'))+field('chat_poll_vehicle_label','ISB 204 · 14 seats')+field('chat_poll_driver_label','Ali Hassan')+
    card('<h2>'+t('chat_poll_stops')+'</h2>'+stops.slice(0,3).map((place,i)=>row(i+1,place,times[i],icon('X'))).join('')+
    '<b class="purple">＋ '+t('chat_poll_add_stop')+'</b>')+field('chat_poll_closing_date','Tue, 22 Dec')+btn('Send','chat_poll_post')],
  owner:['Pick &amp; Drop',
    hero('<small>'+t('pdd_owner_status',t('status_active'))+'</small><h1>Capital School Van</h1>'+
    stats([[6,t('pdd_hub_trips_today')],[8,t('dash_free_seats')],['12k',t('pdd_hub_rs_owed')]]))+
    '<h2>'+t('pdd_hub_manage')+'</h2><div class="grid">'+hub('shifts_trips','Clock',t('pdd_hub_active_shifts',6))+
    hub('people_fleet','Users',t('pdd_hub_people_caption',24,3))+hub('money_fees','Wallet',t('pdd_hub_owed','Rs 12,000'))+
    hub('find_passengers','Megaphone',t('pdd_hub_find_caption'))+'</div>'+card('<center style="color:var(--Error)">'+t('pdd_owner_disable')+'</center>')],
  riders:[t('shift_riders_title',5),'<div class="field">'+icon('Search')+'　'+t('shift_riders_search')+'</div>'+
    '<div>'+pill(t('trip_status_all'))+' '+pill(t('rider_boarded'),true)+' '+pill(t('pax_waiting'))+' '+pill(t('trip_absent'))+'</div>'+
    ['Zoya Ahmed','Sami Ali','Hina Khan','Ayan Malik','Noor Shah'].map((name,i)=>
      (i%2===0?'<b>'+t('shift_riders_stop_header',1+i/2)+' · '+stops[i/2]+'</b>':'')+
      card(row(name.split(' ').map(x=>x[0]).join(''),name,i<2?t('rider_boarded'):t('pax_waiting'),icon('Phone')))).join('')],
  find:[t('pdd_find_title'),'<div class="field">'+icon('Search')+'　'+t('pdd_find_search_by_name')+'</div>'+
    service('CS','Capital School Van','Sana Ali','Morning and afternoon school runs between G-9, Blue Area and F-6.',3)+
    service('MC','Metro Commute','Haris Khan','Weekday office transport from Rawalpindi to Islamabad via Faizabad.',5)]
}
// Carpooling: AvailableRides, RideScheduleStepOne, RideTicketSheet, ride chat, RideTemplates and DriverBookings.
const route=(from,to)=>'<div class="route">'+[[from,'pickup_label'],[to,'drop_off_label']].map(([place,tag])=>
  '<div class="stop"><i></i><b>'+place+'</b><span class="tag">'+t(tag)+'</span></div>').join('')+'</div>'
const meta=(name,text)=>'<span class="meta">'+icon(name)+text+'</span>'
const split=(...items)=>'<div class="split">'+items.join('')+'</div>'
const ride=(from,to,date,time,seats,fare,repeat)=>card('<div class="ride">'+
  (repeat?split('<span class="pill solid">'+t('recurring_ride')+'</span>','<span class="pill">'+t('recurring_dates_count',5)+'</span>'):'')+
  split(route(from,to),'<span class="pill">'+icon('Car')+' '+t('ride_badge')+'</span>')+
  split(meta('Calendar',date),meta('Clock',time))+
  split(meta('User',t('seats_available_count',seats)),'<span class="fare">'+t('pax_fare_rs',fare)+'</span>')+'</div>')
const template=(from,to,time,seats,fare)=>card('<div class="ride">'+
  split(route(from,to),'<span class="pill">'+t('template_badge')+'</span>')+
  split(meta('Clock',time),meta('Trash2',''))+
  split(meta('Car','Suzuki Alto (ISB 418) · '+t('seats_available_count',seats)),'<b class="fare">Rs.'+fare+'</b>')+
  '<div class="btn">'+t('use_template')+icon('ArrowRight')+'</div></div>')
const booking=(name,phone,seats,boarded,reserved)=>card('<div class="ride">'+
  row(name[0],name,phone+(reserved?' · '+t('reserved_label'):''),'<aside>'+icon('Phone')+'</aside><aside>'+icon('Copy')+'</aside>')+
  split('<small>'+t('seats_label_short').toUpperCase()+'</small>','<b>'+seats+'</b>')+
  split(boarded?'<span class="pill green">'+icon('CircleCheck')+' '+t('boarded_label')+'</span>':
    '<span class="pill solid">'+icon('ScanQrCode')+' '+t('verify_qr_button')+'</span>',
    '<span class="pill" style="color:var(--Error)">'+t('cancel_booking')+'</span>')+'</div>')
const bubble=(text,who,mine)=>'<div class="bubble'+(mine?' mine':'')+'">'+(mine?'':'<small class="purple">'+who+'</small>')+text+'<small>'+(mine?who:'')+'</small></div>'
const picker=(label,value,name)=>'<div class="field"><small>'+t(label)+'</small>'+split(value,icon(name))+'</div>'
const qr=renderToStaticMarkup(createElement(QRCodeSVG,{value:'{"bookingId":"SAMPLE-4821"}',size:128,marginSize:3,fgColor:'#191526'})).replace('<svg ','<svg xmlns="http://www.w3.org/2000/svg" ')
const detail=(label,value)=>split('<small>'+t(label)+'</small>','<b>'+value+'</b>')
Object.assign(screens,{
  'carpool-find':[t('available_rides'),
    '<div class="field">'+split('<span>'+icon('Search')+'　'+t('search_ride_placeholder')+'</span>',icon('SlidersHorizontal'))+'</div>'+
    ride('Bahria Town','Blue Area','Mon, 4 Jan','8:00 AM',3,350,true)+
    ride('Saddar','F-10 Markaz','Mon, 4 Jan','8:30 AM',2,250)+
    card(split('<div><b>'+t('didnt_find_a_ride')+'</b><small>'+t('request_ride_promo_message')+'</small></div>',
      '<span class="pill solid">'+t('request_a_ride')+'</span>'))],
  'carpool-offer':[t('post_ride')+'<small>'+t('ride_schedule_step_route_time')+'</small>',
    picker('vehicle','Suzuki Alto · ISB 418','ChevronDown')+
    card('<div class="ride"><h2>'+t('route')+'</h2>'+picker('ride_schedule_start_point','Bahria Town Phase 4','ChevronRight')+
      picker('destination_heading','Blue Area','ChevronRight')+'</div>')+
    card('<div class="ride"><h2>'+t('ride_schedule_departure_duration')+'</h2><div class="grid">'+
      picker('date_label','4 Jan','Calendar')+picker('time_label','8:00 AM','Clock')+'</div><small>'+t('ride_schedule_estimated_duration')+'</small>'+
      '<div class="chips">'+[t('ride_schedule_duration_min',30),t('ride_schedule_duration_min',45),t('ride_schedule_duration_hr',1),
        t('gen_duration_hours_minutes_short',1,30),t('ride_schedule_duration_hr',2),t('ride_schedule_duration_hr',3)]
        .map((text,i)=>'<span'+(i===2?' class="solid"':'')+'>'+text+'</span>').join('')+'</div></div>')+
    '<div class="btn">'+t('ride_schedule_next')+icon('ArrowRight')+'</div>'],
  'carpool-ticket':[t('ticket_title'),
    '<div class="split" style="justify-content:flex-start">'+'<aside class="green">'+icon('CircleCheck')+'</aside><div><b>'+t('ticket_booking_confirmed')+'</b><small>'+t('ticket_booking_confirmed_subtitle')+'</small></div></div>'+
    '<section class="ticket">'+split('<b>'+t('app_name')+'</b>','<span class="pill">'+t('ticket_confirmed_badge').toUpperCase()+'</span>')+
      '<div class="ride">'+route('Bahria Town','Blue Area')+meta('Clock','Mon, 4 Jan · 8:00 AM')+
      '<div class="qr">'+qr+'<b class="purple">'+t('ticket_verification_qr')+'</b><small>'+t('ticket_booking_id','SAMPLE-4821')+'</small></div>'+
      detail('ticket_passenger','Sana Ahmed')+detail('ticket_seats',1)+
      split('<small>'+t('ticket_total_per_seat','Rs.350')+'</small>','<span class="fare">Rs.350</span>')+
      detail('ticket_driver','Ali Hassan')+'</div></section>'+
    '<div class="grid"><div class="btn outline">'+icon('Download')+t('ticket_download')+'</div>'+btn('Share2','ticket_share')+'</div>'],
  'carpool-chat':['Ali Hassan<small>Bahria Town → Blue Area</small>',
    '<span class="pill" style="justify-self:center">'+icon('Car')+' '+t('chat_view_ride_details')+'</span>'+
    '<div class="thread">'+bubble('Assalam o alaikum, is a seat free on Monday?','8:12 PM',true)+
      bubble('Wa alaikum assalam. Yes, three seats are free.','Ali Hassan')+
      bubble('Can you pick me up near Phase 4 gate?','8:14 PM',true)+
      bubble('Sure. Be there at 7:55 AM.','Ali Hassan')+
      bubble('Great, thank you!','8:15 PM',true)+'</div>'+
    '<div class="field composer">'+t('chat_message_placeholder')+'<span class="purple">'+icon('Send')+'</span></div>'],
  'carpool-repeat':[t('my_ride_templates_title'),
    template('Bahria Town','Blue Area','8:00 AM → 9:00 AM',3,350)+
    template('Blue Area','Bahria Town','5:30 PM → 6:30 PM',3,350)],
  'carpool-bookings':[t('bookings'),
    booking('Sana Ahmed','0300 0000001',1,true)+
    booking('Hamza Khan','0300 0000002',2,false,true)+
    booking('Noor Shah','0300 0000003',1,false)]
})
fs.mkdirSync('assets/previews',{recursive:true})
for (const [name,[title,body]] of Object.entries(screens)) {
  for (const [suffix, theme] of [['', ''], ['-dark', darkCss]]) {
  const image = `<svg xmlns="http://www.w3.org/2000/svg" class="preview-root" width="390" height="844" viewBox="0 0 390 844">
    <style>${css}${theme}</style>
    <foreignObject width="390" height="844">
      <div xmlns="http://www.w3.org/1999/xhtml" class="canvas">
        <div class="bar">7:28<span>${icon('Signal')}${icon('Wifi')}${icon('BatteryFull')}</span></div>
        <header>${icon('ArrowLeft')}<div>${title}</div></header>
        <main>${body.replaceAll('<br>', '<br/>')}</main>
      </div>
    </foreignObject>
  </svg>`
  fs.writeFileSync('assets/previews/'+name+suffix+'.svg',image)
  }
}
