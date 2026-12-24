// Mount at /available-rides on the website server.
export function rideFeed(token) {
  return async (req, res) => {
    res.setHeader('Cache-Control', 'no-store')
    res.setHeader('Content-Type', 'application/json')
    const page = new URL(req.url, 'http://localhost').searchParams.get('page')
    if (req.method !== 'GET' || !/^[1-9]\d{0,5}$/.test(page)) {
      res.writeHead(400).end('{}')
      return
    }
    try {
      if (!token) return res.writeHead(503).end(JSON.stringify({error:'configuration'}))
      const response = await fetch('https://sathsawari.com/api/v1/ride/filtered?page=' + page, {
        headers: { Authorization: 'Bearer ' + token },
        redirect: 'error', signal: AbortSignal.timeout(12000),
      })
      if (response.status === 401 || response.status === 403) {
        return res.writeHead(502).end(JSON.stringify({error:'access'}))
      }
      if (!response.ok) throw new Error('Ride service unavailable')
      const { data } = await response.json()
      // Keep contact details and internal account identifiers off the public page.
      const rows = data?.rides ?? data?.data ?? data
      if (!Array.isArray(rows)) throw new Error('Invalid ride feed')
      const rides = rows.filter(Boolean).map(r => ({
        driver: r.driverName, vehicle: r.vehicleInfo, plate: r.vehicleNumber,
        start: r.startLocation, end: r.endLocation, departure: r.startDatetime,
        arrival: r.estimatedEndDatetime, route: r.routeDetails,
        seats: r.numberOfSeats, fare: r.fare,
        stops: Array.isArray(r.routePoints) ? r.routePoints.map(p =>
          typeof p === 'string' ? p : p?.name || p?.location || p?.address).filter(Boolean) : [],
        link: /^https:\/\/sathsawari\.com\/r\//.test(r.openUrl) ? r.openUrl : null,
      }))
      res.end(JSON.stringify({ rides, pages: data.totalPages || 1 }))
    } catch {
      res.writeHead(502).end(JSON.stringify({error:'unavailable'}))
    }
  }
}
