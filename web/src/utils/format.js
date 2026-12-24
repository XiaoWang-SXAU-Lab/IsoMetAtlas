export function fmtInt(value) {
  const number = Number(value)
  if (!Number.isFinite(number)) return '—'
  return Math.round(number).toLocaleString('en-US')
}

export function fmtNum(value, digits = 1) {
  const number = Number(value)
  if (!Number.isFinite(number)) return '—'
  return number.toLocaleString('en-US', {
    minimumFractionDigits: digits,
    maximumFractionDigits: digits,
  })
}

export function fmtCompact(value) {
  const number = Number(value)
  if (!Number.isFinite(number)) return '—'
  if (Math.abs(number) >= 1_000_000) return `${(number / 1_000_000).toFixed(2)}M`
  if (Math.abs(number) >= 10_000) return `${(number / 1_000).toFixed(1)}k`
  if (Math.abs(number) >= 1_000) return `${(number / 1_000).toFixed(1)}k`
  return String(number)
}

export function fmtSci(value, digits = 1) {
  const number = Number(value)
  if (!Number.isFinite(number)) return '—'
  if (number === 0) return '0'
  if (Math.abs(number) >= 0.001 && Math.abs(number) < 1000) {
    return number.toPrecision(3).replace(/0+$/, '').replace(/\.$/, '')
  }
  const [mantissa, exponent] = number.toExponential(digits).split('e')
  return `${mantissa}e${Number(exponent)}`
}

export function fmtSigned(value, digits = 1) {
  const number = Number(value)
  if (!Number.isFinite(number)) return '—'
  const abs = Math.abs(number).toFixed(digits)
  return `${number > 0 ? '+' : number < 0 ? '−' : ''}${abs}`
}

export function rangeFill(value, min, max) {
  const number = Number(value)
  const ratio = max === min ? 0 : (number - min) / (max - min)
  const clamped = Math.min(1, Math.max(0, Number.isFinite(ratio) ? ratio : 0))
  return { '--fill': `${(clamped * 100).toFixed(1)}%` }
}

export function formatTimeStamp(value) {
  if (!value) return '—'
  if (typeof value === 'string' && !Number.isFinite(Date.parse(value))) return value
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return String(value)
  return date.toLocaleTimeString('en-GB', { hour: '2-digit', minute: '2-digit' })
}

export function groupTone(group) {
  return (
    {
      Blank: 'muted',
      IS: 'violet',
      QC: 'navy',
      C12: 'teal',
      C13: 'orange',
      Unassigned: 'warning',
    }[group] || 'neutral'
  )
}

export function confidenceTone(confidence) {
  return (
    {
      High: 'teal',
      'High confidence': 'teal',
      Medium: 'gold',
      'Medium confidence': 'gold',
      Low: 'rose',
      'Weak evidence': 'rose',
      'Weak': 'rose',
      Unmatched: 'muted',
      Unresolved: 'muted',
    }[confidence] || 'neutral'
  )
}
