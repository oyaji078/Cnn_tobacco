import { browser } from '$app/environment';

/**
 * Penyiapan foto sebelum diunggah.
 *
 * Kamera HP menghasilkan foto 4-8 MB, sedangkan batas unggah server 5 MB.
 * Foto sebesar itu juga lambat dikirim lewat jaringan lapangan. Karena itu
 * foto diperkecil lebih dulu di perangkat.
 *
 * Yang perlu dijaga:
 *
 *   - Orientasi EXIF harus ikut diterapkan. Kalau tidak, foto dari HP bisa
 *     tersimpan miring 90 derajat dan model melihat gambar yang berbeda dari
 *     yang dilihat pengguna.
 *   - Sisi terpanjang 1600 piksel masih jauh di atas kebutuhan model (224px)
 *     dan di atas ukuran kerja pemeriksaan ketajaman (512px), jadi tidak ada
 *     detail yang hilang untuk analisis.
 *   - Kalau apa pun gagal, berkas asli dikirim apa adanya. Memperkecil foto
 *     adalah pengoptimalan, bukan syarat.
 */

const MAX_EDGE = 1600;
const JPEG_QUALITY = 0.9;

// Foto di bawah ambang ini dibiarkan utuh: mengompresi ulang berkas kecil
// hanya menurunkan mutu tanpa manfaat.
const SKIP_BELOW_BYTES = 2 * 1024 * 1024;

/**
 * @param {File} file
 * @returns {Promise<File>} berkas siap unggah, atau berkas asli bila tidak perlu/gagal diperkecil
 */
export async function prepareImageForUpload(file) {
  if (!browser || !file) return file;
  if (file.size <= SKIP_BELOW_BYTES) return file;

  try {
    const source = await loadImage(file);
    const longestEdge = Math.max(source.width, source.height);
    if (!longestEdge) return file;

    const scale = Math.min(1, MAX_EDGE / longestEdge);
    const width = Math.max(1, Math.round(source.width * scale));
    const height = Math.max(1, Math.round(source.height * scale));

    const canvas = document.createElement('canvas');
    canvas.width = width;
    canvas.height = height;

    const context = canvas.getContext('2d');
    if (!context) return file;
    context.drawImage(source.image, 0, 0, width, height);

    const blob = await new Promise((resolve) => canvas.toBlob(resolve, 'image/jpeg', JPEG_QUALITY));
    source.release();

    // Kalau hasilnya justru tidak lebih kecil, tidak ada gunanya dipakai.
    if (!blob || blob.size >= file.size) return file;

    return new File([blob], renameToJpeg(file.name), {
      type: 'image/jpeg',
      lastModified: Date.now()
    });
  } catch {
    // Perangkat lama bisa saja tidak mendukung canvas/toBlob. Foto asli tetap
    // dikirim, dan server yang memutuskan diterima atau tidak.
    return file;
  }
}

/**
 * loadImage mengembalikan gambar yang orientasinya sudah benar.
 *
 * createImageBitmap dengan imageOrientation "from-image" menerapkan EXIF
 * secara eksplisit. Bila tidak tersedia, dipakai elemen <img> - browser modern
 * juga menerapkan orientasi EXIF pada elemen tersebut.
 */
async function loadImage(file) {
  if (typeof createImageBitmap === 'function') {
    try {
      const bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' });
      return {
        image: bitmap,
        width: bitmap.width,
        height: bitmap.height,
        release: () => bitmap.close?.()
      };
    } catch {
      // Sebagian browser menolak opsi imageOrientation; lanjut ke cara kedua.
    }
  }

  const url = URL.createObjectURL(file);
  try {
    const element = await new Promise((resolve, reject) => {
      const img = new Image();
      img.onload = () => resolve(img);
      img.onerror = () => reject(new Error('Gambar tidak dapat dibaca.'));
      img.src = url;
    });
    return {
      image: element,
      width: element.naturalWidth,
      height: element.naturalHeight,
      release: () => URL.revokeObjectURL(url)
    };
  } catch (err) {
    URL.revokeObjectURL(url);
    throw err;
  }
}

function renameToJpeg(name) {
  const base = (name || 'foto').replace(/\.[^./\\]+$/, '');
  return `${base || 'foto'}.jpg`;
}
