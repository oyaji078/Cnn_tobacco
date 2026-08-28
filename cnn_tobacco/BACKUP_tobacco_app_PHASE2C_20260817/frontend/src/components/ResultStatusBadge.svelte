<script>
  import { CircleCheck, CircleQuestionMark, TriangleAlert } from 'lucide-svelte';
  import { statusMeta } from '$lib/analysis';

  /** status: high_confidence | review_required | unknown */
  export let status = 'review_required';

  const ICONS = {
    high: CircleCheck,
    review: TriangleAlert,
    unknown: CircleQuestionMark
  };

  $: meta = statusMeta(status);
  $: icon = ICONS[meta.tone];
</script>

<span class={`result-status ${meta.tone}`}>
  <svelte:component this={icon} size={15} />
  {meta.label}
</span>
