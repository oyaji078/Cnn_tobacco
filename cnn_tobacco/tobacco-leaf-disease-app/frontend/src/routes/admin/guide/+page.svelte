<script>
  import { onMount } from "svelte";
  import { ImagePlus, Trash2 } from "lucide-svelte";
  import Alert from "../../../components/Alert.svelte";
  import {
    assetUrl,
    deleteAppAssetPhoto,
    getAppAssets,
    uploadAppAssetPhoto,
  } from "$lib/api";
  import { adminRequest } from "$lib/stores/admin";

  let assets = [];
  let loading = true;
  let error = "";
  let notice = "";

  async function load() {
    const result = await adminRequest(getAppAssets);
    loading = false;
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }
    assets = result.data ?? [];
  }

  function flash(message) {
    notice = message;
    setTimeout(() => (notice = ""), 3500);
  }

  async function handlePhoto(event, asset) {
    const file = event.currentTarget.files?.[0];
    if (!file) return;
    const result = await adminRequest(() =>
      uploadAppAssetPhoto(asset.slug, file),
    );
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }
    assets = assets.map((item) =>
      item.slug === asset.slug
        ? { ...item, image_path: result.data.image_path }
        : item,
    );
    flash("Foto panduan diperbarui.");
  }

  async function removePhoto(asset) {
    if (!confirm(`Hapus foto "${asset.label}"?`)) return;
    const result = await adminRequest(() => deleteAppAssetPhoto(asset.slug));
    if (result.unauthorized) return;
    if (result.error) {
      error = result.error;
      return;
    }
    assets = assets.map((item) =>
      item.slug === asset.slug ? { ...item, image_path: "" } : item,
    );
    flash("Foto panduan dihapus.");
  }

  onMount(load);
</script>

<div class="stack lg">
  <header class="page-header">
    <h1>Kelola Foto Panduan</h1>
    <p class="page-subtitle">
      Atur dua foto contoh yang ditampilkan pada halaman Panduan Pengambilan
      Foto.
    </p>
  </header>

  {#if notice}<Alert tone="success">{notice}</Alert>{/if}
  {#if error}<Alert tone="error">{error}</Alert>{/if}

  {#if loading}
    <p class="muted">Memuat data...</p>
  {:else}
    <div class="admin-list">
      {#each assets as asset (asset.slug)}
        <section class="card">
          <div class="card-head">
            <div>
              <p class="eyebrow">{asset.slug}</p>
              <h2>{asset.label}</h2>
            </div>
          </div>
          <p class="small muted">{asset.description}</p>
          {#if asset.image_path}
            <img
              class="admin-photo-preview guide-photo-preview"
              src={assetUrl(asset.image_path)}
              alt={asset.label}
            />
          {:else}
            <p class="muted small">
              Belum ada foto. Halaman panduan menampilkan ilustrasi bawaan.
            </p>
          {/if}
          <div class="button-row" style="margin-top: 14px">
            <label class="button secondary" for={`asset-${asset.slug}`}>
              <ImagePlus size={16} />
              {asset.image_path ? "Ganti foto" : "Unggah foto"}
            </label>
            <input
              id={`asset-${asset.slug}`}
              class="sr-only"
              type="file"
              accept="image/jpeg,image/png,image/webp"
              on:change={(event) => handlePhoto(event, asset)}
            />
            {#if asset.image_path}
              <button
                class="button ghost"
                type="button"
                on:click={() => removePhoto(asset)}
                ><Trash2 size={16} /> Hapus foto</button
              >
            {/if}
          </div>
        </section>
      {/each}
    </div>
  {/if}
</div>
