<script>
  import { ArrowLeft, ArrowUpRight, Bookmark, MapPin, Sparkles } from 'lucide-svelte';
  import { goto, invalidateAll } from '$app/navigation';
  import { age, request, stageLabels } from '$lib/api';
  let { data } = $props();
  let job = $derived(data.job);
  let notice = $state('');
  let failure = $state('');
  let pending = $state(false);
  let fit = $state(null);

  async function act(action) {
    if (!data.user) return goto('/signin?next=' + encodeURIComponent('/jobs/' + job.id));
    pending = true;
    failure = '';
    notice = '';
    try {
      if (action === 'fit')
        fit = (await request('/fit', { method: 'POST', body: { jobId: job.id } })).data;
      else {
        await request('/applications/' + job.id, {
          method: 'PUT',
          body: {
            stage: action,
            note: data.application?.note || '',
            reminder: data.application?.reminder || 0,
          },
        });
        await invalidateAll();
        notice = 'Application board updated.';
      }
    } catch (error) {
      failure = error.message;
    } finally {
      pending = false;
    }
  }
</script>

<svelte:head><title>{job.title} at {job.company} · HirePLZ</title></svelte:head>
<section class="shell page-section detail">
  <a href="/jobs" class="text-link"><ArrowLeft size={16} /> All jobs</a>
  <h1 class="page-title">{job.title}</h1>
  <p class="subheading">{job.company}</p>
  <div class="job-meta">
    <MapPin size={17} />
    {[job.city, job.country, job.mode, job.level].filter(Boolean).join(' · ')} · {age(job.posted)}
  </div>
  <div class="job-actions">
    {#if job.demo}<span class="tag source">Demo listing</span>{:else if job.active && job.url}<a
        class="button"
        href={job.url}
        target="_blank"
        rel="noreferrer"
      >
        Open original posting <ArrowUpRight size={17} />
      </a>{:else}<span class="tag">Posting closed</span>{/if}
    {#if !data.application}<button
        class="button secondary"
        type="button"
        disabled={pending}
        onclick={() => act('saved')}
      >
        <Bookmark size={17} /> Save role
      </button>{:else}<a class="button secondary" href="/workspace?tab=board">
        <Bookmark size={17} />
        {stageLabels[data.application.stage]} on board
      </a>{/if}
    <button class="button secondary" type="button" disabled={pending} onclick={() => act('fit')}>
      <Sparkles size={16} /> Check CV fit
    </button>
  </div>
  {#if failure}<p class="notice error" role="alert">{failure}</p>{/if}{#if notice}<p
      class="notice"
      role="status"
    >
      {notice}
    </p>{/if}
  {#if fit}
    <div class="panel" aria-live="polite">
      <h2 class="subheading">
        {fit.score === null
          ? 'No structured skills available for this role'
          : fit.score + '% listed skills matched'}
      </h2>
      {#if fit.matched.length}<p>Matched skills · {fit.matched.join(', ')}</p>{/if}
      {#if fit.missing.length}<p>Skills missing from your profile · {fit.missing.join(', ')}</p>{/if}
      <a class="text-link" href="/workspace?tab=cv">Edit your CV profile <ArrowUpRight size={15} /></a>
    </div>
  {/if}
  {#if job.signal}<p class="notice">
      {job.signal === 'relisted'
        ? 'This posting has disappeared and returned at least twice in the catalog.'
        : 'This posting has a listing date at least 60 days old.'} Check the original posting for its current
      status.
    </p>{/if}
  <div class="panel">
    <h2 class="subheading">About the role</h2>
    <p class="detail-description">
      {job.description || 'Details are available on the company’s careers page.'}
    </p>
    {#if job.skills?.length}<div class="tags job-actions">
        {#each job.skills as skill}<span class="tag">{skill}</span>{/each}
      </div>{/if}
  </div>
</section>
