export function localNumber(value) {
  const digits = value.trim().replace(/[\s()-]/g, '').replace(/^(?:\+92|0092|92|0)/, '')
  return /^[1-9]\d{9}$/.test(digits) ? digits : ''
}

export function contactApi(token) {
  return async (req, res) => {
    res.setHeader('Content-Type', 'application/json')
    res.setHeader('Cache-Control', 'no-store')
    const finish = status => res.writeHead(status).end(JSON.stringify({ sent: status === 200 }))
    if (req.method !== 'POST') return finish(405)
    if (req.headers['sec-fetch-site'] === 'cross-site') return finish(403)
    if (req.headers['content-type']?.split(';')[0] !== 'application/json') return finish(415)
    let data
    try {
      let body = ''
      req.setEncoding('utf8')
      for await (const chunk of req) {
        body += chunk
        if (body.length > 16000) return finish(413)
      }
      data = JSON.parse(body)
    } catch {
      return finish(400)
    }
    const field = key => typeof data?.[key] === 'string' ? data[key].trim() : ''
    const name = field('name')
    const email = field('email')
    const message = field('message')
    const number = localNumber(field('number'))
    if (!name || name.length > 100 || !number || !message || message.length > 2000 ||
      email.length > 254 || !/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) return finish(400)
    if (!token) return finish(503)
    try {
      const response = await fetch('https://sathsawari.com/api/v1/approach', {
        method: 'POST', redirect: 'error', signal: AbortSignal.timeout(15000),
        headers: { 'Content-Type': 'application/json', Authorization: 'Bearer ' + token },
        body: JSON.stringify({ name, email, number, message, type: 'contact' }),
      })
      if (!response.ok) return finish(502)
      const result = await response.json()
      return finish(result?.success === false || Number(result?.code) >= 400 ? 502 : 200)
    } catch {
      return finish(502)
    }
  }
}
