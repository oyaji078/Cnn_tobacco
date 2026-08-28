<script>
  import { page } from '$app/stores';
  import { Leaf, ShieldCheck } from 'lucide-svelte';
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

    <!-- Login admin sengaja kecil dan di ujung kanan: bukan menu utama petani. -->
    <a class="nav-admin-link" href="/login">
      <ShieldCheck size={15} />
      <span>Login Admin</span>
    </a>
  </div>
</header>
