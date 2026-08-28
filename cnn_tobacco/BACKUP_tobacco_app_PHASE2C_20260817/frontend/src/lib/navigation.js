import { BookOpen, History, House, Leaf, ScanLine } from 'lucide-svelte';

/**
 * Menu pengguna. Maksimal 5 item supaya bottom navigation mobile tetap
 * terbaca; menu yang sama dipakai ulang di topbar desktop.
 */
export const USER_LINKS = [
  { href: '/', label: 'Beranda', mobileLabel: 'Beranda', icon: House },
  { href: '/predict', label: 'Identifikasi', mobileLabel: 'Identifikasi', icon: ScanLine },
  { href: '/history', label: 'Riwayat', mobileLabel: 'Riwayat', icon: History },
  { href: '/diseases', label: 'Informasi Penyakit', mobileLabel: 'Penyakit', icon: Leaf },
  { href: '/guide', label: 'Panduan', mobileLabel: 'Panduan', icon: BookOpen }
];

/** /diseases/brown_spot tetap menyalakan menu "Informasi Penyakit". */
export function isActivePath(pathname, href) {
  if (href === '/') return pathname === '/';
  return pathname === href || pathname.startsWith(`${href}/`);
}
