import { build } from 'vite'
import { createElement } from 'react'
import { renderToString } from 'react-dom/server'
import { readFile, writeFile, unlink } from 'node:fs/promises'
import { pathToFileURL } from 'node:url'

// Keep the server bundle outside the public output. No live ride data is embedded.
const { output } = await build({
  configFile: false, logLevel: 'error',
  build: { ssr: 'sathsawari.jsx', write: false, copyPublicDir: false },
})
const modulePath = pathToFileURL('scripts/.render-' + process.pid + '.mjs')
await writeFile(modulePath, output.find(item => item.isEntry).code)
try {
  const { default: Website } = await import(modulePath)
  for (const route of ['', 'rides', 'services']) {
    const path = route ? 'dist/' + route + '/index.html' : 'dist/index.html'
    const html = await readFile(path, 'utf8')
    const prefix = route ? '../' : './'
    const markup = renderToString(createElement(Website, {route}))
      .replaceAll('"/assets/', '"' + prefix + 'assets/')
    const result = html.replace(/<div id="root">[\s\S]*?<\/div>/, () => '<div id="root">' + markup + '</div>')
    await writeFile(path, result)
  }
} finally {
  await unlink(modulePath)
}
