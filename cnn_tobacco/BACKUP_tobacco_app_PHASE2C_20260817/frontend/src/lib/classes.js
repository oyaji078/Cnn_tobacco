/**
 * Mapping kelas model - FINAL dan TIDAK BOLEH DIUBAH DARI UI.
 *
 * Urutan array ini menentukan index output softmax model ONNX dan harus sama
 * persis dengan:
 *   - backend-go/internal/disease/disease.go       -> disease.Classes
 *   - training-python/configs/train_config.yaml    -> model.classes
 *   - backend-go/migrations/003_six_class_model.sql (id = index + 1)
 *
 *   0 = brown_spot   1 = cmv       2 = frog_eye
 *   3 = healthy      4 = tmv       5 = wildfire
 *
 * `label` di sini hanya dipakai sebagai cadangan ketika backend belum
 * mengirim display_name. Nama tampilan yang sebenarnya tetap datang dari
 * database lewat /api/diseases dan dapat diubah admin.
 */
export const MODEL_CLASSES = Object.freeze([
  Object.freeze({ index: 0, name: 'brown_spot', label: 'Brown Spot' }),
  Object.freeze({ index: 1, name: 'cmv', label: 'CMV' }),
  Object.freeze({ index: 2, name: 'frog_eye', label: 'Frog Eye' }),
  Object.freeze({ index: 3, name: 'healthy', label: 'Healthy' }),
  Object.freeze({ index: 4, name: 'tmv', label: 'TMV' }),
  Object.freeze({ index: 5, name: 'wildfire', label: 'Wildfire' })
]);

export const CLASS_COUNT = MODEL_CLASSES.length;

/** Nama kelas untuk index output model. */
export function classNameByIndex(index) {
  return MODEL_CLASSES[index]?.name ?? '';
}

/** Label cadangan; dipakai hanya kalau display_name backend kosong. */
export function fallbackLabel(className) {
  return MODEL_CLASSES.find((item) => item.name === className)?.label ?? className ?? '';
}

/** healthy bukan penyakit, jadi beberapa judul UI dibedakan. */
export function isHealthyClass(className) {
  return className === 'healthy';
}

/** Opsi label aktual untuk verifikasi admin (6 kelas + di luar 6 kelas). */
export const ACTUAL_LABEL_OPTIONS = Object.freeze([
  ...MODEL_CLASSES.map((item) => ({ value: item.name, label: item.label })),
  { value: 'out_of_scope', label: 'Di Luar 6 Kelas' }
]);
