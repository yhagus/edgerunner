import type { Badge, ReportWords } from './report-language'
import type { ProgressMeasure } from './progress'
import type { CriterionEvent, MovementWords, OpenProblem, ScopeMovement } from './trend'

/** The Indonesian of a report, with the terms agreed for User Acceptance. */
const locale = 'id-ID'
const numbers = new Intl.NumberFormat(locale)
const number = (value: number) => numbers.format(value)

const success = (label: string): Badge => ({ label, color: 'success' })
const error = (label: string): Badge => ({ label, color: 'error' })
const warning = (label: string): Badge => ({ label, color: 'warning' })
const info = (label: string): Badge => ({ label, color: 'info' })
const neutral = (label: string): Badge => ({ label, color: 'neutral' })

const outcomes: ReportWords['badges']['outcomes'] = {
  changes_required: error('Perlu perbaikan'),
  reverification_required: warning('Perlu verifikasi ulang'),
  meets_expectations: success('Sesuai harapan'),
  unable_to_verify: warning('Tidak dapat diverifikasi'),
  in_review: info('Sedang ditinjau'),
  awaiting_verification: neutral('Menunggu verifikasi'),
}

type Subject = Pick<CriterionEvent, 'reference' | 'title' | 'criterionText' | 'mandatory'>

function criterionSentence(
  { reference, title, criterionText, mandatory }: Subject,
  happened: string,
): string {
  const optional = mandatory ? '' : ' (kriteria opsional)'
  return `${reference} ${title} ${happened}: “${criterionText}”${optional}.`
}

const breakages: Record<string, string> = {
  regression: 'berhenti berfungsi',
  new_expectation: 'belum memenuhi harapan baru',
  previously_undetected: 'ternyata tidak berfungsi, masalah yang belum diketahui sebelumnya',
}

function openProblemSentence(
  problem: Subject & Pick<OpenProblem, 'status' | 'regressions'>,
): string {
  const happened =
    problem.status === 'recurring_issue'
      ? `berhenti berfungsi lagi (sejauh ini ${number(problem.regressions)} kali)`
      : 'masih belum berfungsi'
  return criterionSentence(problem, happened)
}

function scopeChange({ agreementRevision, added, removed, revised }: ScopeMovement): string {
  const changes = Object.entries({ menambahkan: added, menghapus: removed, mengubah: revised })
    .filter(([, requirements]) => requirements.length > 0)
    .map(([verb, requirements]) => {
      const names = requirements.map(({ reference, title }) => `${reference} ${title}`)
      return `${verb} ${names.join(', ')}`
    })
  return `Revisi ${agreementRevision} ${changes.join('; ') || 'tidak mengubah kebutuhan apa pun'}.`
}

const movement: MovementWords = {
  sections: {
    scope: {
      title: 'Perubahan pada Cakupan yang Disepakati',
      empty: 'Tidak ada Perubahan Cakupan yang disetujui.',
    },
    broke: { title: 'Yang rusak', empty: 'Tidak ada kegagalan yang dikonfirmasi.' },
    restored: { title: 'Yang dipulihkan', empty: 'Tidak ada yang dipulihkan.' },
    withdrawn: { title: 'Bukti yang ditarik QA', empty: 'Tidak ada bukti yang ditarik.' },
    open: {
      title: 'Masih belum berfungsi pada akhir periode',
      empty: 'Tidak ada Regresi yang tersisa.',
    },
  },
  breakage: (event) => criterionSentence(event, breakages[event.kind] ?? 'gagal'),
  recovery: (event) => criterionSentence(event, 'berfungsi kembali'),
  withdrawn: (event) => criterionSentence(event, 'perlu diperiksa ulang'),
  problem: openProblemSentence,
  impact: (impact) => (impact ? `Dampaknya bagi bisnis: ${impact}` : undefined),
  withdrawalReason: (reason) => `Alasan: ${reason}. Ini bukan kegagalan yang terkonfirmasi.`,
  scopeChange,
}

function share({ count, percent }: ProgressMeasure, total: number): string {
  return `${number(count)} dari ${number(total)} (${number(percent ?? 0)}%)`
}

const omittedNames: Record<string, string> = {
  original_scope: 'cakupan awal',
  requirements: 'kebutuhan',
  criteria: 'kriteria penerimaan',
  areas: 'Area Bisnis',
  evidence: 'bukti terpilih',
}

export const indonesianReportWords: ReportWords = {
  locale,
  types: { progress: 'Laporan Kemajuan', acceptance: 'Laporan Penerimaan Pengguna' },
  templates: {
    executive_summary: 'Ringkasan Eksekutif',
    business_acceptance: 'Penerimaan Bisnis',
    detailed_verification: 'Verifikasi Terperinci',
  },
  commentary: {
    summary: 'Ringkasan',
    businessImpact: 'Dampak bisnis',
    risks: 'Risiko',
    nextActions: 'Tindakan selanjutnya',
  },
  measures: {
    delivered: 'Kemajuan Penyerahan',
    verified: 'Kemajuan Verifikasi',
    met: 'Kebutuhan yang Terpenuhi',
  },
  priorities: { essential: 'Esensial', important: 'Penting', desirable: 'Diinginkan' },
  responsibilities: {
    decision_maker: 'Pengambil Keputusan (wajib)',
    advisory_reviewer: 'Peninjau penasihat',
    business_reviewer: 'Peninjau Bisnis',
    delivery_representative: 'Perwakilan Penyerahan',
    business_representative: 'Perwakilan bisnis',
  },
  badges: {
    readiness: {
      ready: success('Siap'),
      ready_with_conditions: warning('Siap dengan syarat'),
      not_ready: error('Belum siap'),
      insufficient_evidence: neutral('Bukti belum cukup'),
    },
    reasons: {
      ...outcomes,
      no_mandatory_criterion: warning('Tidak ada kriteria wajib'),
      no_agreed_scope: neutral('Belum ada Cakupan yang Disepakati'),
    },
    decisions: {
      changes_required: error('Perlu perbaikan'),
      decision_deferred: warning('Keputusan ditunda'),
      awaiting_outstanding_decisions: neutral('Menunggu keputusan lainnya'),
      accepted_with_conditions: warning('Diterima dengan syarat'),
      accepted: success('Diterima'),
    },
    outcomes,
    criteria: {
      met: success('Terpenuhi'),
      failed: error('Gagal'),
      reverification_required: warning('Perlu verifikasi ulang'),
      blocked: warning('Terhambat'),
      in_review: info('Sedang ditinjau'),
      awaiting_verification: neutral('Menunggu verifikasi'),
    },
    results: {
      met: success('Terpenuhi'),
      failed: error('Gagal'),
      blocked: warning('Terhambat'),
      incomplete: neutral('Belum lengkap'),
    },
  },
  nextActions: {
    no_agreed_scope: 'Konfirmasi Cakupan yang Disepakati',
    no_mandatory_criterion: 'Sepakati kriteria wajib melalui Perubahan Cakupan',
    changes_required: 'Perbaiki yang gagal, lalu verifikasi ulang',
    reverification_required: 'Konfirmasi bukti baru untuk kriteria yang buktinya ditarik',
    unable_to_verify: 'Atasi yang menghambat pemeriksaan, lalu verifikasi kebutuhan',
    in_review: 'Selesaikan dan konfirmasi pemeriksaan',
    awaiting_verification: 'Verifikasi kriteria wajib',
  },
  movement,
  measureText: (measure, total) =>
    measure.percent === null ? 'Belum ada yang disepakati' : share(measure, total),
  measureMovement: (label, start, startTotal, end, endTotal) => {
    if (end.percent === null) return `${label}: belum ada yang disepakati.`
    const to = share(end, endTotal)
    if (start.percent === null) {
      return `${label} memulai periode tanpa kesepakatan, sekarang ${to}.`
    }
    if (start.count === end.count && startTotal === endTotal) return `${label} tetap ${to}.`
    const direction =
      end.percent > start.percent ? 'naik' : end.percent < start.percent ? 'turun' : 'tetap,'
    return `${label} ${direction} dari ${share(start, startTotal)} menjadi ${to}.`
  },
  scopeGrowth: (startTotal, endTotal) => {
    if (startTotal === endTotal) {
      return `Cakupan yang Disepakati tetap ${number(endTotal)} kebutuhan.`
    }
    const direction = endTotal > startTotal ? 'bertambah' : 'berkurang'
    return `Cakupan yang Disepakati ${direction} dari ${number(startTotal)} menjadi ${number(endTotal)} kebutuhan.`
  },
  omitted: (sections) => {
    if (sections.length === 0) return undefined
    const names = sections.map((section) => omittedNames[section] ?? section)
    const list = new Intl.ListFormat(locale).format(names)
    return `Disaring untuk pembaca ini: ${list} tidak ditampilkan. Angka-angka menghitung semuanya.`
  },
  text: {
    version: 'versi',
    phase: 'fase',
    deliveryOrder: 'Urutan Penyerahan',
    mainSequence: 'Utama',
    agreedScopeRevision: 'Cakupan yang Disepakati revisi',
    asRecordedOn: 'sesuai catatan pada',
    files: 'Tangkapan layar dan rekaman',
    scopeAndProgress: 'Cakupan dan kemajuan',
    comparedWithFirst: 'Dibandingkan dengan yang pertama kali disepakati.',
    changesTitle: 'Perubahan sejak laporan sebelumnya',
    noEarlierReport:
      'Tidak ada laporan sebelumnya sebagai pembanding, sehingga tidak ada perubahan yang ditampilkan.',
    since: 'Sejak',
    readinessTitle: 'Kesiapan Bisnis',
    essentialAtRisk: 'Kemampuan Esensial rusak atau perlu diperiksa',
    essentialAtRiskDetail: 'Persentase keseluruhan tidak menunjukkan risiko peluncuran ini.',
    everythingMet: 'Semua kebutuhan yang disepakati terpenuhi.',
    reasonsList: 'Alasan dan tindakan selanjutnya',
    next: 'Selanjutnya',
    problemsTitle: 'Masalah yang belum selesai',
    noProblems: 'Tidak ada Regresi yang tersisa.',
    recommendationTitle: 'Rekomendasi QA',
    noRecommendation: 'QA belum mencatat rekomendasi.',
    outdatedRecommendation: 'Dibuat berdasarkan keadaan catatan sebelumnya.',
    decisionTitle: 'Keputusan penerimaan',
    historicalFrom: 'Riwayat: penyerahan diselesaikan pada',
    historicalTo: 'Ini keputusan saat itu, bukan yang berfungsi sekarang.',
    noDecision: 'Belum ada Keputusan Penerimaan yang ditugaskan atau dicatat.',
    wholeReview: 'Seluruh tinjauan',
    decidedOn: 'pada',
    commitmentsTitle: 'Komitmen terbuka',
    noCommitments: 'Tidak ada komitmen yang tersisa.',
    owner: 'Penanggung jawab',
    due: 'tenggat',
    overdue: 'terlambat',
    currentReadinessTitle: 'Kesiapan kebutuhan ini saat ini',
    byLatestDelivery: 'Berdasarkan penyerahan terakhir',
    approvedChanges: 'Perubahan Cakupan yang disetujui',
    byArea: 'Per Area Bisnis',
    area: 'Area Bisnis',
    byPriority: 'Per prioritas',
    priority: 'Prioritas',
    currentScope: 'Cakupan saat ini',
    excluded: 'Tidak termasuk',
    originalScope: 'Cakupan awal',
    optional: 'opsional',
    evidenceTitle: 'Bukti terpilih',
    noEvidence: 'Tidak ada bukti yang dipilih.',
    observedOn: 'pada',
    stabilityTitle: 'Regresi dan kegagalan',
    outstanding: 'Belum teratasi',
    restored: 'Dipulihkan',
    recurring: 'Berulang',
    affectedEssential: 'Essential yang terdampak',
    superseded: 'Digantikan oleh',
    decisionSuperseded: 'keputusannya sudah digantikan',
    conflicts:
      'Penyerahan paralel pada satu Delivery Order tidak sepakat tentang kebutuhan berikut, sehingga tidak ada angka gabungan.',
  },
}
