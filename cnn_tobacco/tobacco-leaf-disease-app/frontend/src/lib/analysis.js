/**
 * Penerjemah response /api/predict menjadi bentuk yang dipakai UI.
 *
 * Aturan penting:
 *  - Tidak ada angka yang dikarang. Semua nilai berasal dari response backend.
 *  - Top-N dibangun dari field `probabilities` yang MEMANG dikirim backend
 *    (array 6 nilai, urutannya = urutan kelas model). Kalau field itu tidak
 *    ada, daftar Top-N kosong dan UI menyembunyikan bagian tersebut.
 *  - Status hasil memakai `status` dan `confidence_level` dari backend, bukan
 *    ambang batas baru buatan frontend.
 */
import { MODEL_CLASSES, fallbackLabel } from './classes';

/**
 * Top-N prediksi dari array probabilitas backend.
 * @param {number[]|undefined} probabilities
 * @param {(className: string) => string} [displayNameOf] penerjemah nama tampilan dari data kelas
 * @param {number} [limit]
 */
export function topPredictions(probabilities, displayNameOf, limit = 3) {
  if (!Array.isArray(probabilities) || probabilities.length === 0) return [];

  return probabilities
    .map((value, index) => {
      const className = MODEL_CLASSES[index]?.name ?? `index_${index}`;
      const resolved = displayNameOf?.(className);
      return {
        index,
        className,
        label: resolved || fallbackLabel(className),
        value: Number(value) || 0
      };
    })
    .sort((a, b) => b.value - a.value)
    .slice(0, limit);
}

/**
 * Status hasil untuk UI.
 *
 * Backend BELUM punya mekanisme open-set unknown/reject. Keyakinan rendah
 * hanya berarti model kurang yakin, bukan bukti bahwa gambar berada di luar
 * enam kelas, sehingga low_confidence dipetakan ke review_required.
 *
 *   result_status / analysis_status eksplisit -> dipakai apa adanya
 *   status = low_confidence                   -> review_required
 *   prediction = "unknown" (tanpa low_confidence) -> unknown
 *   confidence_level = high                   -> high_confidence
 *   confidence_level = medium | low           -> review_required
 *
 * CATATAN URUTAN: pada implementasi backend sekarang, response low_confidence
 * mengirim `status: "low_confidence"` DAN `prediction: "unknown"` sekaligus.
 * Karena itu pemeriksaan low_confidence harus didahulukan; kalau tidak, hasil
 * keyakinan rendah akan salah terbaca sebagai penolakan open-set. Cabang
 * `prediction === 'unknown'` disiapkan untuk mekanisme reject sebenarnya di
 * Backend Phase 2, yang akan mengirim unknown TANPA status low_confidence.
 */
export function resultStatus(result) {
  if (!result) return 'unknown';

  const direct = result.result_status || result.analysis_status;
  if (direct === 'high_confidence' || direct === 'review_required' || direct === 'unknown') {
    return direct;
  }

  if (result.status === 'low_confidence') return 'review_required';
  if (result.prediction === 'unknown') return 'unknown';
  if (result.confidence_level === 'high') return 'high_confidence';
  if (result.confidence_level === 'medium' || result.confidence_level === 'low') {
    return 'review_required';
  }
  return 'review_required';
}

// Dipakai lewat statusMeta(); tidak perlu diekspor sendiri.
const STATUS_META = Object.freeze({
  high_confidence: { label: 'Keyakinan Tinggi', tone: 'high' },
  review_required: { label: 'Perlu Verifikasi', tone: 'review' },
  unknown: { label: 'Tidak Dapat Dipastikan', tone: 'unknown' }
});

export function statusMeta(status) {
  return STATUS_META[status] ?? STATUS_META.review_required;
}

/**
 * Apakah response membawa identitas kelas.
 *
 * Response keyakinan rendah dari backend tidak menyertakan display_name,
 * deskripsi, gejala, maupun daftar obat, jadi UI perlu membedakannya dari
 * hasil bernama biasa.
 */
export function hasClassInfo(result) {
  return Boolean(result?.prediction) && result.prediction !== 'unknown';
}

/**
 * Rekomendasi penanganan hanya disembunyikan untuk penolakan open-set yang
 * sebenarnya. Hasil keyakinan rendah tetap boleh menampilkan informasi
 * penanganan, tetapi wajib disertai peringatan verifikasi.
 */
export function canShowTreatment(result) {
  return resultStatus(result) !== 'unknown';
}

/** Peringatan untuk hasil yang keyakinannya belum tinggi. */
export const LOW_CONFIDENCE_WARNING =
  'Hasil memiliki tingkat keyakinan rendah dan perlu diverifikasi sebelum informasi penanganan dijadikan acuan.';

/**
 * Status untuk baris riwayat.
 *
 * Tabel prediction_history hanya menyimpan confidence_level, tanpa penanda
 * open-set maupun hasil verifikasi, jadi pemetaannya sengaja dibatasi pada
 * dua nilai yang benar-benar bisa disimpulkan dari data tersimpan.
 */
export function historyStatus(item) {
  return item?.confidence_level === 'high' ? 'high_confidence' : 'review_required';
}

/** Tingkat keyakinan untuk mewarnai meter, mengikuti confidence_level backend. */
export function meterTone(result) {
  const status = resultStatus(result);
  if (status === 'high_confidence') return '';
  if (status === 'unknown') return 'low';
  return 'warn';
}
