// Only the guest advertisement search is public. The service directory requires login.
export function publicAds(data) {
  return {
    pages: Number(data.totalPages) || 1,
    ads: data.advertisements.map(ad => ({
      id: ad.id,
      service: ad.serviceName?.trim(), group: ad.serviceId || ad.serviceName,
      title: ad.title, description: ad.description, fare: ad.fare,
      days: [...new Set(ad.daysOfWeek || [])].sort(),
      start: ad.startTime, end: ad.endTime,
      stops: (ad.locations || []).map(({ location, time }) => ({ location, time })),
      link: /^https:\/\/sathsawari\.com\/ad\//.test(ad.openUrl) ? ad.openUrl : null,
    })),
  }
}

export function serviceFeed(token) {
  return async (req, res) => {
    res.setHeader('Cache-Control', 'no-store')
    res.setHeader('Content-Type', 'application/json')
    const page = new URL(req.url, 'http://localhost').searchParams.get('page')
    if (req.method !== 'GET' || !/^[1-9]\d{0,5}$/.test(page)) {
      res.writeHead(400).end('{}')
      return
    }
    try {
      if (!token) throw new Error('Missing feed configuration')
      const response = await fetch('https://sathsawari.com/api/v1/pickdrop/advertisements/search?page=' + page, {
        headers: { Authorization: 'Bearer ' + token },
        redirect: 'error', signal: AbortSignal.timeout(12000),
      })
      if (!response.ok) throw new Error('Service search unavailable')
      const { data } = await response.json()
      res.end(JSON.stringify(publicAds(data)))
    } catch {
      res.writeHead(502).end('{}')
    }
  }
}
