import { sveltekit } from '@sveltejs/kit/vite';
import { defineConfig } from 'vite';

// Backend Go dilayani di port terpisah. Semua permintaan API diteruskan ke
// sana supaya frontend tetap satu origin - penting agar kamera dan unggahan
// tidak terhalang aturan lintas-origin, termasuk saat diakses lewat tunnel.
const backendProxy = {
  '/api': 'http://127.0.0.1:8080',
  '/health': 'http://127.0.0.1:8080',
  '/storage': 'http://127.0.0.1:8080'
};

const allowedHosts = ['.trycloudflare.com'];

export default defineConfig({
  plugins: [sveltekit()],

  // Mode pengembangan.
  server: {
    host: '0.0.0.0',
    allowedHosts,
    proxy: backendProxy
  },

  // Mode pratinjau hasil build (npm run preview).
  //
  // Dipakai saat memperagakan aplikasi lewat jaringan atau tunnel: berkasnya
  // sudah dibundel, sehingga permintaan ke server jauh lebih sedikit daripada
  // mode dev yang mengirim ratusan modul terpisah. Tanpa proxy di sini,
  // seluruh panggilan API akan gagal pada mode pratinjau.
  preview: {
    host: '0.0.0.0',
    allowedHosts,
    proxy: backendProxy
  }
});
