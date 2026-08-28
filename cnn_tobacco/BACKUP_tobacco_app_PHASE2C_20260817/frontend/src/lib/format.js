const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des'];

const numberFormatter = new Intl.NumberFormat('id-ID');

// Tanggal dari backend selalu berformat YYYY-MM-DD, jadi dipecah manual
// supaya hasilnya tidak ikut berubah mengikuti locale browser.
function parts(value) {
  return String(value ?? '').slice(0, 10).split('-');
}

export function formatShortDate(value) {
  const [, month, day] = parts(value);
  if (!day) return String(value ?? '');
  return `${Number(day)} ${MONTHS[Number(month) - 1] ?? ''}`.trim();
}

export function formatLongDate(value) {
  const [year, month, day] = parts(value);
  if (!day) return String(value ?? '');
  return `${Number(day)} ${MONTHS[Number(month) - 1] ?? ''} ${year}`.trim();
}

export function formatNumber(value) {
  return numberFormatter.format(Number(value) || 0);
}

export function formatPercent(value, digits = 1) {
  return `${((Number(value) || 0) * 100).toFixed(digits).replace('.', ',')}%`;
}

// prediction_history.created_at disimpan sebagai RFC3339 UTC. Riwayat perlu
// tanggal DAN jam waktu lokal petani, jadi di sini benar-benar di-parse
// sebagai timestamp, bukan dipotong seperti tanggal analytics.
//
// Hasilnya selalu mengikuti zona waktu perangkat pengguna (Date lokal), jadi
// UI TIDAK BOLEH menambahkan label zona waktu tetap seperti "WIB": perangkat
// di zona lain akan menampilkan jam yang benar tetapi labelnya jadi salah.
function toDate(value) {
  if (!value) return null;
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? null : date;
}

export function formatDate(value) {
  const date = toDate(value);
  if (!date) return String(value ?? '');
  return `${date.getDate()} ${MONTHS[date.getMonth()]} ${date.getFullYear()}`;
}

export function formatTime(value) {
  const date = toDate(value);
  if (!date) return '';
  const hours = String(date.getHours()).padStart(2, '0');
  const minutes = String(date.getMinutes()).padStart(2, '0');
  return `${hours}.${minutes}`;
}

export function formatDateTime(value) {
  const date = toDate(value);
  if (!date) return String(value ?? '');
  return `${formatDate(value)}, ${formatTime(value)}`;
}

/** YYYY-MM-DD waktu lokal, dipakai untuk membandingkan dengan input filter tanggal. */
export function toLocalDateKey(value) {
  const date = toDate(value);
  if (!date) return '';
  const month = String(date.getMonth() + 1).padStart(2, '0');
  const day = String(date.getDate()).padStart(2, '0');
  return `${date.getFullYear()}-${month}-${day}`;
}

/** Placeholder seragam untuk data yang belum dikirim backend. */
export const NOT_AVAILABLE = 'Belum tersedia';

export function orNotAvailable(value) {
  if (value === null || value === undefined) return NOT_AVAILABLE;
  const text = String(value).trim();
  return text === '' ? NOT_AVAILABLE : text;
}
