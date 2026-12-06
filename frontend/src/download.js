import { api } from './api.js'

const readText = (blob) =>
  typeof blob.text === 'function'
    ? blob.text()
    : new Promise((resolve, reject) => {
        const reader = new FileReader()
        reader.onload = () => resolve(String(reader.result))
        reader.onerror = reject
        reader.readAsText(blob)
      })

// Downloads an Excel export. The API needs the login token, so the file is fetched with the shared
// client and handed to the browser as a blob (a plain link could not send the Authorization header).
export async function downloadExport(path, params, fallbackName) {
  let r
  try {
    r = await api.get(path, { params, responseType: 'blob' })
  } catch (err) {
    // With responseType "blob" an error body arrives as a Blob too; turn it back into the JSON the
    // rest of the app expects so errorMessage() can show the server's own text.
    const body = err?.response?.data
    if (typeof Blob !== 'undefined' && body instanceof Blob) {
      try {
        err.response.data = JSON.parse(await readText(body))
      } catch {
        /* not JSON; keep the generic message */
      }
    }
    throw err
  }
  const disposition = r.headers?.['content-disposition'] || ''
  const name = /filename="?([^";]+)"?/.exec(disposition)?.[1] || fallbackName
  const url = URL.createObjectURL(r.data)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  document.body.appendChild(a)
  a.click()
  a.remove()
  URL.revokeObjectURL(url)
}
