import { useEffect, useRef, useState } from 'react'
import { QRCodeSVG } from 'qrcode.react'
import { LuCopy, LuShare2, LuX } from 'react-icons/lu'

export default function ShareDialog({ item, t, closeLabel, dismiss }) {
  const dialog = useRef(null)
  const [copied,setCopied] = useState(false)
  useEffect(() => { dialog.current.showModal() }, [])
  async function copy() {
    try {
      await navigator.clipboard.writeText(item.url)
      setCopied(true)
    } catch {
      window.prompt(t.copy,item.url)
    }
  }
  async function share() {
    try {
      await navigator.share({title:item.title, url:item.url})
    } catch (error) {
      if (error.name !== 'AbortError') await copy()
    }
  }
  return <dialog ref={dialog} onClose={dismiss} aria-labelledby="share-heading"
    onClick={event => { if (event.target === dialog.current) dialog.current.close() }}>
    <div className="dialog-body share-body">
      <button className="close" aria-label={closeLabel} onClick={() => dialog.current.close()}><LuX /></button>
      <strong>{item.label}</strong>
      <h2 id="share-heading" dir="auto">{item.title}</h2>
      <QRCodeSVG value={item.url} size={252} level="M" marginSize={4} title={item.title} />
      <p>{t.scan}</p>
      <a href={item.url} dir="ltr">{item.url}</a>
      <div>
        <button className="find-ride" aria-live="polite" onClick={copy}><LuCopy />{copied ? t.copied : t.copy}</button>
        {navigator.share && <button className="find-ride" onClick={share}><LuShare2 />{t.share}</button>}
      </div>
    </div>
  </dialog>
}
