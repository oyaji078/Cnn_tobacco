<script>
  import { Pill } from 'lucide-svelte';
  import { assetUrl } from '$lib/api';

  export let medicines = [];
</script>

{#if medicines.length === 0}
  <p class="muted small">Belum ada bahan pengendali yang terdaftar untuk kelas ini.</p>
{:else}
  <ul class="medicine-list">
    {#each medicines as item (item.id)}
      <li class="medicine-item">
        {#if item.photo_path}
          <img class="medicine-photo" src={assetUrl(item.photo_path)} alt={item.name} loading="lazy" />
        {:else}
          <span class="medicine-photo placeholder"><Pill size={20} /></span>
        {/if}
        <div class="medicine-body">
          <p class="medicine-name">{item.name}</p>
          {#if item.category}<span class="pill neutral tiny">{item.category}</span>{/if}
          {#if item.active_ingredient}
            <p class="medicine-meta">Bahan aktif: {item.active_ingredient}</p>
          {/if}
          {#if item.dosage}<p class="medicine-meta">Dosis: {item.dosage}</p>{/if}
          {#if item.usage_note}<p class="medicine-note">{item.usage_note}</p>{/if}
        </div>
      </li>
    {/each}
  </ul>

  <p class="disclaimer" style="margin-top: 12px">
    Penggunaan produk harus mengikuti label produk serta rekomendasi penyuluh atau tenaga ahli.
  </p>
{/if}
