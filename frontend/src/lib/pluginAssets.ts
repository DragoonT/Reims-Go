const RE_SAFE_TOKEN = /^[a-f0-9]+$/
const RE_SAFE_PLUGIN_ID = /^[a-z0-9][a-z0-9._-]*$/
const RE_SAFE_ENTRY_SEG = /^[a-zA-Z0-9._@ -]+$/

/** Builds a same-origin URL for a validated packaged plugin asset. */
export function buildSafePluginAssetURL(assetToken: string, pluginId: string | undefined, entry: string | undefined): string | null {
  if (!assetToken || !RE_SAFE_TOKEN.test(assetToken)) return null
  if (!pluginId || !RE_SAFE_PLUGIN_ID.test(pluginId) || pluginId.includes('..')) return null
  const raw = (entry || 'index.html').trim().replace(/^\/+/, '')
  if (!raw || raw.includes('\\') || raw.includes('?') || raw.includes('#') || /^[a-zA-Z][a-zA-Z0-9+.-]*:/.test(raw)) return null
  const segs = raw.split('/')
  for (const seg of segs) {
    if (!seg || seg === '.' || seg === '..' || !RE_SAFE_ENTRY_SEG.test(seg)) return null
  }
  return `/plugin-assets/${encodeURIComponent(assetToken)}/${encodeURIComponent(pluginId)}/${segs.map(encodeURIComponent).join('/')}`
}
