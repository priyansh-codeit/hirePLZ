<script>
  import { ArrowUpRight, Bookmark, BriefcaseBusiness, CircleAlert, Clock3, MapPin } from 'lucide-svelte';
  import { age, logoStyle } from './ui.js';
  let { job, saved = false, open, toggle } = $props();
</script>

<article class="job-card">
  <div class="job-lead">
    <span class="company-mark" style={logoStyle(job.company)} aria-hidden="true">{job.company.slice(0, 1).toUpperCase()}</span>
    <div class="job-text">
      <button type="button" class="job-title" onclick={() => open(job)}>{job.title}</button>
      <div class="company-name">{job.company}</div>
    </div>
    <button type="button" class:marked={saved} class="icon-button bookmark" onclick={() => toggle(job)} aria-label={saved ? 'Remove saved job' : 'Save job'} aria-pressed={saved} title={saved ? 'Remove saved job' : 'Save job'}>
      <Bookmark size={19} fill={saved ? 'currentColor' : 'none'} />
    </button>
  </div>
  <div class="job-facts">
    {#if job.location}<span><MapPin size={14} />{job.location}</span>{/if}
    {#if job.mode}<span><BriefcaseBusiness size={14} />{job.mode}</span>{/if}
    <span class:fresh={!job.ghost}><Clock3 size={14} />{age(job.postedAt)}</span>
    {#if job.ghost}<span class="ghost" title="Listed for over 90 days"><CircleAlert size={14} />Older listing</span>{/if}
  </div>
  <div class="job-footer">
    <div class="chips">
      {#if job.level}<span class="chip level">{job.level}</span>{/if}
      {#each job.skills.slice(0, 3) as skill}<span class="chip">{skill}</span>{/each}
    </div>
    <button type="button" class="job-link" onclick={() => open(job)} aria-label={`View ${job.title} at ${job.company}`}><ArrowUpRight size={19} /></button>
  </div>
</article>
