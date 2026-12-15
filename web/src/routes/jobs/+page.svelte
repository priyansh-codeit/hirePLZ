<script>
  import { Bookmark, Search, SlidersHorizontal } from 'lucide-svelte';
  import { goto, invalidateAll } from '$app/navigation';
  import JobCard from '$lib/JobCard.svelte';
  import { request, searchURL } from '$lib/api';
  let { data } = $props();
  let notice = $state('');
  let failure = $state('');
  let pending = $state('');
  let savingSearch = $state(false);
  let searchName = $state('');
  let filterURL = $derived(searchURL(data.filters));

  async function save(job) {
    if (!data.user) return goto('/signin?next=' + encodeURIComponent(filterURL));
    pending = job.id;
    failure = '';
    notice = '';
    try {
      await request('/applications/' + job.id, { method: 'PUT', body: { stage: 'saved' } });
      await invalidateAll();
      notice = 'Added to your application board.';
    } catch (error) {
      failure = error.message;
    } finally {
      pending = '';
    }
  }

  async function saveFilters(event) {
    event.preventDefault();
    if (!data.user) return goto('/signin?next=' + encodeURIComponent(filterURL));
    savingSearch = true;
    failure = '';
    notice = '';
    try {
      await request('/searches', {
        method: 'POST',
        body: { name: searchName.trim(), filters: data.filters, channel: 'none' },
      });
      notice = 'Search saved to your workspace.';
      searchName = '';
    } catch (error) {
      failure = error.message;
    } finally {
      savingSearch = false;
    }
  }
</script>

<svelte:head><title>Explore jobs · HirePLZ</title></svelte:head>
<section class="shell page-section">
  <p class="eyebrow">THE JOB CATALOG</p>
  <h1 class="page-title">Explore jobs.</h1>
  <p class="page-intro">
    Search tech roles by skill, title, or company. Start in India or browse worldwide.
  </p>
  {#key filterURL}
    <form action="/jobs" class="hero-search job-query" id="job-search">
      <Search size={20} /><label for="job-query" class="sr-only">Search jobs</label>
      <input
        id="job-query"
        name="q"
        value={data.filters.q}
        placeholder="Role, company, or skill"
        maxlength="250"
      /><button type="submit" class="button">Search</button>
    </form>
    <div class="job-search-grid">
      <aside class="panel filter-panel" aria-label="Job filters">
        <div class="result-bar">
          <strong><SlidersHorizontal size={16} /> Filters</strong><a class="text-link" href="/jobs">
            Reset
          </a>
        </div>
        <div class="fields">
          <label>
            Country or region<select name="country" form="job-search" value={data.filters.country}>
              <option value="India">India</option><option value="">Worldwide</option><option>
                United States
              </option><option>United Kingdom</option><option>Canada</option><option>
                Germany
              </option><option>Singapore</option>
            </select>
          </label>
          <label>
            City<input
              name="city"
              form="job-search"
              value={data.filters.city}
              placeholder="Any city"
              maxlength="80"
            />
          </label>
          <label>
            Work mode<select name="mode" form="job-search" value={data.filters.mode}>
              <option value="">Any</option><option>Remote</option><option>Hybrid</option><option>
                On-site
              </option>
            </select>
          </label>
          <label>
            Seniority<select name="level" form="job-search" value={data.filters.level}>
              <option value="">Any</option><option>Intern</option><option>Junior</option><option>
                Mid-level
              </option><option>Senior</option><option>Staff</option>
            </select>
          </label>
          <label>
            Posted<select name="posted" form="job-search" value={data.filters.posted}>
              <option value="">Any time</option><option value="24h">Past 24 hours</option><option
                value="7d"
              >
                Past week
              </option><option value="30d">Past month</option>
            </select>
          </label>
          <label>
            Posting history<select name="signal" form="job-search" value={data.filters.signal}>
              <option value="">All postings</option><option value="hide">
                Exclude flagged postings
              </option>
            </select>
          </label>
          <button type="submit" class="button secondary" form="job-search">Apply filters</button>
        </div>
        <form class="fields" onsubmit={saveFilters}>
          {#if data.user}<label>
              Search name<input
                bind:value={searchName}
                required
                maxlength="100"
                placeholder="e.g. Bengaluru backend"
              />
            </label>{/if}
          <button class="button" type="submit" disabled={savingSearch}>
            <Bookmark size={16} /> Save search
          </button>
        </form>
      </aside>
      <div>
        <div class="result-bar">
          <strong>
            {data.meta.total.toLocaleString('en-IN')}
            {data.meta.total === 1 ? 'job' : 'jobs'}
            {data.filters.q ? 'matching “' + data.filters.q + '”' : ''}
          </strong>
          <label class="form-row">
            Sort <select
              name="sort"
              form="job-search"
              value={data.filters.sort}
              onchange={(event) => event.currentTarget.form.requestSubmit()}
            >
              <option value="">Newest</option><option value="oldest">Oldest</option><option
                value="title"
              >
                Title A–Z
              </option>
            </select>
          </label>
        </div>
        {#if data.error || failure}<p class="notice error status-row" role="alert">
            {failure || data.error}
          </p>{/if}
        {#if notice}<p class="notice status-row" role="status">{notice}</p>{/if}
        {#if data.jobs.length}
          <div class="job-stack">
            {#each data.jobs as job (job.id)}<JobCard
                {job}
                saved={data.saved.includes(job.id)}
                busy={pending === job.id}
                onSave={save}
              />{/each}
          </div>
          {#if data.meta.total > data.meta.limit}
            <nav class="form-row pagination" aria-label="Result pages">
              {#if data.meta.page > 1}<a
                  class="button secondary"
                  href={searchURL({ ...data.filters, page: data.meta.page - 1 })}
                >
                  Previous
                </a>{/if}
              <span>Page {data.meta.page} of {Math.ceil(data.meta.total / data.meta.limit)}</span>
              {#if data.meta.page * data.meta.limit < data.meta.total}<a
                  class="button secondary"
                  href={searchURL({ ...data.filters, page: data.meta.page + 1 })}
                >
                  Next
                </a>{/if}
            </nav>
          {/if}
        {:else if !data.error}
          <div class="empty">
            No jobs match these filters. <a class="text-link" href="/jobs?country=">
              Browse all locations
            </a>.
          </div>
        {/if}
      </div>
    </div>
  {/key}
</section>
