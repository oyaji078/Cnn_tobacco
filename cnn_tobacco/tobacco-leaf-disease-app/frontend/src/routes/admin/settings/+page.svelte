<script>
  import { KeyRound, Server } from 'lucide-svelte';
  import Alert from '../../../components/Alert.svelte';
  import { API_BASE_URL, changePassword } from '$lib/api';
  import { NOT_AVAILABLE } from '$lib/format';
  import { adminContext, adminRequest } from '$lib/stores/admin';

  let form = { current: '', next: '', confirm: '' };
  let saving = false;
  let error = '';
  let notice = '';

  async function submit() {
    error = '';
    notice = '';

    if (!form.current || !form.next) {
      error = 'Password lama dan password baru wajib diisi.';
      return;
    }
    if (form.next !== form.confirm) {
      error = 'Konfirmasi password baru tidak cocok.';
      return;
    }
    if (form.next.length < 8) {
      error = 'Password baru minimal 8 karakter.';
      return;
    }

    saving = true;
    const result = await adminRequest(() => changePassword(form.current, form.next));
    saving = false;
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }

    form = { current: '', next: '', confirm: '' };
    notice = 'Password berhasil diubah.';
  }

  $: health = $adminContext.health;
  $: modelInfo = $adminContext.modelInfo;
</script>

<div class="stack lg">
  <header class="page-header">
    <h1>Pengaturan</h1>
    <p class="page-subtitle">Keamanan akun dan informasi koneksi aplikasi.</p>
  </header>

  <section class="card">
    <div class="card-head">
      <h2><KeyRound size={18} /> Ganti password</h2>
    </div>

    {#if notice}<Alert tone="success">{notice}</Alert>{/if}
    {#if error}<Alert tone="error">{error}</Alert>{/if}

    <form class="stack" style="margin-top: 14px" on:submit|preventDefault={submit}>
      <label class="field">
        <span>Password saat ini</span>
        <input type="password" bind:value={form.current} autocomplete="current-password" />
      </label>
      <label class="field">
        <span>Password baru</span>
        <input type="password" bind:value={form.next} autocomplete="new-password" />
        <span class="field-hint">Minimal 8 karakter.</span>
      </label>
      <label class="field">
        <span>Ulangi password baru</span>
        <input type="password" bind:value={form.confirm} autocomplete="new-password" />
      </label>

      <div>
        <button class="button" type="submit" disabled={saving}>
          <KeyRound size={16} /> {saving ? 'Menyimpan...' : 'Ganti Password'}
        </button>
      </div>
    </form>
  </section>

  <section class="card">
    <div class="card-head">
      <h2><Server size={18} /> Informasi sistem</h2>
    </div>
    <dl class="meta-list">
      <div class="meta-item">
        <dt>Alamat API</dt>
        <dd class="result-class-code">{API_BASE_URL || 'Sama dengan alamat aplikasi (proxy)'}</dd>
      </div>
      <div class="meta-item">
        <dt>Status server</dt>
        <dd>{health?.status === 'ok' ? 'Aktif' : health?.status || NOT_AVAILABLE}</dd>
      </div>
      <div class="meta-item">
        <dt>Versi model aktif</dt>
        <dd>{modelInfo?.model_version || NOT_AVAILABLE}</dd>
      </div>
    </dl>
    <p class="muted tiny" style="margin-top: 12px">
      Pengaturan lain seperti ambang keyakinan dan batas ukuran unggahan diatur lewat konfigurasi
      backend, bukan dari antarmuka ini.
    </p>
  </section>
</div>
