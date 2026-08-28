<script>
  import { onMount } from "svelte";
  import { Camera, Check, Focus, ScanLine, Sun, X } from "lucide-svelte";
  import PhotoTips from "../../components/PhotoTips.svelte";
  import { assetUrl, getAppAssets } from "$lib/api";

  let assets = {};

  onMount(async () => {
    try {
      const items = await getAppAssets();
      assets = Object.fromEntries(
        (items ?? []).map((item) => [item.slug, item]),
      );
    } catch {
      assets = {};
    }
  });
</script>

<svelte:head>
  <title>Panduan Pengambilan Foto — TobacClassify</title>
</svelte:head>

<div class="container narrow page stack lg">
  <header class="page-header">
    <h1>Panduan Pengambilan Foto</h1>
    <p class="page-subtitle">
      Foto yang jelas membantu sistem mengenali pola daun dengan lebih baik.
    </p>
  </header>

  <section class="card">
    <div class="card-head">
      <h2><Camera size={18} /> Foto Daun Utuh</h2>
    </div>
    <div class="stack sm">
      <p class="small">
        Ambil satu daun secara utuh dari arah tegak lurus permukaan daun.
        Pastikan seluruh helai daun masuk ke dalam bingkai dan menjadi objek
        yang paling dominan.
      </p>
      <ul class="tips-list small">
        <li>
          <Focus size={15} /> <span>Jarak sekitar satu lengan dari daun.</span>
        </li>
        <li>
          <Focus size={15} />
          <span>Letakkan daun pada latar polos bila memungkinkan.</span>
        </li>
        <li>
          <Focus size={15} />
          <span>Hindari tangan atau benda lain menutupi daun.</span>
        </li>
      </ul>
    </div>
  </section>

  <section class="card">
    <div class="card-head">
      <h2><ScanLine size={18} /> Foto Close-up Gejala</h2>
    </div>
    <div class="stack sm">
      <p class="small">
        Jika gejala berupa bercak atau perubahan warna terlihat pada bagian
        tertentu, dekatkan kamera sampai gejala terlihat jelas tanpa kehilangan
        fokus.
      </p>
      <ul class="tips-list small">
        <li>
          <Focus size={15} />
          <span>Tahan kamera beberapa saat agar fokus terkunci.</span>
        </li>
        <li>
          <Focus size={15} />
          <span>Pastikan tepi bercak masih terlihat tajam.</span>
        </li>
        <li>
          <Focus size={15} />
          <span>Ambil ulang bila hasil terlihat buram.</span>
        </li>
      </ul>
    </div>
  </section>

  <section>
    <h2 class="section-title">
      <Sun size={18} /> Foto yang Baik dan yang Harus Dihindari
    </h2>

    <!-- Area contoh sengaja diisi lambang, bukan foto contoh buatan. Aset
         contoh yang sebenarnya bisa dipasang di sini tanpa mengubah tata letak. -->
    <div class="example-grid" style="margin-bottom: 14px">
      <div
        class="example-frame good"
        class:image-loaded={Boolean(assets.guide_example_good?.image_path)}
      >
        {#if assets.guide_example_good?.image_path}
          <img
            src={assetUrl(assets.guide_example_good.image_path)}
            alt="Contoh foto yang baik"
          />
        {:else}
          <Check size={30} />
        {/if}
        <span class="example-label">Contoh foto yang baik</span>
        <span class="example-hint">Satu daun dominan, tajam, cahaya cukup</span>
      </div>

      <div
        class="example-frame bad"
        class:image-loaded={Boolean(assets.guide_example_bad?.image_path)}
      >
        {#if assets.guide_example_bad?.image_path}
          <img
            src={assetUrl(assets.guide_example_bad.image_path)}
            alt="Contoh foto yang dihindari"
          />
        {:else}
          <X size={30} />
        {/if}
        <span class="example-label">Contoh foto yang dihindari</span>
        <span class="example-hint">Daun jauh, bertumpuk, gelap, atau blur</span>
      </div>
    </div>

    <PhotoTips />
  </section>

  <section class="card soft">
    <div class="card-head">
      <h2>Pencahayaan</h2>
    </div>
    <p class="small">
      Gunakan cahaya alami dan hindari memotret membelakangi matahari. Bayangan
      keras atau cahaya terlalu redup membuat warna daun berubah sehingga pola
      gejala lebih sulit dikenali.
    </p>
  </section>

  <div class="button-row two">
    <a class="button" href="/predict"
      ><ScanLine size={18} /> Mulai Identifikasi</a
    >
    <a class="button secondary" href="/diseases">Lihat Informasi Penyakit</a>
  </div>

  <p class="disclaimer">
    Sistem merupakan alat bantu identifikasi awal dan tidak menggantikan
    pemeriksaan penyuluh pertanian atau tenaga ahli.
  </p>
</div>
