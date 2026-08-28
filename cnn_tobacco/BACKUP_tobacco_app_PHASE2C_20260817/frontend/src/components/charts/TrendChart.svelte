<script>
  import { formatLongDate, formatShortDate } from '$lib/format';

  // Tren satu deret: area tipis + garis 2px, tanpa legenda karena hanya ada
  // satu warna dan judul kartu sudah menyebut apa yang diplot.
  export let points = [];
  export let color = '#1f6b42';
  export let height = 210;
  export let valueLabel = 'prediksi';

  const PAD = { top: 18, right: 20, bottom: 26, left: 38 };

  let width = 0;
  let active = -1;

  // Batas atas sumbu dibulatkan ke angka bersih supaya tick tidak pecahan.
  function niceMax(value) {
    if (value <= 4) return 4;
    const exponent = Math.pow(10, Math.floor(Math.log10(value)));
    const scaled = value / exponent;
    const step = scaled <= 1 ? 1 : scaled <= 2 ? 2 : scaled <= 5 ? 5 : 10;
    return step * exponent;
  }

  // Maksimal 4 label tanggal supaya tidak bertabrakan di layar HP.
  function tickIndices(count) {
    if (count <= 1) return [0];
    const wanted = Math.min(4, count);
    const result = [];
    for (let i = 0; i < wanted; i += 1) {
      result.push(Math.round((i * (count - 1)) / (wanted - 1)));
    }
    return [...new Set(result)];
  }

  function moveActive(step) {
    if (!points.length) return;
    const next = active < 0 ? points.length - 1 : active + step;
    active = Math.min(points.length - 1, Math.max(0, next));
  }

  function handlePointer(event) {
    if (!points.length || plotWidth <= 0) return;
    const box = event.currentTarget.getBoundingClientRect();
    const ratio = (event.clientX - box.left - PAD.left) / plotWidth;
    active = Math.min(points.length - 1, Math.max(0, Math.round(ratio * (points.length - 1))));
  }

  function handleKey(event) {
    if (event.key === 'ArrowLeft') {
      moveActive(-1);
      event.preventDefault();
    } else if (event.key === 'ArrowRight') {
      moveActive(1);
      event.preventDefault();
    } else if (event.key === 'Escape') {
      active = -1;
    }
  }

  $: maxValue = niceMax(points.reduce((acc, item) => Math.max(acc, item.total), 0));
  $: plotWidth = Math.max(width - PAD.left - PAD.right, 1);
  $: plotHeight = Math.max(height - PAD.top - PAD.bottom, 1);
  $: baseline = PAD.top + plotHeight;
  $: coords = points.map((item, index) => ({
    ...item,
    x: PAD.left + (points.length > 1 ? (plotWidth * index) / (points.length - 1) : plotWidth / 2),
    y: baseline - (plotHeight * item.total) / maxValue
  }));
  $: linePath = coords.map((item, index) => `${index ? 'L' : 'M'}${item.x.toFixed(1)},${item.y.toFixed(1)}`).join(' ');
  $: areaPath =
    coords.length > 1
      ? `${linePath} L${coords[coords.length - 1].x.toFixed(1)},${baseline.toFixed(1)} L${coords[0].x.toFixed(1)},${baseline.toFixed(1)} Z`
      : '';
  $: yTicks = Number.isInteger(maxValue / 2) ? [0, maxValue / 2, maxValue] : [0, maxValue];
  $: xTicks = tickIndices(points.length);
  $: lastPoint = coords.length ? coords[coords.length - 1] : null;
  // Label langsung hanya dipasang di titik tertinggi. Menandai titik terakhir
  // sering menampilkan angka 0 pada hari yang belum ada scan-nya.
  $: peakPoint = coords.reduce((best, item) => (!best || item.total > best.total ? item : best), null);
  $: peakLabel = peakPoint && peakPoint.total > 0 ? peakPoint : null;
  $: peakLabelX = peakLabel
    ? Math.min(Math.max(peakLabel.x, PAD.left + 14), Math.max(width - PAD.right - 14, PAD.left + 14))
    : 0;
  $: activePoint = active >= 0 && active < coords.length ? coords[active] : null;
  $: tipLeft = activePoint ? Math.min(Math.max(activePoint.x, 74), Math.max(width - 74, 74)) : 0;
  $: summary = points.length
    ? `Grafik garis ${valueLabel} harian dari ${formatLongDate(points[0].date)} sampai ${formatLongDate(points[points.length - 1].date)}.`
    : '';
</script>

<!--
  Plot sengaja bisa difokus dan menerima panah kiri/kanan supaya pengguna
  keyboard mendapat informasi yang sama dengan pengguna mouse. Nilai per
  tanggal juga tetap tersedia lewat tombol Tabel, jadi hover tidak pernah
  menjadi satu-satunya jalan membaca angka.
-->
<!-- svelte-ignore a11y_no_noninteractive_tabindex -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
  class="chart-plot"
  style={`height: ${height}px`}
  bind:clientWidth={width}
  role="img"
  tabindex="0"
  aria-label={summary}
  on:pointermove={handlePointer}
  on:pointerleave={() => (active = -1)}
  on:blur={() => (active = -1)}
  on:keydown={handleKey}
>
  {#if width > 0 && points.length}
    <svg width={width} height={height} aria-hidden="true">
      {#each yTicks as tick}
        <line
          class="chart-grid"
          x1={PAD.left}
          x2={width - PAD.right}
          y1={baseline - (plotHeight * tick) / maxValue}
          y2={baseline - (plotHeight * tick) / maxValue} />
        <text class="chart-axis-text" x={PAD.left - 8} y={baseline - (plotHeight * tick) / maxValue} text-anchor="end" dominant-baseline="middle">
          {tick}
        </text>
      {/each}

      {#if areaPath}
        <path d={areaPath} fill={color} fill-opacity="0.1" />
      {/if}
      {#if linePath}
        <path d={linePath} fill="none" stroke={color} stroke-width="2" stroke-linejoin="round" stroke-linecap="round" />
      {/if}

      {#each xTicks as index}
        <text class="chart-axis-text" x={coords[index].x} y={baseline + 17} text-anchor="middle">
          {formatShortDate(points[index].date)}
        </text>
      {/each}

      {#if activePoint}
        <line class="chart-crosshair" x1={activePoint.x} x2={activePoint.x} y1={PAD.top} y2={baseline} />
      {/if}

      {#if peakLabel}
        <circle cx={peakLabel.x} cy={peakLabel.y} r="4.5" fill={color} stroke="#ffffff" stroke-width="2" />
        <text class="chart-point-label" x={peakLabelX} y={peakLabel.y - 12} text-anchor="middle">{peakLabel.total}</text>
      {/if}
      {#if lastPoint && lastPoint !== peakLabel}
        <circle cx={lastPoint.x} cy={lastPoint.y} r="4.5" fill={color} stroke="#ffffff" stroke-width="2" />
      {/if}
      {#if activePoint && activePoint !== lastPoint && activePoint !== peakLabel}
        <circle cx={activePoint.x} cy={activePoint.y} r="4.5" fill={color} stroke="#ffffff" stroke-width="2" />
      {/if}
    </svg>

    {#if activePoint}
      <div class="chart-tip" style={`left: ${tipLeft}px; top: ${Math.max(activePoint.y - 14, 4)}px`}>
        <strong>{activePoint.total}</strong> {valueLabel}
        <span>{formatLongDate(activePoint.date)}</span>
      </div>
    {/if}
  {/if}
</div>
