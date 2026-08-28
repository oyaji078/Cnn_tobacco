<script>
  import '../app.css';
  import { page } from '$app/stores';
  import Nav from '../components/Nav.svelte';
  import BottomNav from '../components/BottomNav.svelte';

  $: pathname = $page.url.pathname;

  // Halaman admin punya kerangka sendiri lengkap dengan sidebar, jadi navigasi
  // pengguna tidak ikut ditampilkan di sana.
  //
  // Layar kamera tidak perlu perlakuan khusus di sini: ia muncul sebagai
  // lapisan di atas halaman Identifikasi dan sudah menutupi navigasi lewat
  // z-index.
  $: showUserChrome = !pathname.startsWith('/admin');
</script>

<svelte:head>
  <title>TobacClassify</title>
</svelte:head>

{#if showUserChrome}
  <div class="app-shell has-bottomnav">
    <Nav />
    <main class="app-main">
      <slot />
    </main>
    <BottomNav />
  </div>
{:else}
  <div class="app-shell">
    <main class="app-main">
      <slot />
    </main>
  </div>
{/if}
