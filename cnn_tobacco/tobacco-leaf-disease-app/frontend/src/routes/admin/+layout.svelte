<script>
  import { onMount } from "svelte";
  import { goto } from "$app/navigation";
  import { page } from "$app/stores";
  import {
    BookOpen,
    Cpu,
    History,
    LayoutDashboard,
    Layers,
    Leaf,
    LogOut,
    Menu,
    Pill,
    Settings,
    ShieldCheck,
    Users,
    X,
  } from "lucide-svelte";
  import { getToken, logout } from "$lib/api";
  import {
    adminContext,
    loadAdminContext,
    resetAdminContext,
  } from "$lib/stores/admin";

  const MENU = [
    { href: "/admin", label: "Dashboard", icon: LayoutDashboard },
    { href: "/admin/predictions", label: "Riwayat Prediksi", icon: History },
    { href: "/admin/classes", label: "Manajemen Kelas", icon: Layers },
    { href: "/admin/diseases", label: "Kelola Informasi Penyakit", icon: Leaf },
    { href: "/admin/guide", label: "Kelola Foto Panduan", icon: BookOpen },
    { href: "/admin/medicines", label: "Kelola Obat & Penanganan", icon: Pill },
    { href: "/admin/model", label: "Model AI", icon: Cpu },
    { href: "/admin/users", label: "Manajemen Admin", icon: Users },
    { href: "/admin/settings", label: "Pengaturan", icon: Settings },
  ];

  let drawerOpen = false;

  $: pathname = $page.url.pathname;
  $: isActive = (href) =>
    href === "/admin" ? pathname === "/admin" : pathname.startsWith(href);

  // Menutup drawer setiap kali rute berubah supaya tidak menutupi konten baru.
  $: if (pathname) drawerOpen = false;

  async function doLogout() {
    await logout();
    resetAdminContext();
    goto("/login");
  }

  onMount(() => {
    if (!getToken()) {
      goto("/login");
      return;
    }
    loadAdminContext();
  });
</script>

<svelte:head>
  <title>Admin — TobacClassify</title>
</svelte:head>

<svelte:window
  on:keydown={(event) =>
    drawerOpen && event.key === "Escape" && (drawerOpen = false)}
/>

<div class="admin-shell">
  <header class="admin-topbar">
    <button
      class="icon-button admin-menu-button"
      type="button"
      aria-label="Buka menu admin"
      aria-expanded={drawerOpen}
      on:click={() => (drawerOpen = true)}
    >
      <Menu size={20} />
    </button>

    <a class="brand" href="/admin">
      <span class="brand-mark"><ShieldCheck size={19} /></span>
      <span class="brand-text">
        TobacClassify
        <small>Panel Admin</small>
      </span>
    </a>

    <span class="spacer"></span>

    {#if $adminContext.user}
      <!-- Nama sebagai identitas utama, email sebagai keterangan kedua. -->
      <span class="admin-user">
        <strong>{$adminContext.user.name || "Administrator"}</strong>
        <span>{$adminContext.user.email}</span>
      </span>
    {/if}

    <button class="button ghost small" type="button" on:click={doLogout}>
      <LogOut size={15} /> Keluar
    </button>
  </header>

  <div class="admin-layout">
    <nav class="admin-sidebar" aria-label="Navigasi admin">
      <p class="admin-nav-group">Menu</p>
      {#each MENU as item (item.href)}
        <a
          class="admin-nav-link"
          class:active={isActive(item.href)}
          href={item.href}
        >
          <svelte:component this={item.icon} size={17} />
          <span>{item.label}</span>
        </a>
      {/each}

      <p class="admin-nav-group">Aplikasi</p>
      <a class="admin-nav-link" href="/">
        <Leaf size={17} />
        <span>Buka Halaman Pengguna</span>
      </a>
    </nav>

    <main class="admin-content">
      <slot />
    </main>
  </div>
</div>

{#if drawerOpen}
  <button
    class="admin-drawer-backdrop"
    type="button"
    aria-label="Tutup menu admin"
    on:click={() => (drawerOpen = false)}
  ></button>

  <nav class="admin-drawer" aria-label="Navigasi admin">
    <div class="admin-drawer-head">
      <span class="brand">
        <span class="brand-mark"><ShieldCheck size={18} /></span>
        <span class="brand-text">Panel Admin</span>
      </span>
      <button
        class="icon-button"
        type="button"
        aria-label="Tutup menu"
        on:click={() => (drawerOpen = false)}
      >
        <X size={18} />
      </button>
    </div>

    {#each MENU as item (item.href)}
      <a
        class="admin-nav-link"
        class:active={isActive(item.href)}
        href={item.href}
      >
        <svelte:component this={item.icon} size={17} />
        <span>{item.label}</span>
      </a>
    {/each}

    <p class="admin-nav-group">Aplikasi</p>
    <a class="admin-nav-link" href="/">
      <Leaf size={17} />
      <span>Buka Halaman Pengguna</span>
    </a>
  </nav>
{/if}
