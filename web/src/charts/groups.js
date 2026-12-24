// Shared group encoding across the sample-design, QC and pairing views.
// Teal = ¹²C, orange = ¹³C; ink/slate/violet stay reserved for design controls.
export const GROUP_COLORS = {
  C12: '#2563eb',
  C13: '#d97706',
  QC: '#254a8c',
  Blank: '#94a3b8',
  IS: '#7c3aed',
  Unassigned: '#f59e0b',
}

export const GROUP_ORDER = ['C12', 'C13', 'QC', 'Blank', 'IS', 'Unassigned']

export const GROUP_LABELS = {
  C12: '¹²C light',
  C13: '¹³C heavy',
  QC: 'Pooled QC',
  Blank: 'Process blank',
  IS: 'Internal standard',
  Unassigned: 'Unassigned',
}

export const GROUP_SHORT = {
  C12: '¹²C',
  C13: '¹³C',
  QC: 'QC',
  Blank: 'Blank',
  IS: 'IS',
  Unassigned: '—',
}

export const ROLE_COLORS = {
  seed: '#17305a',
  isotope: '#2563eb',
  adduct: '#d97706',
  isf: '#7c3aed',
  recurrent: '#3b82f6',
}

export const ROLE_LABELS = {
  seed: 'Seed feature',
  isotope: 'Isotope partner',
  adduct: 'Adduct / neutral mass',
  isf: 'In-source fragment',
  recurrent: 'Recurrent ion',
}
