<script>
  import { page } from '$app/stores';
  import { USER_LINKS, isActivePath } from '$lib/navigation';

  $: pathname = $page.url.pathname;
</script>

<nav class="bottomnav" aria-label="Navigasi utama mobile">
  {#each USER_LINKS as link (link.href)}
    {@const active = isActivePath(pathname, link.href)}
    <a
      class="bottomnav-item"
      class:active
      href={link.href}
      aria-current={active ? 'page' : undefined}
    >
      <svelte:component this={link.icon} size={20} />
      <span>{link.mobileLabel}</span>
    </a>
  {/each}
</nav>
