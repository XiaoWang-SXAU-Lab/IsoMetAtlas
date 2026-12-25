const base = import.meta.env.VITE_API_BASE || ''

async function request(path, options = {}) {
  const isForm = typeof FormData !== 'undefined' && options.body instanceof FormData
  const headers = isForm
    ? { ...(options.headers || {}) }
    : { 'Content-Type': 'application/json', ...(options.headers || {}) }
  const res = await fetch(`${base}${path}`, {
    ...options,
    credentials: options.credentials || 'include',
    headers,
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

function queryString(params) {
  const query = new URLSearchParams()
  Object.entries(params || {}).forEach(([key, value]) => {
    if (value !== undefined && value !== null && value !== '') query.set(key, value)
  })
  const text = query.toString()
  return text ? `?${text}` : ''
}

export const api = {
  health: () => request('/api/health'),
  authStatus: () => request('/api/auth/status'),
  login: (token) =>
    request('/api/auth/login', { method: 'POST', body: JSON.stringify({ token }) }),
  logout: () => request('/api/auth/logout', { method: 'POST' }),
  listJobs: (params) => request(`/api/jobs${queryString(params)}`),
  getJob: (id) => request(`/api/jobs/${encodeURIComponent(id)}`),
  createJob: (payload) =>
    request('/api/jobs', { method: 'POST', body: JSON.stringify(payload) }),
  cancelJob: (id) =>
    request(`/api/jobs/${encodeURIComponent(id)}/cancel`, { method: 'POST' }),
  retryJob: (id) => request(`/api/jobs/${encodeURIComponent(id)}/retry`, { method: 'POST' }),
  artifacts: (id) => request(`/api/jobs/${encodeURIComponent(id)}/artifacts`),
  tables: (id) => request(`/api/jobs/${encodeURIComponent(id)}/tables`),
  table: (id, params) =>
    request(`/api/jobs/${encodeURIComponent(id)}/table${queryString(params)}`),
  log: (id) => request(`/api/jobs/${encodeURIComponent(id)}/log`),
  logUrl: (id) => `${base}/api/jobs/${encodeURIComponent(id)}/log`,

  listProjects: () => request('/api/projects'),
  createProject: (payload) =>
    request('/api/projects', { method: 'POST', body: JSON.stringify(payload) }),
  getProject: (id) => request(`/api/projects/${encodeURIComponent(id)}`),
  updateProject: (id, payload) =>
    request(`/api/projects/${encodeURIComponent(id)}`, {
      method: 'PATCH',
      body: JSON.stringify(payload),
    }),
  deleteProject: (id) =>
    request(`/api/projects/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  listSamples: (projectId) => request(`/api/projects/${encodeURIComponent(projectId)}/samples`),
  registerSample: (projectId, payload) =>
    request(`/api/projects/${encodeURIComponent(projectId)}/samples`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  uploadSample: (projectId, file, fields = {}) => {
    const form = new FormData()
    Object.entries(fields).forEach(([key, value]) => {
      if (value !== undefined && value !== null && String(value).trim() !== '') {
        form.append(key, String(value))
      }
    })
    form.append('file', file, file.name)
    return request(`/api/projects/${encodeURIComponent(projectId)}/samples/upload`, {
      method: 'POST',
      body: form,
    })
  },
  updateSample: (projectId, sampleId, payload) =>
    request(
      `/api/projects/${encodeURIComponent(projectId)}/samples/${encodeURIComponent(sampleId)}`,
      { method: 'PATCH', body: JSON.stringify(payload) },
    ),
  batchUpdateSamples: (projectId, updates) =>
    request(`/api/projects/${encodeURIComponent(projectId)}/samples`, {
      method: 'PATCH',
      body: JSON.stringify({ updates }),
    }),
  deleteSample: (projectId, sampleId) =>
    request(
      `/api/projects/${encodeURIComponent(projectId)}/samples/${encodeURIComponent(sampleId)}`,
      { method: 'DELETE' },
    ),
  listRuns: (projectId) => request(`/api/projects/${encodeURIComponent(projectId)}/runs`),
  listAllRuns: (projectId) => request(`/api/runs${queryString({ project_id: projectId })}`),
  createRun: (projectId, payload) =>
    request(`/api/projects/${encodeURIComponent(projectId)}/runs`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  getRun: (id) => request(`/api/runs/${encodeURIComponent(id)}`),
  cancelRun: (id) => request(`/api/runs/${encodeURIComponent(id)}/cancel`, { method: 'POST' }),
  deleteRun: (id) => request(`/api/runs/${encodeURIComponent(id)}`, { method: 'DELETE' }),
  retryRun: (id) => request(`/api/runs/${encodeURIComponent(id)}/retry`, { method: 'POST' }),
  runJobs: (id) => request(`/api/runs/${encodeURIComponent(id)}/jobs`),
  getRunResults: (id) => request(`/api/runs/${encodeURIComponent(id)}/results`),
  getRunAnnotation: (id, params) =>
    request(`/api/runs/${encodeURIComponent(id)}/annotation${queryString(params)}`),
  getAnnotationCandidate: (id, params) =>
    request(`/api/runs/${encodeURIComponent(id)}/annotation/candidate${queryString(params)}`),
  getRunNetwork: (id, params) =>
    request(`/api/runs/${encodeURIComponent(id)}/network${queryString(params)}`),
  getRunPathway: (id, params) =>
    request(`/api/runs/${encodeURIComponent(id)}/pathway${queryString(params)}`),
  getRunFeatureOverview: (id, params) =>
    request(`/api/runs/${encodeURIComponent(id)}/feature-overview${queryString(params)}`),
  getRunQC: (id) => request(`/api/runs/${encodeURIComponent(id)}/qc`),
  getQcFilterPreview: (id, params) =>
    request(`/api/runs/${encodeURIComponent(id)}/qc/filter-preview${queryString(params)}`),
  getRunPairing: (id, params) =>
    request(`/api/runs/${encodeURIComponent(id)}/pairing${queryString(params)}`),
  reviewPackUrl: (id) => `${base}/api/runs/${encodeURIComponent(id)}/review-pack`,
  getRunFeatures: (id, params) =>
    request(`/api/runs/${encodeURIComponent(id)}/features${queryString(params)}`),
  getRunFeatureDetail: (id, index, params) =>
    request(`/api/runs/${encodeURIComponent(id)}/features/${encodeURIComponent(index)}${queryString(params)}`),
  getWorkflow: (id) => request(`/api/runs/${encodeURIComponent(id)}/workflow`),
  getWorkflowAudit: (id) => request(`/api/runs/${encodeURIComponent(id)}/audit`),
  runWorkflowStep: (id, stepKey, payload = {}) =>
    request(`/api/runs/${encodeURIComponent(id)}/steps/${encodeURIComponent(stepKey)}/run`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  retryWorkflowStep: (id, stepKey, payload = {}) =>
    request(`/api/runs/${encodeURIComponent(id)}/steps/${encodeURIComponent(stepKey)}/retry`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  approveWorkflowStep: (id, stepKey, payload) =>
    request(`/api/runs/${encodeURIComponent(id)}/steps/${encodeURIComponent(stepKey)}/approve`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  requestWorkflowRevision: (id, stepKey, payload) =>
    request(`/api/runs/${encodeURIComponent(id)}/steps/${encodeURIComponent(stepKey)}/request-revision`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  reviseWorkflowStep: (id, payload) =>
    request(`/api/runs/${encodeURIComponent(id)}/revise`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  listLibraries: () => request('/api/libraries'),
  createLibraryMatch: (runId, payload) =>
    request(`/api/runs/${encodeURIComponent(runId)}/library-match`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  listLibraryCandidates: (runId, params) =>
    request(`/api/runs/${encodeURIComponent(runId)}/library-candidates${queryString(params)}`),
  listCuration: (runId, params) =>
    request(`/api/runs/${encodeURIComponent(runId)}/curation${queryString(params)}`),
  saveCuration: (runId, payload) =>
    request(`/api/runs/${encodeURIComponent(runId)}/curation`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  bulkSaveCuration: (runId, payload) =>
    request(`/api/runs/${encodeURIComponent(runId)}/curation/bulk`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  exportLibrary: (runId, payload) =>
    request(`/api/runs/${encodeURIComponent(runId)}/library-export`, {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  libraryExportUrl: (runId, exportId) =>
    `${base}/api/runs/${encodeURIComponent(runId)}/library-export/${encodeURIComponent(exportId)}/download`,

  listLibraryReleases: () => request('/api/library-releases'),
  listLibraryReleaseSources: () => request('/api/library-releases/sources'),
  createLibraryRelease: (payload) =>
    request('/api/library-releases', { method: 'POST', body: JSON.stringify(payload) }),
  libraryReleaseFileUrl: (releaseId, kind) => {
    const suffix = kind === 'entries' ? 'download' : kind === 'rt-model' ? 'rt-model' : 'manifest'
    return `${base}/api/library-releases/${encodeURIComponent(releaseId)}/${suffix}`
  },
}
