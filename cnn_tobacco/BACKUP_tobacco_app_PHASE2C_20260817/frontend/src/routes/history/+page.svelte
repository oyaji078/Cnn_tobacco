<script>
  import { onMount } from 'svelte';
  import { FileImage, Inbox, RefreshCw, WifiOff, X } from 'lucide-svelte';
  import Alert from '../../components/Alert.svelte';
  import ResultStatusBadge from '../../components/ResultStatusBadge.svelte';
  import StateBlock from '../../components/StateBlock.svelte';
  import { getHistory, storageUrl } from '$lib/api';
  import { historyStatus } from '$lib/analysis';
  import { MODEL_CLASSES, fallbackLabel } from '$lib/classes';
  import { formatDate, formatDateTime, formatPercent, formatTime, toLocalDateKey } from '$lib/format';

  let items = [];
  let loading = true;
  let error = '';
  let selected = null;

  // Backend belum menyediakan filter server-side untuk riwayat, jadi
  // penyaringan dilakukan di frontend atas data yang sudah diambil.
  let filterClass = 'all';
  let filterStatus = 'all';
  let dateFrom = '';
  let dateTo = '';

  async function load() {
    loading = true;
    error = '';
    try {
      items = (await getHistory()) ?? [];
    } catch (err) {
      error = err.message;
    } finally {
      loading = false;
    }
  }

  function labelOf(item) {
    if (!item.predicted_class || item.predicted_class === 'unknown') return 'Belum dapat ditentukan';
    return item.display_name || fallbackLabel(item.predicted_class);
  }

  function resetFilters() {
    filterClass = 'all';
    filterStatus = 'all';
    dateFrom = '';
    dateTo = '';
  }

  $: filtered = items.filter((item) => {
    if (filterClass !== 'all' && item.predicted_class !== filterClass) return false;
    if (filterStatus !== 'all' && historyStatus(item) !== filterStatus) return false;

    const key = toLocalDateKey(item.created_at);
    if (dateFrom && key < dateFrom) return false;
    if (dateTo && key > dateTo) return false;
    return true;
  });

  $: hasFilter = filterClass !== 'all' || filterStatus !== 'all' || Boolean(dateFrom) || Boolean(dateTo);

  onMount(load);
</script>

<svelte:head>
  <title>Riwayat Identifikasi — TobacClassify</title>
</svelte:head>

<div class="container wide page stack lg">
  <header class="page-header">
    <h1>Riwayat Identifikasi</h1>
    <p class="page-subtitle">Daftar hasil identifikasi yang tersimpan pada aplikasi ini.</p>
  </header>

  <section class="card">
    <div class="card-head">
      <h2>Filter</h2>
      <button class="button ghost small" type="button" on:click={load} disabled={loading}>
        <RefreshCw size={15} /> Muat ulang
      </button>
    </div>

    <div class="filter-bar">
      <label class="field">
        <span>Kelas</span>
        <select bind:value={filterClass}>
          <option value="all">Semua kelas</option>
          {#each MODEL_CLASSES as item (item.name)}
            <option value={item.name}>{item.label}</option>
          {/each}
          <option value="unknown">Belum dapat ditentukan</option>
        </select>
      </label>

      <label class="field">
        <span>Status</span>
        <select bind:value={filterStatus}>
          <option value="all">Semua status</option>
          <option value="high_confidence">Keyakinan Tinggi</option>
          <option value="review_required">Perlu Verifikasi</option>
        </select>
      </label>

      <div class="field">
        <span>Rentang tanggal</span>
        <div class="row" style="flex-wrap: nowrap; gap: 8px">
          <input type="date" bind:value={dateFrom} aria-label="Tanggal mulai" />
          <input type="date" bind:value={dateTo} aria-label="Tanggal akhir" />
        </div>
      </div>
    </div>

    {#if hasFilter}
      <div class="row" style="margin-top: 12px">
        <p class="muted small">Menampilkan {filtered.length} dari {items.length} hasil.</p>
        <button class="button ghost small" type="button" on:click={resetFilters}>Reset filter</button>
      </div>
    {/if}
  </section>

  {#if error}
    <StateBlock
      tone="error"
      icon={WifiOff}
      title="Riwayat gagal dimuat"
      text={error}
    >
      <button class="button" type="button" on:click={load}>Coba Lagi</button>
    </StateBlock>
  {:else if loading}
    <p class="muted">Memuat riwayat identifikasi...</p>
  {:else if items.length === 0}
    <StateBlock
      icon={Inbox}
      title="Belum ada riwayat identifikasi."
      text="Hasil identifikasi akan muncul di sini setelah Anda menganalisis foto daun."
    >
      <a class="button" href="/predict">Mulai Identifikasi</a>
    </StateBlock>
  {:else if filtered.length === 0}
    <StateBlock
      icon={Inbox}
      title="Tidak ada hasil yang cocok dengan filter."
      text="Ubah rentang tanggal, kelas, atau status untuk melihat hasil lainnya."
    >
      <button class="button secondary" type="button" on:click={resetFilters}>Reset filter</button>
    </StateBlock>
  {:else}
    <div class="history-list">
      {#each filtered as item (item.id)}
        <button class="history-item" type="button" on:click={() => (selected = item)}>
          <!-- Thumbnail memakai foto asli. Visualisasi perhatian AI hanya
               ditampilkan di detail sebagai lapisan tambahan. -->
          {#if item.image_path}
            <img
              class="history-thumb"
              src={storageUrl(item.image_path)}
              alt="Foto daun yang diidentifikasi"
              loading="lazy"
            />
          {:else}
            <span class="history-thumb placeholder"><FileImage size={22} /></span>
          {/if}

          <span class="history-body">
            <span class="history-title">{labelOf(item)}</span>
            <span class="history-meta">
              <span class="mono-num">{formatPercent(item.confidence, 2)}</span>
              <span>·</span>
              <span>{formatDate(item.created_at)}</span>
              <span>·</span>
              <span>{formatTime(item.created_at)}</span>
            </span>
            <span class="history-meta">
              <ResultStatusBadge status={historyStatus(item)} />
            </span>
          </span>
        </button>
      {/each}
    </div>
  {/if}
</div>

<svelte:window on:keydown={(event) => selected && event.key === 'Escape' && (selected = null)} />

{#if selected}
  <div class="modal-layer">
    <button class="modal-backdrop" type="button" aria-label="Tutup detail" on:click={() => (selected = null)}
    ></button>
    <div class="modal" role="dialog" aria-modal="true" aria-label="Detail riwayat identifikasi">
      <div class="modal-head">
        <div>
          <p class="eyebrow">Detail hasil</p>
          <h2>{labelOf(selected)}</h2>
        </div>
        <button class="icon-button" type="button" aria-label="Tutup" on:click={() => (selected = null)}>
          <X size={18} />
        </button>
      </div>

      <div class="stack">
        {#if selected.image_path}
          <div>
            <p class="field-label">Foto asli</p>
            <img
              class="preview-stage"
              style="display: block; object-fit: contain"
              src={storageUrl(selected.image_path)}
              alt="Foto asli daun yang diidentifikasi"
            />
          </div>
        {/if}

        <dl class="meta-list">
          <div class="meta-item">
            <dt>Prediksi</dt>
            <dd>{labelOf(selected)}</dd>
          </div>
          <div class="meta-item">
            <dt>Tingkat keyakinan model</dt>
            <dd class="mono-num">{formatPercent(selected.confidence, 2)}</dd>
          </div>
          <div class="meta-item">
            <dt>Status</dt>
            <dd><ResultStatusBadge status={historyStatus(selected)} /></dd>
          </div>
          <div class="meta-item">
            <dt>Tanggal dan waktu</dt>
            <dd>{formatDateTime(selected.created_at)}</dd>
          </div>
        </dl>

        {#if selected.visualization_path}
          <div>
            <p class="field-label">Visualisasi Perhatian AI</p>
            <img
              class="preview-stage"
              style="display: block; object-fit: contain"
              src={storageUrl(selected.visualization_path)}
              alt="Visualisasi area yang diperhatikan model"
            />
            <p class="muted tiny" style="margin-top: 6px">
              Lapisan ini bersifat indikatif dan menandai area yang paling berpengaruh pada hasil.
            </p>
          </div>
        {/if}

        {#if selected.predicted_class && selected.predicted_class !== 'unknown'}
          <a class="button secondary" href={`/diseases/${encodeURIComponent(selected.predicted_class)}`}>
            Lihat Informasi Penyakit
          </a>
        {:else}
          <Alert tone="warn">
            Hasil ini belum menyebut satu kondisi daun. Ambil ulang foto dengan pencahayaan yang
            cukup dan satu daun sebagai objek utama.
          </Alert>
        {/if}
      </div>
    </div>
  </div>
{/if}
