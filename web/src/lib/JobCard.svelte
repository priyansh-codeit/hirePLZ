<script>
  import { ArrowUpRight, Bookmark, MapPin } from 'lucide-svelte';
  import { age, initials } from '$lib/api';
  let { job, saved = false, onSave, busy = false } = $props();
</script>

<article class="panel job-card">
  <div class="job-top">
    <span class="avatar">{initials(job.company)}</span><strong>{job.company}</strong><span class="muted">
      · {age(job.posted)}
    </span>
    {#if onSave}<button
        class="icon-button"
        type="button"
        aria-label={saved ? 'Saved to your board' : 'Save ' + job.title}
        aria-pressed={saved}
        disabled={busy || saved}
        onclick={() => onSave(job)}
      >
        <Bookmark size={17} fill={saved ? 'currentColor' : 'none'} />
      </button>{/if}
  </div>
  <h2><a href={'/jobs/' + job.id}>{job.title} <ArrowUpRight size={16} /></a></h2>
  <div class="job-meta">
    <MapPin size={15} />
    {[job.city, job.country].filter(Boolean).join(', ') || 'Location unavailable'}{#if job.mode}
      · {job.mode}{/if}{#if job.level}
      · {job.level}{/if}
  </div>
  <p class="job-description">
    {job.description || 'Read the original posting for the full role details.'}
  </p>
  <div class="tags">
    <span class="tag source">{job.demo ? 'Demo listing' : job.source}</span>{#if job.signal}<span
        class="tag"
      >
        {job.signal === 'relisted' ? 'Relisted multiple times' : 'Long-running listing'}
      </span>{/if}{#each (job.skills || []).slice(0, 6) as skill}<span class="tag">{skill}</span>{/each}
  </div>
</article>
