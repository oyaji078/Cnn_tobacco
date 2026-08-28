import { browser } from '$app/environment';

export const API_BASE_URL = import.meta.env.VITE_API_BASE_URL || '';

const TOKEN_KEY = 'tobacco_admin_token';

export function assetUrl(path) {
  if (!path) return '';
  if (path.startsWith('http://') || path.startsWith('https://') || path.startsWith('blob:')) return path;
  return `${API_BASE_URL}${path}`;
}

/**
 * prediction_history.image_path disimpan sebagai path berkas milik server
 * (contoh Windows: `storage\uploaded_images\xxx.jpg`), sedangkan
 * visualization_path sudah berupa URL. Fungsi ini menyeragamkan keduanya
 * menjadi URL yang dilayani handler statis /storage/*.
 */
export function storageUrl(path) {
  if (!path) return '';
  const normalized = path.replace(/\\/g, '/').replace(/^\.\//, '');
  if (normalized.startsWith('http://') || normalized.startsWith('https://')) return normalized;
  return assetUrl(normalized.startsWith('/') ? normalized : `/${normalized}`);
}

// --------------------------------------------------------------------------
// Token sesi admin
// --------------------------------------------------------------------------

export function getToken() {
  if (!browser) return '';
  return localStorage.getItem(TOKEN_KEY) || '';
}

// Token hanya boleh diubah lewat login/logout dan penanganan sesi kedaluwarsa
// di modul ini, jadi keduanya sengaja tidak diekspor.
function setToken(token) {
  if (!browser) return;
  if (token) localStorage.setItem(TOKEN_KEY, token);
  else localStorage.removeItem(TOKEN_KEY);
}

function clearToken() {
  setToken('');
}

export class UnauthorizedError extends Error {
  constructor(message) {
    super(message || 'Sesi berakhir. Silakan login ulang.');
    this.name = 'UnauthorizedError';
  }
}

export class NetworkError extends Error {
  constructor() {
    super('Server tidak dapat dihubungi. Pastikan aplikasi backend sedang berjalan, lalu coba lagi.');
    this.name = 'NetworkError';
  }
}

// Semua kegagalan koneksi diseragamkan jadi NetworkError supaya halaman tidak
// pernah menampilkan pesan teknis mentah (TypeError: Failed to fetch) ke petani.
async function safeFetch(url, options) {
  try {
    return await fetch(url, options);
  } catch {
    throw new NetworkError();
  }
}

async function request(path, options = {}) {
  const response = await safeFetch(`${API_BASE_URL}${path}`, options);
  const data = await response.json().catch(() => ({}));
  if (!response.ok) {
    throw new Error(data.message || `Permintaan gagal diproses (kode ${response.status}).`);
  }
  return data;
}

// authRequest melampirkan token dan membuang token yang sudah tidak berlaku,
// supaya halaman admin bisa langsung mengarahkan pengguna ke /login.
async function authRequest(path, options = {}) {
  const token = getToken();
  const headers = { ...(options.headers || {}) };
  if (token) headers.Authorization = `Bearer ${token}`;

  const response = await safeFetch(`${API_BASE_URL}${path}`, { ...options, headers });
  const data = await response.json().catch(() => ({}));

  if (response.status === 401) {
    clearToken();
    throw new UnauthorizedError(data.message);
  }
  if (!response.ok) {
    throw new Error(data.message || `Permintaan gagal diproses (kode ${response.status}).`);
  }
  return data;
}

function jsonBody(payload) {
  return {
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(payload)
  };
}

// --------------------------------------------------------------------------
// Publik
// --------------------------------------------------------------------------

export function getHealth() {
  return request('/health');
}

export function getModelInfo() {
  return request('/api/model-info');
}

export function getDiseases() {
  return request('/api/diseases');
}

export function getDisease(className) {
  return request(`/api/diseases/${encodeURIComponent(className)}`);
}

// Backend menerima limit 1..200. Riwayat memakai batas atas supaya filter
// tanggal/kelas di frontend bekerja pada data selengkap yang tersedia.
export function getHistory(limit = 200) {
  return request(`/api/history?limit=${limit}`);
}

// Verifikasi hasil prediksi. Sejak Phase 2B endpoint ini memerlukan sesi
// admin: identitas pemverifikasi diambil backend dari token, bukan dari body.
export function submitFeedback({ predictionId, correctLabel, userNote, isValidatedByExpert }) {
  return authRequest('/api/feedback', {
    method: 'POST',
    ...jsonBody({
      prediction_id: predictionId,
      correct_label: correctLabel,
      user_note: userNote || '',
      // Dinyatakan eksplisit; backend memakai false sebagai default. Identitas
      // pemverifikasi TIDAK dikirim dari sini - backend mengambilnya dari token.
      is_validated_by_expert: Boolean(isValidatedByExpert)
    })
  });
}

// Foto ditolak gerbang kualitas backend. Dibedakan dari error biasa supaya
// halaman identifikasi bisa menampilkan state "foto belum dapat dianalisis",
// bukan state kegagalan server.
export class QualityRejectedError extends Error {
  constructor(payload) {
    super(payload?.message || 'Foto belum dapat dianalisis. Silakan mengambil foto ulang.');
    this.name = 'QualityRejectedError';
    this.reason = payload?.reason || '';
    this.quality = payload?.quality || null;
  }
}

export async function uploadPrediction(file) {
  const formData = new FormData();
  formData.append('image', file);

  const response = await safeFetch(`${API_BASE_URL}/api/predict`, {
    method: 'POST',
    body: formData
  });
  const data = await response.json().catch(() => ({}));

  if (response.status === 422 && data.status === 'quality_rejected') {
    throw new QualityRejectedError(data);
  }
  if (!response.ok) {
    throw new Error(data.message || `Permintaan gagal diproses (kode ${response.status}).`);
  }
  return data;
}

// Pemeriksaan kualitas foto sebelum inference. Backend memakai validator yang
// sama dengan gerbang kualitas di /api/predict.
export function requestQualityCheck(file) {
  const formData = new FormData();
  formData.append('image', file);
  return request('/api/predict/quality-check', {
    method: 'POST',
    body: formData
  });
}

// --------------------------------------------------------------------------
// Autentikasi
// --------------------------------------------------------------------------

export async function login(email, password) {
  const data = await request('/api/auth/login', {
    method: 'POST',
    ...jsonBody({ email, password })
  });
  setToken(data.token);
  return data.user;
}

export async function logout() {
  try {
    await authRequest('/api/admin/logout', { method: 'POST' });
  } catch {
    // Token mungkin sudah kedaluwarsa di server; yang penting sisi klien bersih.
  }
  clearToken();
}

export function getCurrentUser() {
  return authRequest('/api/admin/me');
}

export function changePassword(currentPassword, newPassword) {
  return authRequest('/api/admin/change-password', {
    method: 'POST',
    ...jsonBody({ current_password: currentPassword, new_password: newPassword })
  });
}

// --------------------------------------------------------------------------
// Admin
// --------------------------------------------------------------------------

export function getAdminStats() {
  return authRequest('/api/admin/stats');
}

// Riwayat prediksi lengkap dengan status verifikasi yang tersimpan di server.
export function getAdminPredictions(limit = 200) {
  return authRequest(`/api/admin/predictions?limit=${limit}`);
}

// Menghapus satu hasil identifikasi beserta verifikasi dan berkas fotonya.
// Tidak dapat dibatalkan.
export function deleteAdminPrediction(predictionId) {
  return authRequest(`/api/admin/predictions/${predictionId}`, { method: 'DELETE' });
}

// Evaluasi lapangan: dihitung backend dari feedback yang terverifikasi ahli.
export function getFieldMetrics() {
  return authRequest('/api/admin/model/field-metrics');
}

// URL unduhan ekspor. Dipakai sebagai href, jadi tokennya tidak ikut; unduhan
// dilakukan lewat fetch berautentikasi di halaman admin.
export async function downloadAdminCsv(path, filename) {
  const token = getToken();
  const response = await safeFetch(`${API_BASE_URL}${path}`, {
    headers: token ? { Authorization: `Bearer ${token}` } : {}
  });
  if (response.status === 401) {
    clearToken();
    throw new UnauthorizedError();
  }
  if (!response.ok) {
    throw new Error(`Unduhan gagal (kode ${response.status}).`);
  }

  const blob = await response.blob();
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}

// Agregasi grafik admin. `days` memotong semua grafik di tab Grafik sekaligus.
export function getAnalytics(days = 30) {
  return authRequest(`/api/admin/analytics?days=${days}`);
}

export function getTrainingRuns() {
  return authRequest('/api/admin/training-runs');
}

export function getModelVersions() {
  return authRequest('/api/admin/model-versions');
}

export function updateDisease(id, payload) {
  return authRequest(`/api/admin/diseases/${id}`, { method: 'PUT', ...jsonBody(payload) });
}

export function uploadDiseasePhoto(id, file) {
  const formData = new FormData();
  formData.append('photo', file);
  return authRequest(`/api/admin/diseases/${id}/photo`, { method: 'POST', body: formData });
}

export function deleteDiseasePhoto(id) {
  return authRequest(`/api/admin/diseases/${id}/photo`, { method: 'DELETE' });
}

export function getAppAssets() {
  return request('/api/app-assets');
}

export function uploadAppAssetPhoto(slug, file) {
  const formData = new FormData();
  formData.append('photo', file);
  return authRequest(`/api/admin/app-assets/${slug}/photo`, { method: 'POST', body: formData });
}

export function deleteAppAssetPhoto(slug) {
  return authRequest(`/api/admin/app-assets/${slug}/photo`, { method: 'DELETE' });
}

export function setDiseaseMedicines(id, medicines) {
  return authRequest(`/api/admin/diseases/${id}/medicines`, { method: 'PUT', ...jsonBody({ medicines }) });
}

export function getMedicines() {
  return authRequest('/api/admin/medicines');
}

export function createMedicine(payload) {
  return authRequest('/api/admin/medicines', { method: 'POST', ...jsonBody(payload) });
}

export function updateMedicine(id, payload) {
  return authRequest(`/api/admin/medicines/${id}`, { method: 'PUT', ...jsonBody(payload) });
}

export function deleteMedicine(id) {
  return authRequest(`/api/admin/medicines/${id}`, { method: 'DELETE' });
}

export function uploadMedicinePhoto(id, file) {
  const formData = new FormData();
  formData.append('photo', file);
  return authRequest(`/api/admin/medicines/${id}/photo`, { method: 'POST', body: formData });
}
