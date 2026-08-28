<script>
  import { onMount } from 'svelte';
  import { ChevronRight, Leaf, Sprout, WifiOff } from 'lucide-svelte';
  import Alert from '../../components/Alert.svelte';
  import StateBlock from '../../components/StateBlock.svelte';
  import { getDiseases } from '$lib/api';
  import { CLASS_COUNT, MODEL_CLASSES, isHealthyClass } from '$lib/classes';

  let diseases = [];
  let loading = true;
  let error = '';

  async function load() {
    loading = true;
    error = '';
    try {
      diseases = (await getDiseases()) ?? [];
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }

  // Urutan tampilan mengikuti urutan kelas model (brown_spot .. wildfire) dan
  // hanya menampilkan kelas yang memang ada pada mapping final 6 kelas.
  $: ordered = MODEL_CLASSES.map((klass) =>
    diseases.find((item) => item.class_name === klass.name)
  ).filter(Boolean);

  onMount(load);
</script>

<svelte:head>
  <title>Informasi Penyakit — TobacClassify</title>
</svelte:head>

<div class="container wide page stack lg">
  <header class="page-header">
    <h1>Informasi Penyakit</h1>
    <p class="page-subtitle">
      Sistem mengenali {CLASS_COUNT} kondisi daun tembakau. Pilih salah satu untuk melihat penyebab,
      gejala, pencegahan, dan penanganan awalnya.
    </p>
  </header>

  {#if error}
    <StateBlock tone="error" icon={WifiOff} title="Data penyakit gagal dimuat" text={error}>
      <button class="button" type="button" on:click={load}>Coba Lagi</button>
    </StateBlock>
  {:else if loading}
    <p class="muted">Memuat informasi penyakit...</p>
  {:else if ordered.length === 0}
    <StateBlock title="Informasi penyakit belum tersedia." text="Belum ada data kelas yang tersimpan." />
  {:else}
    <div class="disease-grid">
      {#each ordered as item (item.class_name)}
        {@const healthy = isHealthyClass(item.class_name)}
        <a class="disease-card" href={`/diseases/${encodeURIComponent(item.class_name)}`}>
          <!-- Backend belum mengirim foto acuan per kelas. Selama itu belum
               ada, yang ditampilkan lambang netral, bukan foto penyakit
               karangan. Kalau nanti backend menambahkan image_path, gambar
               aslinya langsung terpakai. -->
          <div class="disease-thumb" class:healthy>
            {#if item.image_path}
              <img src={item.image_path} alt={item.display_name} loading="lazy" />
            {:else if healthy}
              <Sprout size={34} />
              <span class="thumb-note">Foto acuan belum tersedia</span>
            {:else}
              <Leaf size={34} />
              <span class="thumb-note">Foto acuan belum tersedia</span>
            {/if}
          </div>

          <div class="disease-card-body">
            <div>
              <h2>{item.display_name}</h2>
              {#if item.scientific_name && item.scientific_name !== '-'}
                <p class="disease-sci">{item.scientific_name}</p>
              {/if}
            </div>

            {#if item.super_category}
              <span class="pill" class:success={healthy} style="justify-self: start">
                {healthy ? 'Kondisi sehat' : item.super_category}
              </span>
            {/if}

            {#if item.description}
              <p class="disease-excerpt">{item.description}</p>
            {/if}

            <span class="disease-card-footer">
              Lihat detail <ChevronRight size={16} />
            </span>
          </div>
        </a>
      {/each}
    </div>

    {#if ordered.length < CLASS_COUNT}
      <Alert tone="warn">
        Baru {ordered.length} dari {CLASS_COUNT} kelas model yang memiliki data pada database.
      </Alert>
    {/if}
  {/if}
</div>
