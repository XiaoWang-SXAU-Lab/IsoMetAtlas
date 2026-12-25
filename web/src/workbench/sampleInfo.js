// Pure helpers for the batch sample-information wizard: filename inference,
// CSV/TSV sample-info import, arbitrary custom columns, and template export.

export const ROLE_OPTIONS = ['qc', 'blank', 'mock', 'label', 'standard', 'unknown']

const ROLE_ALIASES = {
  qc: 'qc', quality: 'qc', pool: 'qc', qc_sample: 'qc',
  blank: 'blank', bk: 'blank', blank_sample: 'blank',
  mock: 'mock', c12: 'mock', '12c': 'mock', light: 'mock', unlabeled: 'mock',
  label: 'label', c13: 'label', '13c': 'label', heavy: 'label', labeled: 'label',
  standard: 'standard', std: 'standard', ref: 'standard',
  unknown: 'unknown', '': 'unknown',
}

const HEADER_ALIASES = {
  sample_id: ['sample_id', 'sample', 'sampleid', 'sample id', 'sample_name', 'sample name', 'file', 'filename', 'file_name', 'file name', 'mzml', 'mzml_file', 'raw_file', 'name'],
  role: ['role', 'sample_role', 'sample role', 'sample_type', 'sample type', 'type'],
  polarity: ['polarity', 'mode', 'ion_mode', 'ion mode', 'polarity_mode'],
  normalized_id: ['normalized_id', 'normalized id', 'normalized', 'normalized_name', 'normalized name', 'short_name', 'short name'],
  group: ['group', 'group_name', 'group name', 'sample_group', 'sample group', 'condition', 'class'],
  injection_order: ['injection_order', 'injection order', 'injectionorder', 'inj_order', 'inj order', 'injection', 'order', 'run_order', 'run order', 'sequence', 'injection_no'],
  batch: ['batch', 'batch_id', 'batch id', 'batch_name', 'batch name'],
  reference: ['reference', 'is_reference', 'is reference', 'reference_sample', 'reference sample', 'is_ref'],
}

const HEADER_LOOKUP = {}
for (const [key, aliases] of Object.entries(HEADER_ALIASES)) {
  for (const alias of aliases) HEADER_LOOKUP[alias] = key
}

export function sampleStem(filename) {
  const base = String(filename || '').split(/[\\/]/).pop() || ''
  return base.replace(/\.[^.]+$/, '').trim()
}

export function normalizeRoleValue(value) {
  const raw = String(value ?? '').trim().toLowerCase().replace(/[\s-]+/g, '_')
  return ROLE_ALIASES[raw] || 'unknown'
}

export function defaultGroupForRole(role) {
  return ({ blank: 'Blank', qc: 'QC', mock: 'Mock', label: 'Label', standard: 'Standard' })[role] || 'Unknown'
}

export function inferRoleFromFilename(filename) {
  const name = String(filename || '').toLowerCase()
  if (/(^|[_\-. ])(qc|pool)([_\-. \d]|$)/.test(name)) return 'qc'
  if (/(^|[_\-. ])(blank|bk)([_\-. \d]|$)/.test(name)) return 'blank'
  if (/(^|[_\-. ])(mock|c12|12c)([_\-. \d]|$)/.test(name)) return 'mock'
  if (/(^|[_\-. ])(label|c13|13c|heavy)([_\-. \d]|$)/.test(name)) return 'label'
  if (/(^|[_\-. ])(std|standard)([_\-. \d]|$)/.test(name)) return 'standard'
  return 'unknown'
}

export function inferPolarityFromFilename(filename) {
  const name = String(filename || '').toLowerCase()
  if (/(^|[_\-. ])(pos|positive|esi\+)([_\-. \d]|$)/.test(name)) return 'pos'
  if (/(^|[_\-. ])(neg|negative|esi-)([_\-. \d]|$)/.test(name)) return 'neg'
  return 'neg'
}

export function normalizePolarityValue(value) {
  const raw = String(value ?? '').trim().toLowerCase()
  if (!raw) return ''
  if (['neg', 'negative', 'neg_mode', 'negative mode', 'negative ion', '-', 'esi-'].includes(raw)) return 'neg'
  if (['pos', 'positive', 'pos_mode', 'positive mode', 'positive ion', '+', 'esi+'].includes(raw)) return 'pos'
  return ''
}

function parseTruthy(value) {
  const raw = String(value ?? '').trim().toLowerCase()
  return ['yes', 'y', 'true', '1', 'x', 'ref', 'reference', '√', '是', 'yes '].includes(raw)
}

function detectDelimiter(text) {
  const firstLine = String(text || '').split(/\r?\n/).find((line) => line.trim() !== '') || ''
  let tabs = 0
  let commas = 0
  let semis = 0
  let inQuotes = false
  for (const ch of firstLine) {
    if (ch === '"') inQuotes = !inQuotes
    else if (!inQuotes) {
      if (ch === '\t') tabs++
      else if (ch === ',') commas++
      else if (ch === ';') semis++
    }
  }
  if (tabs > 0 && tabs >= commas && tabs >= semis) return '\t'
  if (semis > commas && semis > tabs) return ';'
  return ','
}

export function parseDelimited(text, delimiter) {
  const source = String(text || '').replace(/^\ufeff/, '')
  const rows = []
  let row = []
  let field = ''
  let inQuotes = false
  for (let i = 0; i < source.length; i++) {
    const ch = source[i]
    if (inQuotes) {
      if (ch === '"') {
        if (source[i + 1] === '"') {
          field += '"'
          i++
        } else {
          inQuotes = false
        }
      } else {
        field += ch
      }
      continue
    }
    if (ch === '"' && field === '') {
      inQuotes = true
    } else if (ch === delimiter) {
      row.push(field)
      field = ''
    } else if (ch === '\n' || ch === '\r') {
      if (ch === '\r' && source[i + 1] === '\n') i++
      row.push(field)
      field = ''
      if (row.some((cell) => String(cell).trim() !== '')) rows.push(row)
      row = []
    } else {
      field += ch
    }
  }
  if (field !== '' || row.length) {
    row.push(field)
    if (row.some((cell) => String(cell).trim() !== '')) rows.push(row)
  }
  return rows
}

export function parseSampleInfoTable(text) {
  const delimiter = detectDelimiter(text)
  const table = parseDelimited(text, delimiter)
  if (!table.length) return { rows: [], extraColumns: [], warnings: ['The sample info file is empty.'], delimiter }
  const headerRow = table[0].map((cell) => String(cell || '').trim())
  const columns = [] // { index, key, name }
  const extraColumns = []
  const seenExtra = new Set()
  headerRow.forEach((header, index) => {
    if (!header) return
    const lookup = header.toLowerCase().replace(/\s+/g, ' ').trim()
    const key = HEADER_LOOKUP[lookup] || HEADER_LOOKUP[lookup.replace(/\s+/g, '_')]
    if (key) {
      if (!columns.some((col) => col.key === key)) columns.push({ index, key, name: header })
    } else if (!seenExtra.has(header)) {
      seenExtra.add(header)
      extraColumns.push(header)
      columns.push({ index, key: `extra:${header}`, name: header })
    }
  })
  if (!columns.some((col) => col.key === 'sample_id')) {
    return { rows: [], extraColumns: [], delimiter, warnings: ['No sample identifier column found. Include a sample_id, sample, or filename column.'] }
  }
  const warnings = []
  const rows = []
  for (const cells of table.slice(1)) {
    const raw = {}
    for (const col of columns) raw[col.key] = String(cells[col.index] ?? '').trim()
    const rawSample = raw.sample_id || ''
    if (!rawSample) continue
    const sampleId = sampleStem(rawSample)
    const role = normalizeRoleValue(raw.role)
    const polarity = normalizePolarityValue(raw.polarity)
    if (raw.polarity && !polarity) warnings.push(`${sampleId}: unrecognized polarity "${raw.polarity}" ignored.`)
    let injectionOrder = ''
    if (raw.injection_order !== undefined && raw.injection_order !== '') {
      const parsed = Number(raw.injection_order)
      if (Number.isInteger(parsed) && parsed >= 0) injectionOrder = parsed || ''
      else warnings.push(`${sampleId}: invalid injection_order "${raw.injection_order}" ignored.`)
    }
    const metadata = {}
    for (const column of extraColumns) {
      const value = raw[`extra:${column}`]
      if (value) metadata[column] = value
    }
    rows.push({
      sample_id: sampleId,
      role,
      polarity,
      normalized_id: raw.normalized_id || '',
      group: raw.group || '',
      injection_order: injectionOrder,
      batch: raw.batch || '',
      reference: parseTruthy(raw.reference),
      metadata,
    })
  }
  return { rows, extraColumns, warnings, delimiter }
}

function lookupKey(value) {
  return sampleStem(String(value || '')).trim().toLowerCase()
}

export function applySampleInfoToDraft(draftRows, parsed) {
  const lookup = new Map()
  for (const row of draftRows) {
    lookup.set(lookupKey(row.sample_id), row)
    lookup.set(String(row.sample_id || '').trim().toLowerCase(), row)
  }
  let matched = 0
  const unmatchedRows = []
  let referenceId = ''
  for (const info of parsed.rows || []) {
    const target = lookup.get(lookupKey(info.sample_id))
    if (!target) {
      unmatchedRows.push(info.sample_id)
      continue
    }
    matched++
    if (info.role && info.role !== 'unknown') target.role = info.role
    else if (info.role === 'unknown' && !target.role) target.role = 'unknown'
    if (info.polarity) target.polarity = info.polarity
    if (info.normalized_id) target.normalized_id = info.normalized_id
    if (info.group) target.group = info.group
    if (info.injection_order !== '' && info.injection_order !== undefined) target.injection_order = info.injection_order
    if (info.batch) target.batch = info.batch
    if (info.reference) referenceId = target.sample_id
    if (!target.metadata || typeof target.metadata !== 'object') target.metadata = {}
    for (const [key, value] of Object.entries(info.metadata || {})) {
      if (value !== '') target.metadata[key] = value
    }
  }
  return { matched, unmatchedRows, extraColumns: parsed.extraColumns || [], referenceId }
}

function csvCell(value) {
  const text = value === null || value === undefined ? '' : String(value)
  if (/[",\n\r]/.test(text)) return `"${text.replace(/"/g, '""')}"`
  return text
}

export function buildSampleInfoTemplate(rows, extraColumns = [], referenceSample = '') {
  const columns = ['sample_id', 'role', 'polarity', 'normalized_id', 'group', 'injection_order', 'batch', 'reference', ...extraColumns]
  const lines = [columns.map(csvCell).join(',')]
  for (const row of rows || []) {
    const cells = [
      row.sample_id,
      row.role || 'unknown',
      row.polarity || 'neg',
      row.normalized_id || row.sample_id,
      row.group || '',
      row.injection_order ?? '',
      row.batch || '',
      row.sample_id === referenceSample ? 'yes' : '',
      ...extraColumns.map((column) => row.metadata?.[column] || ''),
    ]
    lines.push(cells.map(csvCell).join(','))
  }
  return `${lines.join('\n')}\n`
}
