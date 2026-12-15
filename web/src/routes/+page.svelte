<script>
  import { onMount, tick, untrack } from 'svelte';
  import { ArrowDown, ArrowDownRight, ArrowLeft, ArrowRight, ArrowUpRight, Bell, Bookmark, BriefcaseBusiness, ChartNoAxesCombined, ChevronDown, CircleHelp, Compass, FileText, Globe2, Inbox, ListFilter, MapPin, Menu, Plus, Radar, Search, Sparkles, X, Zap } from 'lucide-svelte';
  import JobCard from '$lib/JobCard.svelte';
  import { age, api, emptyCV, levels, locations, logoStyle, modes, stages, types, uid } from '$lib/ui.js';

  let { data } = $props();
  const initial = untrack(() => $state.snapshot(data));
  let jobs = $state(initial.list?.data || []);
  let meta = $state(initial.list?.meta || { total: 0, page: 1, limit: 12 });
  let session = $state(initial.session || { user: null, demo: false, ai: false });
  let records = $state(initial.workspace || []);
  let selected = $state(initial.job || null);
  let modal = $state(initial.job ? 'job' : '');
  let dialogs = $state();
  let view = $state('discover');
  let q = $state(initial.params.q || '');
  let country = $state(initial.params.country || 'India');
  let location = $state(initial.params.location || '');
  let mode = $state(initial.params.mode || '');
  let level = $state(initial.params.level || '');
  let type = $state(initial.params.type || '');
  let fresh = $state(initial.params.fresh === 'true');
  let sort = $state(initial.params.sort || 'newest');
  let busy = $state(false);
  let actionBusy = $state(false);
  let filtersOpen = $state(false);
  let menuOpen = $state(false);
  let showError = $state(initial.list ? '' : 'The job catalogue is temporarily unavailable.');
  let notice = $state('');
  let modalError = $state('');
  let cv = $state({ ...emptyCV, ...(initial.workspace || []).find((record) => record.kind === 'cv')?.payload });
  let tailoringJob = $state(null);
  let cvTemplate = $state('classic');
  let score = $state(null);
  let analytics = $state(null);
  let authMode = $state('login');
  let email = $state('');
  let password = $state('');
  let searchName = $state('');
  let channel = $state('in-app');
  let chatId = $state('');
  let draft = $state({ title: '', company: '', stage: 'Applied', reminder: '', notes: '', jobId: '' });
  let draftID = $state('');
  let reply = $state({ from: '', subject: '', text: '', applicationId: '' });
  let prompt = $state('');
  let transcript = $state([]);
  let savedSearchMatches = $state(null);
  let pending = null;
  let requestID = 0;
  let notifyTimer;
  let focusReturn;

  const navigation = [
    { key: 'discover', label: 'Discover', icon: Compass },
    { key: 'saved', label: 'Saved', icon: Bookmark },
    { key: 'tracker', label: 'Tracker', icon: BriefcaseBusiness },
    { key: 'cv', label: 'CV Studio', icon: FileText }
  ];
  const resources = [
    { key: 'analytics', label: 'Market pulse', icon: ChartNoAxesCombined },
    { key: 'inbox', label: 'Inbox', icon: Inbox },
    { key: 'assistant', label: 'Assistant', icon: Sparkles }
  ];
  let appliedFilters = $derived([location, mode, level, type, fresh].filter(Boolean).length);
  let saved = $derived(records.filter((entry) => entry.kind === 'bookmark'));
  let alerts = $derived(records.filter((entry) => entry.kind === 'search'));
  let applications = $derived(records.filter((entry) => entry.kind === 'application'));
  let replies = $derived(records.filter((entry) => entry.kind === 'inbox'));
  let spotlight = $derived(jobs.slice(0, 3));

  function flash(message) {
    notice = message;
    clearTimeout(notifyTimer);
    notifyTimer = setTimeout(() => notice = '', 4300);
  }

  function updateJobURL(id) {
    const url = new URL(window.location.href);
    if (id) url.searchParams.set('job', id);
    else url.searchParams.delete('job');
    window.history.replaceState(window.history.state, '', url);
  }

  function paramsFor(page = 1) {
    const params = new URLSearchParams();
    for (const [key, value] of Object.entries({ q: q.trim(), country, location, mode, level, type, sort: sort === 'newest' ? '' : sort, fresh: fresh ? 'true' : '', page: page > 1 ? page : '' })) {
      if (value) params.set(key, String(value));
    }
    return params;
  }

  async function find(page = 1, append = false) {
    const id = ++requestID;
    busy = true;
    showError = '';
    const params = paramsFor(page);
    if (!append) {
      const url = new URL(window.location.href);
      url.search = String(params);
      window.history.replaceState(window.history.state, '', url);
    }
    params.set('limit', '12');
    try {
      const response = await api('/jobs?' + params);
      if (id !== requestID) return;
      jobs = append ? [...jobs, ...response.data] : response.data;
      meta = response.meta;
    } catch (error) {
      if (id === requestID) showError = error.message;
    } finally {
      if (id === requestID) busy = false;
    }
  }

  function clearFilters() {
    q = ''; country = 'India'; location = ''; mode = ''; level = ''; type = ''; fresh = false; sort = 'newest';
    find();
  }

  function openModal(name) {
    if (!modal) focusReturn = document.activeElement;
    modalError = '';
    modal = name;
  }

  function closeModal() {
    if (selected) updateJobURL('');
    modal = '';
    selected = null;
    score = null;
    modalError = '';
    pending = null;
    tick().then(() => focusReturn?.focus());
  }

  $effect(() => {
    if (dialogs && modal && !dialogs.open) dialogs.showModal();
    if (dialogs && !modal && dialogs.open) dialogs.close();
  });

  function openJob(job) {
    selected = job;
    score = null;
    updateJobURL(job.id);
    openModal('job');
  }

  async function refreshWorkspace() {
    records = (await api('/workspace')).data;
    const profile = records.find((entry) => entry.kind === 'cv');
    if (profile) cv = { ...emptyCV, ...profile.payload };
  }

  async function withUser(action) {
    if (session.user) return action();
    if (session.demo) {
      const result = await api('/session/demo', { method: 'POST' });
      session = result.data;
      return action();
    }
    pending = action;
    openModal('auth');
  }

  async function saveRecord(kind, id, payload) {
    const response = await api(`/workspace/${kind}/${id}`, { method: 'PUT', body: JSON.stringify(payload) });
    records = [{ kind, id, payload: response.data }, ...records.filter((entry) => entry.kind !== kind || entry.id !== id)];
    return response.data;
  }

  async function removeRecord(kind, id) {
    await api(`/workspace/${kind}/${id}`, { method: 'DELETE' });
    records = records.filter((entry) => entry.kind !== kind || entry.id !== id);
  }

  async function runAction(action) {
    if (actionBusy) return;
    actionBusy = true;
    modalError = '';
    try { await action(); }
    catch (error) { if (modal) modalError = error.message; else flash(error.message); }
    finally { actionBusy = false; }
  }

  const isSaved = (job) => saved.some((entry) => entry.id === job.id);

  function toggle(job) {
    return runAction(() => withUser(async () => {
      if (isSaved(job)) { await removeRecord('bookmark', job.id); flash('Removed from saved jobs.'); }
      else { await saveRecord('bookmark', job.id, {}); flash('Job saved.'); }
    }));
  }

  function navigate(destination) {
    if (view !== destination) window.location.hash = destination === 'discover' ? '' : destination;
    showView(destination);
  }

  function showView(destination) {
    if (view === destination) return;
    view = destination;
    menuOpen = false;
    savedSearchMatches = null;
    window.scrollTo({ top: 0, behavior: 'instant' });
    if (destination === 'analytics') {
      analytics = null;
      api('/analytics?country=' + encodeURIComponent(country)).then((result) => analytics = result.data)
        .catch((error) => flash(error.message));
    }
  }

  onMount(() => {
    const sync = () => {
      const hash = window.location.hash.slice(1);
      showView([...navigation, ...resources].some((entry) => entry.key === hash) ? hash : 'discover');
    };
    sync();
    window.addEventListener('hashchange', sync);
    return () => { window.removeEventListener('hashchange', sync); clearTimeout(notifyTimer); };
  });

  async function authenticate(event) {
    event.preventDefault();
    await runAction(async () => {
      session = (await api('/auth/' + authMode, { method: 'POST', body: JSON.stringify({ email, password }) })).data;
      await refreshWorkspace();
      const next = pending;
      closeModal(); password = '';
      if (next) await next();
      flash('Signed in.');
    });
  }

  function logout() {
    runAction(async () => {
      await api('/auth/logout', { method: 'POST' });
      session = { ...session, user: null };
      records = []; cv = { ...emptyCV }; transcript = []; score = null; savedSearchMatches = null;
      closeModal(); flash('Signed out.');
    });
  }

  function editApplication(entry = null, job = null) {
    draftID = entry?.id || job?.id || uid();
    draft = entry ? { ...entry.payload } : {
      title: job?.title || '', company: job?.company || '', stage: 'Applied',
      reminder: '', notes: '', jobId: job?.id || ''
    };
    openModal('application');
  }

  function saveApplication(event) {
    event.preventDefault();
    const values = { ...draft };
    const id = draftID;
    runAction(() => withUser(async () => {
      await saveRecord('application', id, values);
      closeModal(); flash('Application saved.');
      navigate('tracker');
    }));
  }

  function changeStage(entry, stage) {
    runAction(async () => {
      await saveRecord('application', entry.id, { ...entry.payload, stage });
      flash('Stage updated.');
    });
  }

  function saveSearch(event) {
    event.preventDefault();
    const values = { name: searchName, channel, chatId, filters: { q, country, location, mode, level, type, fresh, sort } };
    runAction(() => withUser(async () => {
      await saveRecord('search', uid(), values);
      closeModal(); flash('Search alert saved.');
    }));
  }

  async function viewMatches(entry) {
    try {
      const query = new URLSearchParams();
      for (const [key, value] of Object.entries(entry.payload.filters)) if (value) query.set(key, String(value));
      query.set('limit', '100');
      const list = await api('/jobs?' + query);
      savedSearchMatches = { name: entry.payload.name, jobs: list.data };
    } catch (error) { flash(error.message); }
  }

  function prepareTailoring(job) {
    tailoringJob = job;
    closeModal();
    navigate('cv');
  }

  function prioritizeSkills() {
    const keywords = new Set(tailoringJob.skills.map((skill) => skill.toLowerCase()));
    const skills = cv.skills.split(',').map((skill) => skill.trim()).filter(Boolean);
    cv.skills = [...skills.filter((skill) => keywords.has(skill.toLowerCase())), ...skills.filter((skill) => !keywords.has(skill.toLowerCase()))].join(', ');
    flash('Relevant skills moved to the top of your draft.');
  }

  function scoreJob() {
    runAction(async () => {
      const text = [cv.skills, cv.summary, cv.experience, cv.education].filter(Boolean).join('\n');
      if (!text) { modalError = 'Add your experience or skills in CV Studio first.'; return; }
      score = (await api('/match', { method: 'POST', body: JSON.stringify({ jobId: selected.id, text }) })).data;
    });
  }

  function submitReply(event) {
    event.preventDefault();
    const values = { ...reply };
    runAction(() => withUser(async () => {
      const result = await api('/inbox/import', { method: 'POST', body: JSON.stringify(values) });
      await refreshWorkspace();
      reply = { from: '', subject: '', text: '', applicationId: '' };
      closeModal(); flash(result.data.applicationId ? 'Reply linked to your application.' : 'Reply imported.');
    }));
  }

  function sendPrompt(event) {
    event.preventDefault();
    const message = prompt.trim();
    if (!message) return;
    runAction(() => withUser(async () => {
      prompt = '';
      transcript = [...transcript, { role: 'You', text: message }];
      try {
        const result = await api('/assistant', { method: 'POST', body: JSON.stringify({ message, country }) });
        transcript = [...transcript, { role: 'hireplz', ...result.data }];
      } catch (error) {
        transcript = [...transcript, { role: 'hireplz', text: error.message }];
      }
    }));
  }

  function category(search, nextMode = '') {
    q = search; mode = nextMode; find();
  }

  function dismissBackdrop(event) {
    if (event.target === dialogs) closeModal();
  }

  function dateLabel(date) {
    return new Intl.DateTimeFormat('en-IN', { day: 'numeric', month: 'short', year: 'numeric', timeZone: 'UTC' }).format(new Date(date + 'T00:00:00Z'));
  }
</script>

<svelte:head><title>hireplz — Find your next role</title></svelte:head>

<div class="site-shell">
  <aside class:mobile-open={menuOpen} class="sidebar">
    <a class="brand" href="#discover" onclick={() => navigate('discover')}><img src="/mark.svg" alt="" />hireplz<span>.</span></a>
    <div class="sidebar-main">
      <div class="nav-group">
        <div class="nav-heading">WORKSPACE</div>
        {#each navigation as item}
          <button class:active={view === item.key} type="button" onclick={() => navigate(item.key)} aria-current={view === item.key ? 'page' : undefined}>
            <item.icon size={19} /><span>{item.label}</span>
            {#if item.key === 'saved' && saved.length}<small>{saved.length}</small>{/if}
          </button>
        {/each}
      </div>
      <div class="nav-group">
        <div class="nav-heading">EXPLORE</div>
        {#each resources as item}
          <button class:active={view === item.key} type="button" onclick={() => navigate(item.key)} aria-current={view === item.key ? 'page' : undefined}><item.icon size={19} /><span>{item.label}</span></button>
        {/each}
      </div>
    </div>
    <div class="sidebar-end">
      <a href="https://github.com/priyansh-codeit/hirePLZ" target="_blank" rel="noreferrer"><CircleHelp size={17} /> GitHub <ArrowUpRight size={14} /></a>
      <button class="account" onclick={() => { authMode = 'login'; openModal(session.user ? 'account' : 'auth'); }}>
        <span class="avatar">{session.user?.email ? session.user.email.slice(0, 1).toUpperCase() : 'G'}</span>
        <span class="account-label"><strong>{session.user?.email ? session.user.email.split('@')[0] : 'Guest'}</strong><small>{session.user ? 'Your workspace' : 'Sign in'}</small></span>
        <ChevronDown size={14} />
      </button>
    </div>
  </aside>
  {#if menuOpen}<button class="menu-veil" type="button" aria-label="Close navigation" onclick={() => menuOpen = false}></button>{/if}

  <main>
    <header class="topbar">
      <div class="breadcrumb">
        <button class="icon-button menu-button" type="button" onclick={() => menuOpen = !menuOpen} aria-label="Toggle navigation" aria-expanded={menuOpen}><Menu size={22} /></button>
        <span>Workspace</span><span class="slash">/</span><strong>{[...navigation, ...resources].find((item) => item.key === view)?.label || 'Discover'}</strong>
      </div>
      <div class="top-actions">
        {#if session.demo}<span class="demo-label"><span></span> Demo catalogue</span>{/if}
        <button class="icon-button top-bell" type="button" onclick={() => navigate('saved')} aria-label="See saved searches"><Bell size={20} /></button>
        <button class="button dark top-sign" type="button" onclick={() => { authMode = 'login'; openModal(session.user ? 'account' : 'auth'); }}>{session.user ? 'Account' : 'Sign in'} <ArrowUpRight size={15} /></button>
      </div>
    </header>

    <div class="content">
      {#if view === 'discover'}
        <section class="hero">
          <div class="hero-copy">
            <div class="hero-kicker"><Radar size={15} /> THE CAREER RADAR</div>
            <h1>Find work<br />worth <em>doing.</em></h1>
            <p>Tech jobs from company careers pages. India first, with the world one filter away.</p>
            <a class="hero-link" href="#job-board" onclick={(event) => { event.preventDefault(); document.getElementById('job-board')?.scrollIntoView({ behavior: 'smooth' }); }}>Explore jobs <ArrowDown size={16} /></a>
          </div>
          <div class="radar-art" aria-hidden="true">
            <div class="radar-grid"></div><div class="orbit orbit-one"></div><div class="orbit orbit-two"></div><div class="orbit orbit-three"></div><div class="radar-arm"></div>
            <span class="radar-point point-one"></span><span class="radar-point point-two"></span><span class="radar-point point-three"></span>
          </div>
          <div class="radar-feed">
            <div class="radar-heading"><span><span class="radar-dot"></span> JOB RADAR</span><span>{session.demo ? 'DEMO' : 'LATEST'}</span></div>
            {#each spotlight as item}
              <button type="button" class="radar-row" onclick={() => openJob(item)}><span><strong>{item.title}</strong><small>{item.company} · {item.location}</small></span><ArrowUpRight size={15} /></button>
            {:else}<div class="radar-row radar-empty">No matching roles</div>{/each}
          </div>
        </section>

        <section class="discovery" id="job-board">
          <form class="search-bar" onsubmit={(event) => { event.preventDefault(); find(); }}>
            <Search size={22} />
            <input aria-label="Search jobs" bind:value={q} placeholder="Try “backend fresher in Bengaluru”" />
            <label class="region"><Globe2 size={18} /><select aria-label="Region" bind:value={country} onchange={() => find()}><option value="India">India</option><option value="Global">Worldwide</option></select><ChevronDown size={14} /></label>
            <button type="submit" class="button lime">Search jobs <ArrowRight size={17} /></button>
          </form>
          <div class="quick-search"><span>Quick search</span><button onclick={() => category('backend')}>Backend</button><button onclick={() => category('frontend')}>Frontend</button><button onclick={() => category('data')}>Data</button><button onclick={() => category('', 'Remote')}>Remote</button></div>

          <div class="jobs-layout">
            <aside class:filters-open={filtersOpen} class="filter-panel" id="discovery-filters">
              <div class="filter-head"><h2><ListFilter size={18} /> Filters</h2><button class="text-button" onclick={clearFilters}>Reset</button></div>
              <label>Location<select aria-label="Location" bind:value={location} onchange={() => find()}><option value="">Any location</option>{#each locations as option}<option>{option}</option>{/each}</select></label>
              <fieldset><legend>Work mode</legend>
                <label class="check"><input type="radio" name="mode" checked={!mode} onchange={() => { mode = ''; find(); }} />Any mode</label>
                {#each modes as item}<label class="check"><input type="radio" name="mode" checked={mode === item} onchange={() => { mode = item; find(); }} />{item}</label>{/each}
              </fieldset>
              <label>Experience<select aria-label="Experience" bind:value={level} onchange={() => find()}><option value="">Any experience</option>{#each levels as option}<option>{option}</option>{/each}</select></label>
              <label>Job type<select aria-label="Job type" bind:value={type} onchange={() => find()}><option value="">Any job type</option>{#each types as option}<option>{option}</option>{/each}</select></label>
              <fieldset><legend>Posted</legend><label class="check"><input type="checkbox" bind:checked={fresh} onchange={() => find()} />Past 7 days</label></fieldset>
              <button class="button subtle alert-button" type="button" onclick={() => { searchName = q.trim() || (mode ? mode + ' jobs' : country + ' tech jobs'); channel = 'in-app'; openModal('save-search'); }}><Bell size={16} /> Save this search</button>
            </aside>

            <div class="results">
              <div class="results-head"><div><h2>Discover jobs</h2><p>{busy ? 'Searching…' : `${meta.total} ${meta.total === 1 ? 'role' : 'roles'}${country === 'India' ? ' in India' : ' worldwide'}`}{#if meta.filters?.location && !location} · {meta.filters.location}{/if}{#if meta.filters?.level && !level} · {meta.filters.level}{/if}{#if meta.filters?.mode && !mode} · {meta.filters.mode}{/if}</p></div>
                <div class="result-actions"><button type="button" class="button subtle mobile-filter" aria-controls="discovery-filters" aria-expanded={filtersOpen} onclick={() => filtersOpen = !filtersOpen}><ListFilter size={17} /> Filters{appliedFilters ? ' (' + appliedFilters + ')' : ''}</button>
                <label class="sort"><span>Sort by</span><select aria-label="Sort jobs" bind:value={sort} onchange={() => find()}><option value="newest">Newest</option><option value="relevance">Relevance</option>{#if session.semantic && session.user?.email}<option value="semantic">Semantic</option>{/if}<option value="oldest">Oldest</option><option value="title">Title</option></select></label></div>
              </div>
              {#if showError}
                <div class="empty"><CircleHelp size={27} /><h3>Couldn’t load jobs</h3><p>{showError}</p><button class="button subtle" onclick={() => find()}>Try again</button></div>
              {:else if jobs.length}
                <div class="job-list">
                  {#each jobs as job (job.id)}<JobCard {job} saved={isSaved(job)} open={openJob} {toggle} />{/each}
                </div>
                {#if jobs.length < meta.total}<button class="button subtle load-more" disabled={busy} onclick={() => find(meta.page + 1, true)}>Load more <ArrowDown size={16} /></button>{/if}
              {:else if !busy}
                <div class="empty"><Search size={30} /><h3>No jobs found</h3><p>Try a shorter search or a broader location.</p><button type="button" class="button subtle" onclick={clearFilters}>Clear filters</button></div>
              {/if}
            </div>
          </div>
        </section>
      {:else if view === 'saved'}
        <header class="page-head"><div><p class="eyebrow">WORKSPACE</p><h1>Saved</h1><p>Keep track of promising roles and searches.</p></div><button class="button dark" onclick={() => { searchName = q.trim(); openModal('save-search'); }}><Plus size={17} /> New search alert</button></header>
        <section class="box"><h2><Bell size={19} /> Search alerts</h2>
          {#each alerts as entry (entry.id)}
            <div class="record-row"><div><strong>{entry.payload.name}</strong><small>{entry.payload.channel} · {entry.payload.filters.country || 'India'}</small></div><button class="button subtle" onclick={() => viewMatches(entry)}>View matches</button><button class="icon-button" aria-label="Delete search alert" onclick={() => runAction(() => removeRecord('search', entry.id))}><X size={17} /></button></div>
          {:else}<p class="muted">No saved searches yet.</p>{/each}
        </section>
        {#if savedSearchMatches}<section class="box"><h2>{savedSearchMatches.name}</h2><div class="job-list">{#each savedSearchMatches.jobs as job (job.id)}<JobCard {job} saved={isSaved(job)} open={openJob} {toggle} />{:else}<p class="muted">No matching jobs right now.</p>{/each}</div></section>{/if}
        <section class="box"><h2><Bookmark size={19} /> Saved jobs</h2><div class="job-list">
          {#each saved as entry (entry.id)}<JobCard job={entry.payload} saved open={openJob} {toggle} />{:else}<p class="muted">Bookmark a job from Discover to keep it here.</p>{/each}
        </div></section>
      {:else if view === 'tracker'}
        <header class="page-head"><div><p class="eyebrow">WORKSPACE</p><h1>Application tracker</h1><p>See where each application stands and when to follow up.</p></div><button class="button dark" onclick={() => editApplication()}><Plus size={17} /> Add application</button></header>
        {@const due = applications.filter((entry) => entry.payload.reminder && entry.payload.stage !== 'Closed' && entry.payload.reminder <= new Date().toLocaleDateString('sv-SE'))}
        {#if due.length}<div class="banner"><Bell size={19} /> {due.length} {due.length === 1 ? 'follow-up is' : 'follow-ups are'} due.</div>{/if}
        <div class="tracker">
          {#each stages as stage}
            {@const column = applications.filter((entry) => entry.payload.stage === stage)}
            <section class="column"><h2>{stage}<span>{column.length}</span></h2>
              {#each column as entry (entry.id)}
                <article class="application-card"><button class="job-title" onclick={() => editApplication(entry)}>{entry.payload.title}</button><p>{entry.payload.company}</p>
                  {#if entry.payload.reminder}<small><Bell size={13} />{dateLabel(entry.payload.reminder)}</small>{/if}
                  <select aria-label={`Stage for ${entry.payload.title}`} value={stage} onchange={(event) => changeStage(entry, event.currentTarget.value)}>{#each stages as option}<option>{option}</option>{/each}</select>
                </article>
              {:else}<p class="muted column-empty">No applications</p>{/each}
            </section>
          {/each}
        </div>
      {:else if view === 'cv'}
        <header class="page-head"><div><p class="eyebrow">WORKSPACE</p><h1>CV Studio</h1><p>Build a CV and compare its skills with a posting.</p></div><button class="button dark" onclick={() => window.print()}><FileText size={17} /> Print / Save PDF</button></header>
        {#if tailoringJob}
          <div class="banner"><span>Tailoring for {tailoringJob.title} at {tailoringJob.company}</span><button class="button subtle" onclick={prioritizeSkills} disabled={!cv.skills.trim()}>Prioritize matching skills</button><button class="icon-button" aria-label="Clear tailoring target" onclick={() => tailoringJob = null}><X size={16} /></button></div>
        {/if}
        <div class="cv-layout">
          <form class="box form" onsubmit={(event) => { event.preventDefault(); const profile = { ...cv }; runAction(() => withUser(async () => { await saveRecord('cv', 'profile', profile); flash('CV saved.'); })); }}>
            <h2>Your profile</h2>
            <label>Full name<input bind:value={cv.name} maxlength="160" placeholder="Your name" /></label>
            <label>Contact details<input bind:value={cv.contact} maxlength="240" placeholder="Email · portfolio · city" /></label>
            <label>Headline<input bind:value={cv.headline} maxlength="160" placeholder="e.g. Software Engineer" /></label>
            <label>Summary<textarea bind:value={cv.summary} rows="3" maxlength="3000"></textarea></label>
            <label>Skills<input bind:value={cv.skills} maxlength="2000" placeholder="Go, PostgreSQL, React" /></label>
            <label>Experience<textarea bind:value={cv.experience} rows="5" maxlength="12000"></textarea></label>
            <label>Education<textarea bind:value={cv.education} rows="3" maxlength="4000"></textarea></label>
            <button class="button dark" type="submit" disabled={actionBusy}>Save CV</button>
          </form>
          <div><label class="template-label">Template <select bind:value={cvTemplate}><option value="classic">Classic</option><option value="compact">Compact</option></select></label>
            <article class:compact-cv={cvTemplate === 'compact'} class="cv-paper">
              <h2>{cv.name || 'Your name'}</h2>
              {#if cv.headline}<strong>{cv.headline}</strong>{/if}{#if cv.contact}<p>{cv.contact}</p>{/if}
              {#each [['Summary', cv.summary], ['Skills', cv.skills], ['Experience', cv.experience], ['Education', cv.education]] as [label, value]}
                {#if value}<h3>{label}</h3><p>{value}</p>{/if}
              {/each}
            </article>
          </div>
        </div>
      {:else if view === 'analytics'}
        <header class="page-head"><div><p class="eyebrow">EXPLORE</p><h1>Market pulse</h1><p>Skills, work modes and locations across the current {country === 'India' ? 'India' : 'worldwide'} catalogue.</p></div></header>
        {#if analytics}<div class="analytics-grid">
          {#each [['Top skills', analytics.skills], ['Work modes', analytics.modes], ['Locations', analytics.locations]] as [title, counts]}
            <section class="box metrics"><h2>{title}</h2>
              {#each Object.entries(counts).sort((a, b) => b[1] - a[1]).slice(0, 8) as [label, count]}
                <div><span>{label}</span><strong>{count}</strong><progress max={Math.max(1, analytics.total)} value={count} aria-label={label}></progress></div>
              {:else}<p class="muted">No data available.</p>{/each}
            </section>
          {/each}
        </div>{:else}<div class="empty"><p>Loading market data…</p></div>{/if}
      {:else if view === 'inbox'}
        <header class="page-head"><div><p class="eyebrow">EXPLORE</p><h1>Recruiter inbox</h1><p>Import replies and link them to your applications.</p></div><button class="button dark" onclick={() => openModal('reply')}><Plus size={17} /> Import reply</button></header>
        <section class="box">
          {#each replies as entry (entry.id)}
            <details class="reply-item"><summary><strong>{entry.payload.subject}</strong><small>{entry.payload.company ? 'Linked to ' + entry.payload.company : 'Unlinked'}</small></summary><p>{entry.payload.from}</p><p class="preserve">{entry.payload.text}</p><button class="text-button" onclick={() => runAction(() => removeRecord('inbox', entry.id))}>Remove reply</button></details>
          {:else}<div class="empty"><Inbox size={26} /><h3>Your inbox is empty</h3><p>Import a recruiter reply to get started.</p></div>{/each}
        </section>
      {:else if view === 'assistant'}
        <header class="page-head"><div><p class="eyebrow">EXPLORE</p><h1>Career assistant</h1><p>{session.ai ? 'Search jobs or ask for interview preparation.' : 'Search the job catalogue in plain language.'}</p></div></header>
        <section class="box assistant-box">
          {#each transcript as message}
            <article class:mine={message.role === 'You'} class="message"><strong>{message.role}</strong><p class="preserve">{message.text}</p>
              {#if message.jobs}<div class="assistant-jobs">{#each message.jobs as job}<button type="button" onclick={() => openJob(job)}>{job.title} · {job.company} <ArrowUpRight size={15} /></button>{/each}</div>{/if}
            </article>
          {:else}<div class="empty"><Sparkles size={32} /><h3>What are you looking for?</h3><button class="button subtle" onclick={() => prompt = 'Find backend jobs in Bengaluru'}>Find backend jobs in Bengaluru <ArrowDownRight size={15} /></button></div>{/each}
          <form class="assistant-form" onsubmit={sendPrompt}><input aria-label="Message" placeholder="Ask about a role, skill or location" bind:value={prompt} maxlength="2000" required /><button class="button dark" type="submit" disabled={actionBusy}>Send <ArrowRight size={17} /></button></form>
        </section>
      {/if}
      <footer class="site-footer"><span>hireplz.</span><span>{session.demo ? 'Example listings for demonstration' : 'Jobs linked to company careers pages'}</span><a href="https://github.com/priyansh-codeit/hirePLZ" target="_blank" rel="noreferrer">Open source <ArrowUpRight size={14} /></a></footer>
    </div>
  </main>
</div>

<dialog bind:this={dialogs} oncancel={(event) => { event.preventDefault(); closeModal(); }} onclick={dismissBackdrop} aria-label="Workspace dialog">
  {#if modal}<div class="dialog-body">
    <button type="button" class="icon-button dialog-close" aria-label="Close dialog" onclick={closeModal}><X size={22} /></button>
    {#if modal === 'job' && selected}
      <div class="detail-heading"><span class="company-mark" style={logoStyle(selected.company)}>{selected.company[0]}</span><div><p>{selected.company}</p><h2>{selected.title}</h2></div></div>
      <div class="job-facts"><span><MapPin size={15} /> {selected.location || 'Location unspecified'}</span>{#if selected.mode}<span><BriefcaseBusiness size={15} />{selected.mode}</span>{/if}<span>{age(selected.postedAt)}</span></div>
      {#if selected.demo}<p class="banner">Sample listing. The company link opens its careers page.</p>{/if}
      {#if selected.ghost}<p class="banner">This listing is over 90 days old. Check availability on the company’s website.</p>{/if}
      <h3>About the role</h3><p class="description">{selected.description || 'See the source posting for details.'}</p>
      {#if selected.skills.length}<h3>Skills</h3><div class="chips">{#each selected.skills as skill}<span class="chip">{skill}</span>{/each}</div>{/if}
      {#if score}
        <section class="score"><h3>{score.total ? score.score + '% skill coverage' : 'No listed skills to score'}</h3><p>Matched: {score.matched.join(', ') || 'None'}</p><p>Gaps: {score.missing.join(', ') || 'None'}</p></section>
      {/if}
      <div class="dialog-actions"><a class="button lime" href={selected.url} target="_blank" rel="noopener noreferrer">{selected.demo ? 'Company careers' : 'View original posting'} <ArrowUpRight size={17} /></a><button class="button subtle" onclick={() => editApplication(applications.find((entry) => entry.id === selected.id), selected)}><Plus size={17} /> Track</button><button class="button subtle" disabled={actionBusy} onclick={scoreJob}><Zap size={16} /> Score CV</button><button class="button subtle" onclick={() => prepareTailoring(selected)}><FileText size={16} /> Tailor CV</button></div>
    {:else if modal === 'auth'}
      <h2>{authMode === 'register' ? 'Create an account' : 'Sign in'}</h2><p class="muted">Access your saved jobs, applications and CV.</p>
      <form class="form" onsubmit={authenticate}><label>Email<input type="email" bind:value={email} required autocomplete="email" /></label><label>Password<input type="password" bind:value={password} minlength="8" maxlength="72" required autocomplete={authMode === 'login' ? 'current-password' : 'new-password'} /></label>
        <div class="dialog-actions"><button type="submit" class="button dark" disabled={actionBusy}>{authMode === 'register' ? 'Create account' : 'Sign in'}</button>
        <button type="button" class="text-button" onclick={() => { authMode = authMode === 'login' ? 'register' : 'login'; modalError = ''; }}>{authMode === 'login' ? 'Create an account' : 'Back to sign in'}</button></div>
        {#if session.demo}<button type="button" class="button subtle" disabled={actionBusy} onclick={() => runAction(() => withUser(() => { closeModal(); flash('Demo workspace ready.'); }))}>Continue as guest</button>{/if}
      </form>
    {:else if modal === 'account'}
      <h2>Your account</h2><p>{session.user?.email || 'Guest workspace'}</p>
      <button class="button subtle" onclick={logout} disabled={actionBusy}>Sign out</button>
    {:else if modal === 'save-search'}
      <h2>Save this search</h2><p class="muted">Keep the current filters and choose a notification channel.</p>
      <form class="form" onsubmit={saveSearch}>
        <label>Name<input bind:value={searchName} maxlength="120" required /></label>
        <label>Delivery<select bind:value={channel}><option value="in-app">In app</option>{#if session.emailNotifications}<option value="email">Email</option>{/if}{#if session.telegramNotifications}<option value="telegram">Telegram</option>{/if}</select></label>
        {#if channel === 'telegram'}<label>Telegram chat ID<input bind:value={chatId} inputmode="numeric" required /></label>{/if}
        <button class="button dark" type="submit" disabled={actionBusy}>Save search</button>
      </form>
    {:else if modal === 'application'}
      <h2>{applications.some((entry) => entry.id === draftID) ? 'Edit application' : 'Track an application'}</h2>
      <form class="form" onsubmit={saveApplication}>
        <label>Job title<input bind:value={draft.title} required maxlength="160" /></label>
        <label>Company<input bind:value={draft.company} required maxlength="120" /></label>
        <label>Stage<select bind:value={draft.stage}>{#each stages as stage}<option>{stage}</option>{/each}</select></label>
        <label>Follow-up date<input type="date" bind:value={draft.reminder} /></label>
        <label>Notes<textarea bind:value={draft.notes} rows="3" maxlength="4000"></textarea></label>
        <div class="dialog-actions"><button class="button dark" type="submit" disabled={actionBusy}>Save application</button>
          {#if applications.some((entry) => entry.id === draftID)}<button type="button" class="text-button" onclick={() => runAction(async () => { await removeRecord('application', draftID); closeModal(); flash('Application removed.'); })}>Remove</button>{/if}
        </div>
      </form>
    {:else if modal === 'reply'}
      <h2>Import a recruiter reply</h2>
      <form class="form" onsubmit={submitReply}>
        <label>From<input bind:value={reply.from} maxlength="240" /></label>
        <label>Subject<input bind:value={reply.subject} required maxlength="400" /></label>
        <label>Message<textarea bind:value={reply.text} required rows="5" maxlength="12000"></textarea></label>
        <label>Application<select bind:value={reply.applicationId}><option value="">Try to match automatically</option>{#each applications as entry}<option value={entry.id}>{entry.payload.title} · {entry.payload.company}</option>{/each}</select></label>
        <button class="button dark" type="submit" disabled={actionBusy}>Import reply</button>
      </form>
    {/if}
    {#if modalError}<p class="error" role="alert">{modalError}</p>{/if}
  </div>{/if}
</dialog>

{#if notice}<div class="toast" role="status">{notice}<button class="icon-button" type="button" aria-label="Dismiss message" onclick={() => notice = ''}><X size={17} /></button></div>{/if}
