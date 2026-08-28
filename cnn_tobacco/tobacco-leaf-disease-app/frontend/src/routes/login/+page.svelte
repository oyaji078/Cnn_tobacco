<script>
  import { onMount } from 'svelte';
  import { goto } from '$app/navigation';
  import { ArrowLeft, Lock, LogIn, Mail, ShieldCheck } from 'lucide-svelte';
  import Alert from '../../components/Alert.svelte';
  import { getToken, login } from '$lib/api';

  let email = '';
  let password = '';
  let error = '';
  let busy = false;

  onMount(() => {
    if (getToken()) goto('/admin');
  });

  async function submit() {
    error = '';
    if (!email.trim() || !password) {
      error = 'Email dan password wajib diisi.';
      return;
    }

    busy = true;
    try {
      await login(email.trim(), password);
      await goto('/admin');
    } catch (err) {
      error = err.message;
      password = '';
    } finally {
      busy = false;
    }
  }
</script>

<svelte:head>
  <title>Login Admin — TobacClassify</title>
</svelte:head>

<div class="container page">
  <a class="back-link" href="/"><ArrowLeft size={16} /> Kembali ke beranda</a>

  <div class="login-wrap">
    <form class="login-card" on:submit|preventDefault={submit}>
      <span class="login-mark"><ShieldCheck size={24} /></span>
      <h1>Login Admin</h1>
      <p class="muted small" style="margin-bottom: 18px">
        Halaman ini hanya untuk pengelola data kelas, informasi penyakit, dan bahan pengendali.
      </p>

      {#if error}
        <div style="margin-bottom: 14px">
          <Alert tone="error">{error}</Alert>
        </div>
      {/if}

      <div class="stack">
        <label class="field">
          <span><Mail size={15} /> Email</span>
          <input
            type="email"
            bind:value={email}
            autocomplete="username"
            placeholder="Email admin"
            disabled={busy}
          />
        </label>

        <label class="field">
          <span><Lock size={15} /> Password</span>
          <input
            type="password"
            bind:value={password}
            autocomplete="current-password"
            placeholder="Password admin"
            disabled={busy}
          />
        </label>

        <button class="button block" type="submit" disabled={busy}>
          <LogIn size={17} />
          {busy ? 'Memproses...' : 'Masuk'}
        </button>
      </div>

      <p class="muted tiny" style="margin-top: 16px">
        Petani tidak perlu login. Fitur identifikasi, riwayat, informasi penyakit, dan panduan tetap
        terbuka untuk umum.
      </p>
    </form>
  </div>
</div>
