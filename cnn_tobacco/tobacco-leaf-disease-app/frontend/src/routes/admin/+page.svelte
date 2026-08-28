<script>
  import { onMount } from 'svelte';
  import { ChartColumn, Cpu, Gauge, History, Layers, ScanLine, TriangleAlert } from 'lucide-svelte';
  import Alert from '../../components/Alert.svelte';
  import StatCard from '../../components/admin/StatCard.svelte';
  import BarList from '../../components/charts/BarList.svelte';
  import ChartCard from '../../components/charts/ChartCard.svelte';
  import ShareBar from '../../components/charts/ShareBar.svelte';
  import TrendChart from '../../components/charts/TrendChart.svelte';
  import { getAnalytics } from '$lib/api';
  import { CLASS_COUNT } from '$lib/classes';
  import { formatLongDate, formatNumber, formatPercent } from '$lib/format';
  import { adminContext, adminRequest } from '$lib/stores/admin';

  const RANGES = [7, 30, 90];
  const SERIES_COLOR = '#226b45';
  const LEVEL_META = {
    high: { label: 'Keyakinan tinggi', color: '#226b45' },
    medium: { label: 'Keyakinan sedang', color: '#4f8a67' },
    low: { label: 'Keyakinan rendah', color: '#9dc0ac' }
  };

  let analytics = null;
  let rangeDays = 30;
  let busy = false;
  let error = '';

  async function loadAnalytics(days) {
    busy = true;
    const result = await adminRequest(() => getAnalytics(days));
    busy = false;
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }
    error = '';
    analytics = result.data;
  }

  function selectRange(days) {
    if (days === rangeDays && analytics) return;
    rangeDays = days;
    loadAnalytics(days);
  }

  $: stats = $adminContext.stats;
  $: modelInfo = $adminContext.modelInfo;
  $: health = $adminContext.health;
  $: modelReady = modelInfo?.model_ready ?? health?.model_ready;

  // "Perlu verifikasi" dihitung dari data nyata: prediksi pada rentang aktif
  // yang tingkat keyakinannya belum tinggi. Bukan status verifikasi manual,
  // karena backend belum menyimpan hasil verifikasi.
  $: reviewCount = (analytics?.confidence_levels ?? [])
    .filter((item) => item.level !== 'high')
    .reduce((sum, item) => sum + item.total, 0);

  // Jumlah hasil lama yang sengaja tidak ikut dihitung pada grafik.
  $: field_excluded = analytics?.excluded_legacy ?? 0;

  $: dailyPoints = analytics?.daily ?? [];
  $: classItems = (analytics?.classes ?? []).map((item) => ({
    key: item.class_name,
    label: item.display_name,
    value: item.total,
    avgConfidence: item.avg_confidence
  }));
  $: levelSegments = (analytics?.confidence_levels ?? []).map((item) => ({
    key: item.level || 'unrecorded',
    label: LEVEL_META[item.level]?.label ?? 'Tidak tercatat',
    color: LEVEL_META[item.level]?.color ?? '#c8d6cd',
    value: item.total
  }));
  $: levelTotal = levelSegments.reduce((sum, item) => sum + item.value, 0);

  function levelShare(value) {
    if (!levelTotal) return '0%';
    return `${Math.round((value / levelTotal) * 100)}%`;
  }

  onMount(() => loadAnalytics(rangeDays));
</script>

<div class="stack lg">
  <header class="page-header">
    <h1>Dashboard</h1>
    <p class="page-subtitle">Ringkasan status sistem dan aktivitas identifikasi.</p>
  </header>

  {#if $adminContext.error}
    <Alert tone="error">{$adminContext.error}</Alert>
  {/if}
  {#if error}
    <Alert tone="error">{error}</Alert>
  {/if}

  <section class="grid four">
    <StatCard
      icon={Cpu}
      label="Model AI Aktif"
      value={modelInfo?.model_version || null}
      text
      note={modelReady === undefined ? '' : modelReady ? 'Model siap digunakan' : 'Model belum siap'}
    />
    <StatCard
      icon={Layers}
      label="Kelas Model"
      value={CLASS_COUNT}
      note="brown_spot, cmv, frog_eye, healthy, tmv, wildfire"
    />
    <StatCard
      icon={ScanLine}
      label="Total Identifikasi"
      value={stats?.prediction_count ?? null}
      note="Seluruh hasil yang tersimpan"
    />
    <StatCard
      icon={TriangleAlert}
      label="Perlu Verifikasi"
      value={analytics ? reviewCount : null}
      note={`Keyakinan belum tinggi, ${rangeDays} hari terakhir`}
    />
  </section>

  {#if stats && stats.class_count !== CLASS_COUNT}
    <Alert tone="warn" title="Jumlah kelas pada database tidak sama dengan model">
      Database berisi {stats.class_count} kelas, sedangkan model mengeluarkan {CLASS_COUNT} kelas.
      Periksa kembali data kelas sebelum hasil identifikasi dijadikan acuan.
    </Alert>
  {/if}

  <section>
    <div class="row between" style="margin-bottom: 12px">
      <h2 class="section-title" style="margin-bottom: 0"><ChartColumn size={18} /> Aktivitas identifikasi</h2>
    </div>

    <div class="range-filter" role="group" aria-label="Rentang waktu grafik">
      <span class="muted small">Rentang</span>
      {#each RANGES as days}
        <button class:active={rangeDays === days} type="button" on:click={() => selectRange(days)}>
          {days} hari
        </button>
      {/each}
    </div>

    <!-- Penyaringan dinyatakan terbuka: angka yang tidak ikut dihitung tetap
         dilaporkan, supaya tidak terkesan ada data yang disembunyikan. -->
    {#if (field_excluded ?? 0) > 0}
      <div style="margin-bottom: 14px">
        <Alert tone="note" title="Hasil lama tidak disertakan">
          {formatNumber(field_excluded)} hasil pada rentang ini berasal dari mekanisme lama atau
          model dengan taksonomi berbeda, sehingga tidak dihitung pada grafik. Grafik di bawah hanya
          menggambarkan keluaran model enam kelas yang aktif sekarang.
        </Alert>
      </div>
    {/if}

    <div class="chart-stack" class:busy>
      <div class="grid two">
        <StatCard
          icon={History}
          label={`Identifikasi ${rangeDays} hari`}
          value={analytics ? formatNumber(analytics.total) : null}
          note={analytics
            ? `${formatLongDate(analytics.start_date)} – ${formatLongDate(analytics.end_date)}`
            : ''}
        />
        <StatCard
          icon={Gauge}
          label="Rata-rata tingkat keyakinan"
          value={analytics ? formatPercent(analytics.avg_confidence) : null}
          note="Dihitung dari seluruh hasil pada rentang ini"
        />
      </div>

      <ChartCard
        title="Tren identifikasi harian"
        subtitle="Jumlah identifikasi yang masuk tiap hari."
        empty={(analytics?.total ?? 0) === 0}
      >
        <TrendChart points={dailyPoints} color={SERIES_COLOR} />
        <table slot="table">
          <thead><tr><th>Tanggal</th><th>Identifikasi</th></tr></thead>
          <tbody>
            {#each dailyPoints as item (item.date)}
              <tr><td>{formatLongDate(item.date)}</td><td>{formatNumber(item.total)}</td></tr>
            {/each}
          </tbody>
        </table>
      </ChartCard>

      <ChartCard
        title="Distribusi kelas hasil identifikasi"
        subtitle="Kelas yang paling sering muncul sebagai kemungkinan utama, dari enam kelas model."
        empty={!classItems.length}
        emptyText="Belum ada hasil dari model enam kelas pada rentang ini."
      >
        <BarList
          items={classItems}
          color={SERIES_COLOR}
          noteOf={(item) => `rata-rata keyakinan ${formatPercent(item.avgConfidence)}`}
        />
        <table slot="table">
          <thead><tr><th>Kelas</th><th>Jumlah</th><th>Rata-rata keyakinan</th></tr></thead>
          <tbody>
            {#each classItems as item (item.key)}
              <tr>
                <td>{item.label}</td>
                <td>{formatNumber(item.value)}</td>
                <td>{formatPercent(item.avgConfidence)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </ChartCard>

      <ChartCard
        title="Tingkat keyakinan model"
        subtitle="Porsi hasil yang sudah yakin dibanding yang perlu diverifikasi."
        empty={levelTotal === 0}
      >
        <ShareBar segments={levelSegments} />
        <table slot="table">
          <thead><tr><th>Tingkat</th><th>Jumlah</th><th>Porsi</th></tr></thead>
          <tbody>
            {#each levelSegments as item (item.key)}
              <tr><td>{item.label}</td><td>{formatNumber(item.value)}</td><td>{levelShare(item.value)}</td></tr>
            {/each}
          </tbody>
        </table>
      </ChartCard>
    </div>
  </section>
</div>
