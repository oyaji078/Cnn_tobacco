<script>
  import { onMount } from 'svelte';
  import { page } from '$app/stores';
  import { ArrowLeft, Bug, Leaf, Lightbulb, Pill, ScanLine, Stethoscope, Wind, Wrench } from 'lucide-svelte';
  import MedicineList from '../../../components/MedicineList.svelte';
  import StateBlock from '../../../components/StateBlock.svelte';
  import { getDisease } from '$lib/api';
  import { NOT_AVAILABLE } from '$lib/format';
  import { isHealthyClass } from '$lib/classes';

  let disease = null;
  let loading = true;
  let error = '';

  $: className = $page.params.className;
  $: healthy = isHealthyClass(className);

  onMount(async () => {
    try {
      disease = await getDisease(className);
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  });
</script>

<svelte:head>
  <title>{disease?.display_name || 'Informasi penyakit'} — TobacClassify</title>
</svelte:head>

<div class="container narrow page stack lg">
  <div>
    <a class="back-link" href="/diseases"><ArrowLeft size={16} /> Semua informasi penyakit</a>
    <header class="page-header" style="margin-bottom: 0">
      <h1>{disease?.display_name || 'Informasi penyakit'}</h1>
      {#if disease?.scientific_name && disease.scientific_name !== '-'}
        <p class="page-subtitle"><em>{disease.scientific_name}</em></p>
      {/if}
    </header>
  </div>

  {#if error}
    <StateBlock tone="error" icon={Bug} title="Informasi tidak ditemukan" text={error}>
      <a class="button" href="/diseases">Kembali ke daftar</a>
    </StateBlock>
  {:else if loading}
    <p class="muted">Memuat informasi...</p>
  {:else if disease}
    <section class="card">
      <div class="card-head">
        <h2><Leaf size={18} /> {healthy ? 'Karakteristik Daun Sehat' : 'Deskripsi'}</h2>
      </div>
      <p>{disease.description || NOT_AVAILABLE}</p>
    </section>

    <section class="card">
      <div class="card-head">
        <h2>Ringkasan</h2>
      </div>
      <dl class="meta-list">
        <div class="meta-item">
          <dt>Nama</dt>
          <dd>{disease.display_name}</dd>
        </div>
        <div class="meta-item">
          <dt>{healthy ? 'Kondisi' : 'Penyebab'}</dt>
          <dd>
            {#if disease.scientific_name && disease.scientific_name !== '-'}
              <em>{disease.scientific_name}</em>
            {:else}
              {healthy ? 'Tidak ada patogen penyebab' : NOT_AVAILABLE}
            {/if}
          </dd>
        </div>
        <div class="meta-item">
          <dt>Kelompok / Cara penyebaran</dt>
          <dd>
            {#if disease.super_category}
              <span class="pill"><Wind size={14} /> {disease.super_category}</span>
            {:else}
              {NOT_AVAILABLE}
            {/if}
          </dd>
        </div>
        <div class="meta-item">
          <dt>Kode kelas model</dt>
          <dd class="result-class-code">{disease.class_name}</dd>
        </div>
      </dl>
    </section>

    <section class="card">
      <div class="card-head">
        <h2><Stethoscope size={18} /> {healthy ? 'Ciri Daun Sehat' : 'Gejala Umum'}</h2>
      </div>
      <p>{disease.symptoms || NOT_AVAILABLE}</p>
    </section>

    <section class="card">
      <div class="card-head">
        <h2><Lightbulb size={18} /> Pencegahan</h2>
      </div>
      <p>{disease.recommendation || NOT_AVAILABLE}</p>
    </section>

    <section class="card">
      <div class="card-head">
        <h2><Wrench size={18} /> {healthy ? 'Perawatan Lanjutan' : 'Penanganan Awal'}</h2>
      </div>
      <p>{disease.treatment || NOT_AVAILABLE}</p>
    </section>

    <section class="card">
      <div class="card-head">
        <h2><Pill size={18} /> Bahan Pengendali</h2>
      </div>
      <MedicineList medicines={disease.medicines ?? []} />
    </section>

    <a class="button" href="/predict"><ScanLine size={18} /> Identifikasi Daun</a>
  {/if}
</div>
