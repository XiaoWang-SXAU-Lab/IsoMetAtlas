// Small, dependency-free CSV / TSV helper for the browser-side sample sheet step.
export function parseDelimited(text) {
  const clean = String(text || '').replace(/^\uFEFF/, '')
  const lines = clean.split(/\r?\n/).filter((line) => line.trim() !== '')
  if (!lines.length) return { headers: [], rows: [] }
  const delimiter = lines[0].includes('\t') ? '\t' : ','
  const parseLine = (line) => {
    const cells = []
    let current = ''
    let inQuotes = false
    for (let i = 0; i < line.length; i += 1) {
      const char = line[i]
      if (inQuotes) {
        if (char === '"') {
          if (line[i + 1] === '"') {
            current += '"'
            i += 1
          } else {
            inQuotes = false
          }
        } else {
          current += char
        }
      } else if (char === '"') {
        inQuotes = true
      } else if (char === delimiter) {
        cells.push(current.trim())
        current = ''
      } else {
        current += char
      }
    }
    cells.push(current.trim())
    return cells
  }
  const rawHeaders = parseLine(lines[0])
  const headers = rawHeaders.map((h) => h.trim().replace(/\s+/g, '_').toLowerCase())
  const rows = lines.slice(1).map((line) => {
    const cells = parseLine(line)
    const row = {}
    headers.forEach((header, i) => {
      row[header] = cells[i] ?? ''
    })
    return row
  })
  return { headers, rows }
}

export async function readSampleSheetFile(file) {
  if (!file) throw new Error('No file selected')
  if (file.size > 8 * 1024 * 1024) throw new Error('Sample sheet is too large (max 8 MB)')
  if (!/\.(csv|tsv|txt)$/i.test(file.name)) {
    throw new Error('Use a CSV or TSV sample sheet (for example sample_info.csv)')
  }
  const text = await file.text()
  const parsed = parseDelimited(text)
  if (!parsed.rows.length) throw new Error('No data rows were found in the sample sheet')
  return { ...parsed, fileName: file.name }
}

const TEMPLATE = [
  'sample_id,file,group,role,tissue,replicate,polarity,injection',
  'QC_01,QC_01.mzML,QC,qc,pool,,negative,5',
  'C12-leaf-1,C12-leaf-1.mzML,C12,light,leaf,1,negative,6',
  'C13-leaf-1,C13-leaf-1.mzML,C13,heavy,leaf,1,negative,7',
].join('\n')

export function downloadSampleTemplate() {
  const blob = new Blob([TEMPLATE], { type: 'text/csv;charset=utf-8' })
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = 'isometatlas-sample-sheet-template.csv'
  document.body.appendChild(a)
  a.click()
  a.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 1000)
}
