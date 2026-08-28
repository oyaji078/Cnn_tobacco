import { writable } from 'svelte/store';

/**
 * Jembatan foto hasil kamera (/scan) ke halaman identifikasi (/predict).
 *
 * File objek tidak bisa dikirim lewat query string, jadi disimpan sementara di
 * memori. Store ini sengaja tidak menyimpan apa pun ke localStorage: foto
 * hanya perlu bertahan selama satu alur identifikasi.
 */
export const capturedPhoto = writable(null);

export function setCapturedPhoto(file) {
  capturedPhoto.set(file || null);
}

/** Ambil sekali pakai, lalu kosongkan supaya tidak terpakai ulang. */
export function takeCapturedPhoto() {
  let file = null;
  capturedPhoto.update((current) => {
    file = current;
    return null;
  });
  return file;
}

export function clearCapturedPhoto() {
  capturedPhoto.set(null);
}
