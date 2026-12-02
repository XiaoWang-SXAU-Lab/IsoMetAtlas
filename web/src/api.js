const base = import.meta.env.VITE_API_BASE || ''

async function request(path, options = {}) {
  const res = await fetch(`${base}${path}`, {
    headers: { 'Content-Type': 'application/json', ...(options.headers || {}) },
    ...options,
  })
  const text = await res.text()
  let body = null
  try {
    body = text ? JSON.parse(text) : null
  } catch {
    body = text
  }
  if (!res.ok) {
    const message = body && body.error ? body.error : res.statusText
    throw new Error(`${res.status}: ${message}`)
  }
  return body
}

export const api = {
  health: () => request('/api/health'),
  listJobs: () => request('/api/jobs'),
  getJob: (id) => request(`/api/jobs/${encodeURIComponent(id)}`),
  createJob: (payload) =>
    request('/api/jobs', { method: 'POST', body: JSON.stringify(payload) }),
  cancelJob: (id) =>
    request(`/api/jobs/${encodeURIComponent(id)}/cancel`, { method: 'POST' }),
  artifacts: (id) => request(`/api/jobs/${encodeURIComponent(id)}/artifacts`),
  tables: (id) => request(`/api/jobs/${encodeURIComponent(id)}/tables`),
  table: (id, params) => {
    const query = new URLSearchParams()
    Object.entries(params || {}).forEach(([key, value]) => {
      if (value !== undefined && value !== null && value !== '') query.set(key, value)
    })
    return request(`/api/jobs/${encodeURIComponent(id)}/table?${query.toString()}`)
  },
  log: (id) => request(`/api/jobs/${encodeURIComponent(id)}/log`),
  logUrl: (id) => `${base}/api/jobs/${encodeURIComponent(id)}/log`,
}
