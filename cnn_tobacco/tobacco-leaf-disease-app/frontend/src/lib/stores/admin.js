import { writable } from 'svelte/store';
import { goto } from '$app/navigation';
import { UnauthorizedError, getAdminStats, getCurrentUser, getHealth, getModelInfo } from '$lib/api';

/**
 * Konteks admin yang dipakai bersama seluruh halaman di bawah /admin.
 * Dimuat sekali oleh +layout.svelte supaya tiap halaman tidak memanggil
 * endpoint status yang sama berulang kali.
 */
export const adminContext = writable({
  loaded: false,
  user: null,
  health: null,
  modelInfo: null,
  stats: null,
  error: ''
});

export async function loadAdminContext() {
  const result = await adminRequest(() =>
    Promise.all([getCurrentUser(), getHealth(), getModelInfo(), getAdminStats()])
  );

  if (result.unauthorized) return;

  if (result.error) {
    adminContext.update((current) => ({ ...current, loaded: true, error: result.error }));
    return;
  }

  const [user, health, modelInfo, stats] = result.data;
  adminContext.set({ loaded: true, user, health, modelInfo, stats, error: '' });
}

export function resetAdminContext() {
  adminContext.set({ loaded: false, user: null, health: null, modelInfo: null, stats: null, error: '' });
}

/**
 * Pembungkus panggilan admin. Sesi kedaluwarsa selalu diarahkan ke halaman
 * login, error lain dikembalikan sebagai pesan supaya halaman bisa
 * menampilkannya tanpa memunculkan detail teknis.
 *
 * @returns {Promise<{ data?: any, error?: string, unauthorized?: boolean }>}
 */
export async function adminRequest(action) {
  try {
    return { data: await action() };
  } catch (err) {
    if (err instanceof UnauthorizedError) {
      goto('/login');
      return { unauthorized: true };
    }
    return { error: err.message };
  }
}
