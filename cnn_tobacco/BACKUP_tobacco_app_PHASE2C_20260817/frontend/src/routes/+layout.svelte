<script>
  import '../app.css';
  import { page } from '$app/stores';
  import Nav from '../components/Nav.svelte';
  import BottomNav from '../components/BottomNav.svelte';

  $: pathname = $page.url.pathname;

  // /scan adalah layar kamera penuh, /admin punya shell sendiri dengan sidebar.
  $: fullBleed = pathname === '/scan';
  $: isAdmin = pathname.startsWith('/admin');
  $: showUserChrome = !fullBleed && !isAdmin;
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
