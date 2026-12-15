<script>
  import {
    ArrowDown,
    ArrowRight,
    ArrowUpRight,
    Bell,
    Bookmark,
    BriefcaseBusiness,
    Check,
    CircleDot,
    FileText,
    Globe2,
    Layers3,
    Plug,
    Radar,
    Search,
    Sparkles,
  } from 'lucide-svelte';
  import { age, initials, searchURL } from '$lib/api';
  let { data } = $props();
  const suggestions = ['Backend fresher in Bengaluru', 'Remote React', 'Data analyst', 'ML intern'];
  const features = [
    {
      title: 'Find your next role',
      text: 'Search in plain words and narrow results by location, work mode, and seniority.',
      icon: Search,
      href: '/jobs',
    },
    {
      title: 'Stay on the shortlist',
      text: 'Save searches and track applications, interviews, and follow-ups in one board.',
      icon: Bookmark,
      href: '/workspace?tab=board',
    },
    {
      title: 'See where you fit',
      text: 'Compare the skills in your CV with the requirements on a posting.',
      icon: FileText,
      href: '/workspace?tab=cv',
    },
    {
      title: 'Take it with you',
      text: 'Search from an MCP client or review an application in the browser side panel.',
      icon: Plug,
      href: '/integrations',
    },
  ];
</script>

<svelte:head>
  <title>HirePLZ · Find work worth applying for</title><meta
    name="description"
    content="An India-first tech job search and application workspace powered by company careers pages."
  />
</svelte:head>

<section class="hero">
  <div class="shell hero-grid">
    <div class="hero-copy">
      <p class="eyebrow"><span class="pulse"></span> INDIA-FIRST TECH JOB SEARCH</p>
      <h1>Find work worth <em>applying for.</em></h1>
      <p class="hero-description">
        Search company careers pages, see how your skills fit, and keep every application in one place.
      </p>
      <form action="/jobs" class="hero-search">
        <label class="sr-only" for="hero-query">Search jobs</label>
        <Search size={21} /><input id="hero-query" name="q" placeholder="Backend fresher in Bengaluru" />
        <button class="button" type="submit">Search <ArrowRight size={18} /></button>
      </form>
      <div class="suggestions">
        <span>Try a search</span>{#each suggestions as q}<a href={searchURL({ q, country: 'India' })}>
            {q}
          </a>{/each}
      </div>
    </div>
    <div class="radar-wrap">
      <div class="radar-paper">
        <div class="radar-top">
          <div class="radar-title">
            <span class="radar-icon"><Radar size={23} /></span>
            <div><strong>Job radar</strong><small>Latest in India</small></div>
          </div>
          <span class="radar-pill">
            <span class="pulse"></span>{!data.available
              ? 'Offline'
              : data.jobs.length && data.jobs.every((job) => job.demo)
                ? 'Demo feed'
                : 'Latest jobs'}
          </span>
        </div>
        <div class="radar-list">
          {#each data.jobs.slice(0, 3) as job, index (job.id)}
            <a href={'/jobs/' + job.id} class="radar-row">
              <span class={'avatar tone-' + index}>{initials(job.company)}</span>
              <span class="radar-role">
                <strong>{job.title}</strong><small>{job.company} · {job.city || job.country}</small>
              </span>
              <span class="radar-age">{age(job.posted)}</span><ArrowUpRight size={15} />
            </a>
          {:else}
            <p class="muted">
              {data.available
                ? 'New postings will appear here after ingestion.'
                : 'The job feed is temporarily unavailable.'}
            </p>
          {/each}
        </div>
        <div class="radar-bottom">
          <a href="/workspace?tab=cv" class="radar-tile lavender">
            <Sparkles size={17} /><span>
              <strong>Check your fit</strong><small>Build a skills profile</small>
            </span>
          </a>
          <a href="/workspace?tab=searches" class="radar-tile moss">
            <Bell size={17} /><span>
              <strong>Save a search</strong><small>Revisit your filters</small>
            </span>
          </a>
        </div>
        <a class="radar-link" href="/jobs">Browse the job feed <ArrowRight size={15} /></a>
      </div>
    </div>
  </div>
</section>

<div class="utility-strip">
  <div class="shell utility-inner">
    <span><BriefcaseBusiness size={18} /> Company careers pages</span>
    <span><Globe2 size={18} /> India and worldwide</span>
    <span><Layers3 size={18} /> Saved searches and applications</span>
    <a href="#tools">Explore the tools <ArrowDown size={16} /></a>
  </div>
</div>

<section id="tools" class="shell section">
  <div class="section-heading">
    <div>
      <p class="eyebrow">YOUR JOB SEARCH, IN ONE PLACE</p>
      <h2>From first look<br />to final interview.</h2>
    </div>
    <p>Find a role, prepare your CV, and keep track of what happens after you apply.</p>
  </div>
  <div class="feature-grid">
    {#each features as { title, text, icon: Icon, href }, index}
      <a {href} class="feature-card">
        <span class={'feature-icon tone-' + index}><Icon size={23} /></span>
        <h3>{title}</h3>
        <p>{text}</p>
        <ArrowUpRight class="feature-arrow" size={19} />
      </a>
    {/each}
  </div>
</section>

<section class="shell source-section">
  <div class="source-panel">
    <div>
      <p class="eyebrow"><CircleDot size={15} /> THE JOB CATALOG</p>
      <h2>Start at the source.</h2>
      <p>
        Browse roles collected from company hiring platforms and open the original listing when you’re
        ready to apply.
      </p>
      <a class="button lime" href="/jobs">Explore jobs <ArrowUpRight size={17} /></a>
    </div>
    <ul>
      <li><Check size={18} /> Original application links</li>
      <li><Check size={18} /> Duplicate listings grouped</li>
      <li><Check size={18} /> Closed roles removed from search</li>
      <li><Check size={18} /> Freshness and work-mode filters</li>
    </ul>
  </div>
</section>

<section class="shell section integrations-home">
  <div class="section-heading">
    <div>
      <p class="eyebrow">INTEGRATIONS</p>
      <h2>Take your search<br />where you work.</h2>
    </div>
    <a class="button secondary" href="/integrations">
      See setup instructions <ArrowUpRight size={17} />
    </a>
  </div>
  <div class="integration-grid">
    <a class="panel integration-card" href="/integrations#assistant">
      <span class="feature-icon lavender"><Plug size={23} /></span>
      <h3>Connect an AI assistant</h3>
      <p>Search the public catalog from an MCP-compatible client.</p>
      <span class="text-link">MCP setup <ArrowRight size={16} /></span>
    </a>
    <a class="panel integration-card" href="/integrations#browser">
      <span class="feature-icon moss"><BriefcaseBusiness size={23} /></span>
      <h3>Review jobs in Chrome</h3>
      <p>Read a listing and fill common fields from your browser side panel.</p>
      <span class="text-link">Install the extension <ArrowRight size={16} /></span>
    </a>
  </div>
</section>
