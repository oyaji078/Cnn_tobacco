<script>
  import { createEventDispatcher } from 'svelte';
  import { ImagePlus } from 'lucide-svelte';

  export let label = 'Unggah Gambar';
  export let capture = false;
  export let variant = 'primary';

  const dispatch = createEventDispatcher();
  let inputEl;

  function openPicker() {
    inputEl?.click();
  }

  function handleFile(event) {
    const file = event.target.files?.[0];
    if (file) {
      dispatch('selected', { file });
    }
    event.target.value = '';
  }
</script>

<!-- Saat memanggil kamera bawaan, accept dibiarkan sesederhana mungkin.
     Sebagian browser Android mengabaikan atribut capture kalau daftar accept
     memuat ekstensi tambahan, sehingga yang terbuka justru pemilih berkas. -->
<input
  bind:this={inputEl}
  class="visually-hidden"
  type="file"
  accept={capture ? 'image/*' : 'image/*,.jpg,.jpeg,.png,.webp'}
  capture={capture ? 'environment' : undefined}
  on:change={handleFile}
/>

<button class={`button ${variant === 'secondary' ? 'secondary' : ''}`} type="button" on:click={openPicker}>
  <ImagePlus size={20} />
  {label}
</button>
