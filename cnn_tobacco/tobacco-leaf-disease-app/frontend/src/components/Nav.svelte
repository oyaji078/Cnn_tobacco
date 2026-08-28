<script>
  import { page } from '$app/stores';
  import { Leaf } from 'lucide-svelte';
  import { USER_LINKS, isActivePath } from '$lib/navigation';

  $: pathname = $page.url.pathname;
</script>

<header class="topbar">
  <div class="container topbar-inner">
    <a class="brand" href="/">
      <span class="brand-mark"><Leaf size={20} /></span>
      <span class="brand-text">
        TobacClassify
        <small>Identifikasi daun tembakau</small>
      </span>
    </a>

    <nav class="nav-links" aria-label="Navigasi utama">
      {#each USER_LINKS as link (link.href)}
        <a class="nav-link" class:active={isActivePath(pathname, link.href)} href={link.href}>
          <svelte:component this={link.icon} size={17} />
          <span>{link.label}</span>
        </a>
      {/each}
    </nav>

    <!--
      Tidak ada tautan login admin di sini. Halaman pengguna dipakai petani di
      lapangan, dan pintu masuk admin yang terlihat hanya mengundang percobaan
      masuk tanpa memberi manfaat apa pun bagi mereka.

      Admin tetap bisa masuk lewat /login yang diketik langsung di alamat.
      Ini BUKAN pengamanan — otentikasi sesungguhnya tetap dijaga backend lewat
      middleware requireAuth pada setiap endpoint /api/admin. Menyembunyikan
      tautan hanya membersihkan antarmuka, bukan mengunci pintunya.
    -->
  </div>
</header>
