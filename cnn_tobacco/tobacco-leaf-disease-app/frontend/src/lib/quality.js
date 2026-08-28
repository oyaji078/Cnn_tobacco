/**
 * Pemeriksaan kualitas foto.
 *
 * Dua lapis:
 *
 *  1. Validasi berkas di sisi klien (tipe dan ukuran), mengikuti batas backend
 *     MAX_UPLOAD_MB dan storage.ValidateExtension.
 *  2. Pemeriksaan isi gambar oleh backend lewat POST /api/predict/quality-check.
 *     Yang benar-benar diukur: resolusi, kecerahan, kontras, ketajaman, serta
 *     proporsi piksel gelap dan terang.
 *
 * Yang TIDAK diperiksa: keberadaan daun, dominasi daun, dan jarak pengambilan.
 * Backend belum punya detektor objek, jadi UI tidak boleh menyatakan apa pun
 * tentang hal tersebut.
 */

import { requestQualityCheck } from './api';

// Batas ini mengikuti MAX_UPLOAD_MB backend; dipakai validateUploadSize().
const MAX_UPLOAD_MB = 5;
const ACCEPTED_TYPES = ['image/jpeg', 'image/png', 'image/webp'];
const ACCEPTED_EXTENSIONS = ['.jpg', '.jpeg', '.png', '.webp'];

/**
 * Pesan untuk tiap alasan penolakan yang benar-benar dapat dihasilkan backend.
 *
 * Alasan yang berkaitan dengan keberadaan atau jarak daun sengaja tidak ada di
 * sini, karena backend belum memiliki detektor untuk itu.
 */
const QUALITY_MESSAGES = Object.freeze({
  blur: 'Gambar terlalu blur. Silakan mengambil foto ulang.',
  too_dark: 'Foto terlalu gelap. Silakan ambil gambar dengan pencahayaan yang lebih baik.',
  overexposed: 'Foto terlalu terang. Hindari cahaya langsung yang berlebihan.',
  resolution_too_low: 'Resolusi foto terlalu rendah. Silakan mengambil foto dengan kualitas lebih tinggi.',
  invalid_image: 'File tidak dapat dibaca sebagai gambar.'
});

function qualityMessage(reason) {
  return QUALITY_MESSAGES[reason] ?? 'Foto belum dapat dianalisis. Silakan mengambil foto ulang.';
}

/**
 * Validasi berkas sebelum dikirim. Murni pemeriksaan file, bukan analisis isi
 * gambar.
 * @returns {{ ok: boolean, message?: string }}
 */
export function validateFile(file) {
  if (!file) {
    return { ok: false, message: 'Belum ada foto yang dipilih.' };
  }

  const name = (file.name || '').toLowerCase();
  const extensionOk = ACCEPTED_EXTENSIONS.some((extension) => name.endsWith(extension));
  const typeOk = !file.type || ACCEPTED_TYPES.includes(file.type);

  if (!typeOk || (name.includes('.') && !extensionOk)) {
    return {
      ok: false,
      message: 'Format gambar tidak didukung. Gunakan file JPG, PNG, atau WEBP.'
    };
  }

  // Ukuran TIDAK diperiksa di sini. Foto kamera HP rutin melebihi batas
  // server, dan menolaknya sejak awal berarti pengguna gagal sebelum mencoba.
  // Foto diperkecil otomatis sebelum dikirim (lihat lib/image.js), lalu
  // ukurannya diperiksa setelah penyiapan itu.
  return { ok: true };
}

/** Pemeriksaan ukuran akhir, dipanggil setelah foto diperkecil. */
export function validateUploadSize(file) {
  if (file && file.size > MAX_UPLOAD_MB * 1024 * 1024) {
    return {
      ok: false,
      message:
        `Ukuran foto masih melebihi ${MAX_UPLOAD_MB} MB setelah diperkecil. ` +
        'Coba ambil foto ulang dengan pengaturan resolusi kamera yang lebih rendah.'
    };
  }
  return { ok: true };
}

/**
 * Pemeriksaan isi gambar oleh backend.
 *
 * Response backend sudah berbentuk { supported, ok, reason, message, metrics,
 * checks }. Kalau pemeriksaan dimatikan di server, `supported` bernilai false
 * dan alur analisis lanjut tanpa menampilkan klaim apa pun.
 *
 * Kegagalan jaringan di sini sengaja TIDAK menggagalkan analisis: pemeriksaan
 * kualitas adalah lapisan bantu, dan /api/predict tetap punya gerbang kualitas
 * yang sama di sisi server.
 *
 * @returns {Promise<{ supported: boolean, ok: boolean, reason?: string, message?: string, metrics?: object, checks?: object }>}
 */
export async function checkImageQuality(file) {
  try {
    const result = await requestQualityCheck(file);
    if (!result || typeof result.ok !== 'boolean') {
      return { supported: false, ok: true };
    }
    return result;
  } catch {
    return { supported: false, ok: true };
  }
}

/** Pesan siap tampil untuk hasil pemeriksaan yang gagal. */
export function qualityErrorMessage(result) {
  return result?.message || qualityMessage(result?.reason);
}

/**
 * Langkah "Memeriksa kualitas foto" ditampilkan karena backend memang
 * menjalankan pemeriksaan. Kalau server mematikannya, hasil pemeriksaan
 * mengembalikan supported: false dan langkah itu tidak menghasilkan klaim apa pun.
 */
export const qualityValidationEnabled = true;
