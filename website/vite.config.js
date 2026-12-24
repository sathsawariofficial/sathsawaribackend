import { seoPlugin } from './seo.js'
import { sharedRide, sharedRidePaths } from './shared-ride.js'
import { contactApi } from './contact-api.js'
import { serviceFeed } from './service-feed.js'
import { defineConfig, loadEnv } from 'vite'
import { rideFeed } from './ride-feed.js'

export default defineConfig(({ mode }) => {
  const { RIDE_OPEN_TOKEN } = loadEnv(mode, process.cwd(), 'RIDE_')
  function install(server) {
    // Keep directory URLs distinct from the similarly named React modules.
    server.middlewares.use((req, res, next) => {
      const [path] = req.url.split('?')
      if (!['GET', 'HEAD'].includes(req.method) || !['/rides', '/services'].includes(path)) return next()
      res.writeHead(308, { Location: path + '/' + req.url.slice(path.length) })
      res.end()
    })
    server.middlewares.use(sharedRidePaths)
    server.middlewares.use('/shared-ride', sharedRide(RIDE_OPEN_TOKEN))
    server.middlewares.use('/contact-message', contactApi(RIDE_OPEN_TOKEN))
    server.middlewares.use('/available-services', serviceFeed(RIDE_OPEN_TOKEN))
    server.middlewares.use('/available-rides', rideFeed(RIDE_OPEN_TOKEN))
  }
  return {
    build: {
      rolldownOptions: {
        input: ['index.html', 'rides/index.html', 'services/index.html'],
      },
    },
    plugins: [seoPlugin, { name: 'available-rides', configureServer: install, configurePreviewServer: install }],
  }
})
