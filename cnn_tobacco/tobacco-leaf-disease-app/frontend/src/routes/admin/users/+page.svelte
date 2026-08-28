<script>
  import { Users } from 'lucide-svelte';
  import Alert from '../../../components/Alert.svelte';
  import { NOT_AVAILABLE } from '$lib/format';
  import { adminContext } from '$lib/stores/admin';

  $: user = $adminContext.user;
</script>

<div class="stack lg">
  <header class="page-header">
    <h1>Manajemen Admin</h1>
    <p class="page-subtitle">Akun pengelola yang dapat masuk ke panel ini.</p>
  </header>

  <Alert tone="note" title="Fitur pengelolaan akun belum tersedia">
    Backend baru menyediakan endpoint untuk melihat akun yang sedang masuk dan mengganti
    passwordnya. Penambahan, penghapusan, dan daftar seluruh admin memerlukan endpoint baru dan
    dicatat sebagai pekerjaan Backend Phase 2.
  </Alert>

  <section class="card">
    <div class="card-head">
      <h2><Users size={18} /> Akun yang sedang masuk</h2>
    </div>

    {#if user}
      <dl class="meta-list">
        <div class="meta-item">
          <dt>Nama</dt>
          <dd>{user.name || NOT_AVAILABLE}</dd>
        </div>
        <div class="meta-item">
          <dt>Email</dt>
          <dd>{user.email}</dd>
        </div>
        <div class="meta-item">
          <dt>Peran</dt>
          <dd>{user.role || NOT_AVAILABLE}</dd>
        </div>
      </dl>

      <div class="form-actions">
        <a class="button secondary" href="/admin/settings">Ganti Password</a>
      </div>
    {:else}
      <p class="muted">Memuat data akun...</p>
    {/if}
  </section>

  <section class="card">
    <div class="card-head">
      <h2>Daftar seluruh admin</h2>
    </div>
    <p class="muted small">{NOT_AVAILABLE}</p>
  </section>
</div>
