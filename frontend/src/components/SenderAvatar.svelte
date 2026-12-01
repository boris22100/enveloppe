<script lang="ts">
  let { name = '', email = '' }: { name?: string; email?: string } = $props();

  let initials = $derived.by(() => {
    const src = (name || email || '?').trim();
    const parts = src.split(/[\s.@_-]+/).filter(Boolean);
    if (parts.length >= 2) return (parts[0][0] + parts[1][0]).toUpperCase();
    return src.slice(0, 2).toUpperCase();
  });

  let bgColor = $derived.by(() => {
    const palette = ['#0D9488', '#2563EB', '#7C3AED', '#DB2777', '#D97706', '#059669', '#4F46E5'];
    let hash = 0;
    const str = email || name || 'x';
    for (let i = 0; i < str.length; i++) hash = str.charCodeAt(i) + ((hash << 5) - hash);
    return palette[Math.abs(hash) % palette.length];
  });
</script>

<div
  aria-hidden="true"
  class="flex h-10 w-10 shrink-0 items-center justify-center overflow-hidden rounded-lg text-xs font-bold text-white shadow-sm"
  style="background-color: {bgColor};"
>
  <span>{initials}</span>
</div>
