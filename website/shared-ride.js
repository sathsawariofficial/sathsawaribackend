const API = 'https://sathsawari.com/api/v1/'

// The API does not currently resolve share keys, but the public list pairs each key with a ride id.
async function listedRideId(key, options) {
  for (let page = 1, pages = 1; page <= Math.min(pages, 10); page++) {
    const result = await fetch(API + 'ride/filtered?page=' + page, options)
    if (!result.ok) throw new Error('Ride list unavailable')
    const { data } = await result.json()
    const rows = data?.rides ?? data?.data ?? data
    if (!Array.isArray(rows)) throw new Error('Invalid ride list')
    const match = rows.find(r => r?.openUrl === 'https://sathsawari.com/r/' + key || String(r?.id) === key)
    if (match) return match.id
    pages = data.totalPages || 1
  }
  return null
}

export function sharedRide(token) {
  return async (req, res) => {
    res.setHeader('Content-Type', 'application/json')
    res.setHeader('Cache-Control', 'private, no-store')
    res.setHeader('X-Robots-Tag', 'noindex')
    const reply = (status, data) => res.writeHead(status).end(JSON.stringify(data))
    const key = new URL(req.url, 'http://localhost').searchParams.get('key')
    if (req.method !== 'GET' || !key || !/^[\w.~-]{1,256}$/.test(key)) return reply(400, {})
    if (!token) return reply(503, {})
    try {
      const params = new URLSearchParams({ key, ride_id: key })
      const options = {
        headers: { Accept: 'application/json', Authorization: 'Bearer ' + token },
        redirect: 'error', signal: AbortSignal.timeout(12000),
      }
      let result = await fetch(API + 'ride?' + params, options)
      let body = await result.json()
      if ([400,404].includes(result.status) || /key does not exist/i.test(body?.message)) {
        const id = await listedRideId(key, options)
        if (id == null) return reply(404,{})
        result = await fetch(API + 'ride?' + new URLSearchParams({ ride_id: id }), options)
        body = await result.json()
      }
      const data = body?.data ?? body
      const ride = data?.ride ?? data?.rideDetails ?? data
      const status = ride?.status ?? ride?.rideStatus ?? ride?.state
      if (result.status === 410 || ride?.isExpired || ride?.isEnded || ride?.isActive === false ||
          /^(expired|ended|completed|cancelled|canceled)$/i.test(status) ||
          /ride (?:has |is )?(expired|ended|completed|no longer available|not active)/i.test(body?.message)) {
        return reply(410,{})
      }
      if ([400,404].includes(result.status) || /key does not exist/i.test(body?.message)) return reply(404,{})
      if (!result.ok || !ride) return reply(502,{})
      const start = ride.startLocation || ride.fromLocation || ride.from || ride.source
      const end = ride.endLocation || ride.toLocation || ride.to || ride.destination
      if (!start || !end) return reply(502,{})
      const stops = ride.routePoints || ride.pickupPoints || ride.stops
      const phone = String(ride.driverMobile || ride.driverPhone || ride.driver?.mobile || ride.phoneNumber || '').replace(/[\s()-]/g,'')
      return reply(200, {
        start, end,
        departure: ride.startDatetime || ride.departureDateTime || ride.departureAt,
        arrival: ride.estimatedEndDatetime || ride.endDatetime || ride.arrivalDateTime,
        driver: ride.driverName || ride.driver?.name || ride.name,
        phone: /^\+?\d{7,15}$/.test(phone) ? phone : null,
        vehicle: ride.vehicleInfo || ride.vehicleName || ride.vehicleModel || ride.vehicle?.displayName,
        plate: ride.vehicleNumber || ride.registrationNumber || ride.vehicle?.number,
        seats: ride.availableSeats ?? ride.seatsLeft ?? ride.numberOfSeats ?? ride.seats,
        fare: ride.fare ?? ride.price ?? ride.amount,
        route: ride.routeDetails || ride.routeDescription,
        stops: Array.isArray(stops) ? stops.map(p => typeof p === 'string' ? p : p?.location || p?.name || p?.address)
          .filter(s => typeof s === 'string' && s.trim() && ![start,end].some(place => String(place).trim().toLowerCase() === s.trim().toLowerCase())) : [],
      })
    } catch {
      return reply(502,{})
    }
  }
}

// Redirect nested legacy paths before serving the root HTML with relative assets.
export function sharedRidePaths(req, res, next) {
  const url = new URL(req.url, 'http://localhost')
  const match = /^\/(?:r|share|reserve)(?:\/([\w.~-]+))?\/?$/.exec(url.pathname)
  if (!match) return next()
  url.searchParams.set('page','reserve')
  if (match[1]) url.searchParams.set('key',match[1])
  res.writeHead(302, { Location: '/?' + url.searchParams, 'Cache-Control': 'no-store' })
  res.end()
}
