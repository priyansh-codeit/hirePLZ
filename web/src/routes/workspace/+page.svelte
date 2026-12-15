<script>
  import {
    ArrowUpRight,
    Bell,
    Bookmark,
    BriefcaseBusiness,
    ChartNoAxesCombined,
    FileText,
    Inbox,
    LogOut,
    Printer,
    Sparkles,
  } from 'lucide-svelte';
  import { goto, invalidateAll } from '$app/navigation';
  import JobCard from '$lib/JobCard.svelte';
  import { request, searchURL, stageLabels } from '$lib/api';
  let { data } = $props();
  const tabs = [
    ['board', 'Applications', BriefcaseBusiness],
    ['searches', 'Saved searches', Bookmark],
    ['cv', 'My CV', FileText],
    ['inbox', 'Inbox', Inbox],
    ['assistant', 'Assistant', Sparkles],
    ['market', 'Market', ChartNoAxesCombined],
  ];
  let feedback = $state('');
  let failure = $state('');
  let pending = $state(false);
  let alertChannel = $state('none');
  let assistantMode = $state('search');
  let answer = $state(null);
  let marketDemo = $state(false);
  let tab = $derived(data.tab);
  let first = $derived(data.entries[0]);
  let second = $derived(data.entries[1]);
  let market = $derived((marketDemo ? second : first) || []);

  function fields(event) {
    event.preventDefault();
    return Object.fromEntries(new FormData(event.currentTarget));
  }
  async function action(path, method, body, message, refresh = true) {
    pending = true;
    failure = '';
    feedback = '';
    try {
      const res = await request(path, { method, body });
      if (refresh) await invalidateAll();
      feedback = message;
      return res;
    } catch (err) {
      failure = err.message;
      return null;
    } finally {
      pending = false;
    }
  }
  function updateApplication(event, item) {
    const values = fields(event);
    const reminder = values.reminder
      ? Math.floor(new Date(values.reminder + 'T00:00:00Z').getTime() / 1000)
      : 0;
    return action(
      '/applications/' + item.jobId,
      'PUT',
      { stage: values.stage, note: values.note, reminder },
      'Application updated.',
    );
  }
  function saveSearch(event) {
    const values = fields(event);
    const { name, channel, target, ...filters } = values;
    return action(
      '/searches',
      'POST',
      { name, channel, target: target || '', filters },
      'Search saved.',
    );
  }
  function saveProfile(event) {
    return action('/profile', 'PUT', fields(event), 'CV profile saved.');
  }
  async function addMessage(event) {
    const form = event.currentTarget;
    if (await action('/inbox', 'POST', fields(event), 'Message linked to application.')) form.reset();
  }
  async function ask(event) {
    const input = fields(event);
    answer = null;
    const response = await action('/assistant', 'POST', input, '', false);
    if (response) answer = response.data;
  }
  async function signOut() {
    if (await action('/auth/logout', 'POST', undefined, '', false)) {
      await invalidateAll();
      await goto('/');
    }
  }
  function reset() {
    feedback = '';
    failure = '';
    answer = null;
  }
</script>

<svelte:head><title>Workspace · HirePLZ</title></svelte:head>
<section class="shell page-section">
  <div class="section-heading workspace-controls">
    <div>
      <p class="eyebrow">HIREPLZ WORKSPACE</p>
      <h1 class="page-title">{tab === 'market' ? 'Job market.' : 'Your workspace.'}</h1>
    </div>
    {#if data.user}<button class="button secondary" type="button" disabled={pending} onclick={signOut}>
        <LogOut size={16} /> Sign out
      </button>{/if}
  </div>
  <nav class="workspace-tabs" aria-label="Workspace">
    {#each tabs as [id, label, Icon]}<a
        class="button secondary"
        class:selected={id === tab}
        aria-current={id === tab ? 'page' : undefined}
        href={'/workspace?tab=' + id}
        onclick={reset}
      >
        <Icon size={16} />
        {label}
      </a>{/each}
  </nav>

  {#if data.error || failure}<p class="notice error status-row workspace-controls" role="alert">
      {failure || data.error}
    </p>{/if}
  {#if feedback}<p class="notice status-row workspace-controls" role="status">{feedback}</p>{/if}

  {#if tab === 'board' && first}
    <p class="page-intro">Save roles from the catalog and update each application as it progresses.</p>
    {#if !first.length}<p class="empty">
        Your board is empty. <a class="text-link" href="/jobs">
          Explore jobs <ArrowUpRight size={15} />
        </a>
      </p>{/if}
    <div class="board">
      {#each Object.entries(stageLabels) as [stage, label]}
        {@const items = first.filter((item) => item.stage === stage)}
        <section class="stage" aria-label={label}>
          <h2 class="subheading">{label} <span class="count">{items.length}</span></h2>
          {#each items as item (item.jobId)}
            <div class="panel workspace-card">
              <h3><a href={'/jobs/' + item.jobId}>{item.job.title}</a></h3>
              <p class="muted">{item.job.company}</p>
              <form class="fields" onsubmit={(event) => updateApplication(event, item)}>
                <label>
                  Stage<select name="stage" value={item.stage}>
                    {#each Object.entries(stageLabels) as [id, text]}<option value={id}>
                        {text}
                      </option>{/each}
                  </select>
                </label>
                <label>Notes<textarea name="note" maxlength="4000" value={item.note}></textarea></label>
                <label>
                  Follow-up date<input
                    type="date"
                    name="reminder"
                    value={item.reminder
                      ? new Date(item.reminder * 1000).toISOString().slice(0, 10)
                      : ''}
                  />
                </label>
                {#if item.reminder && item.reminder <= Date.now() / 1000 && !['closed', 'offer'].includes(item.stage)}<span
                    class="tag"
                  >
                    Follow-up due
                  </span>{/if}
                <button class="button small" disabled={pending}>Update</button>
              </form>
              <button
                class="button small secondary job-actions"
                type="button"
                disabled={pending}
                onclick={() => {
                  if (confirm('Remove this application and its linked messages?'))
                    action('/applications/' + item.jobId, 'DELETE', undefined, 'Application removed.');
                }}
              >
                Remove
              </button>
            </div>
          {/each}
        </section>
      {/each}
    </div>
  {:else if tab === 'searches' && first}
    <div class="workspace-grid">
      <div>
        {#each first as item (item.id)}
          <article class="panel workspace-card">
            <h3>{item.name}</h3>
            <p class="muted">
              {[
                item.filters.q,
                item.filters.country,
                item.filters.city,
                item.filters.mode,
                item.filters.level,
              ]
                .filter(Boolean)
                .join(' · ') || 'All jobs'}
            </p>
            <div class="form-row job-actions">
              <a class="button small" href={searchURL(item.filters)}>
                Run search <ArrowUpRight size={15} />
              </a>
              <button
                class="button small secondary"
                type="button"
                disabled={pending}
                onclick={() => action('/searches/' + item.id, 'DELETE', undefined, 'Search removed.')}
              >
                Remove
              </button>
              {#if item.channel !== 'none'}<span class="tag">
                  <Bell size={14} />
                  {item.channel}
                </span>{/if}
            </div>
          </article>
        {:else}<p class="empty">
            Saved searches will appear here. You can save filters from the job catalog or create a search
            here.
          </p>{/each}
      </div>
      <form class="panel fields" onsubmit={saveSearch}>
        <h2 class="subheading">Create a saved search</h2>
        <label>Name<input name="name" required maxlength="100" /></label><label>
          Keywords<input name="q" maxlength="250" />
        </label>
        <label>
          Country<input name="country" value="India" placeholder="Leave blank for worldwide" />
        </label>
        <label>
          Alert channel<select name="channel" bind:value={alertChannel}>
            <option value="none">No alerts</option><option value="email">Email</option><option
              value="telegram"
            >
              Telegram
            </option>
          </select>
        </label>
        {#if alertChannel === 'email'}<label>
            Email recipient<input name="target" value={data.user.email} readonly />
          </label>{/if}
        {#if alertChannel === 'telegram'}<label>
            Telegram chat ID<input name="target" inputmode="numeric" pattern="[0-9]{(1, 20)}" required />
          </label>{/if}
        {#if alertChannel !== 'none'}<small class="muted">
            Delivery requires the deployment’s alert worker and a configured provider.
          </small>{/if}
        <button class="button" disabled={pending}>Save search</button>
      </form>
    </div>
  {:else if tab === 'cv' && first}
    <div class="workspace-grid print-layout">
      <form class="panel fields workspace-controls" onsubmit={saveProfile}>
        <h2 class="subheading">CV profile</h2>
        <label>Name<input name="name" value={first.name} maxlength="160" /></label>
        <label>
          Contact email<input name="email" type="email" value={first.email} maxlength="254" />
        </label>
        <label>
          Professional headline<input name="headline" value={first.headline} maxlength="240" />
        </label>
        <label>
          Skills, separated by commas<textarea name="skills" value={first.skills} maxlength="2000"
          ></textarea>
        </label>
        <label>
          Work and project experience<textarea
            name="experience"
            value={first.experience}
            maxlength="12000"></textarea>
        </label>
        <label>
          Education<textarea name="education" value={first.education} maxlength="4000"></textarea>
        </label>
        <div class="form-row">
          <button class="button" disabled={pending}>Save CV</button><button
            class="button secondary"
            type="button"
            onclick={() => window.print()}
          >
            <Printer size={16} /> Print or save PDF
          </button>
        </div>
      </form>
      <article class="resume panel">
        <h2>{first.name || 'Your name'}</h2>
        <p>{first.headline}</p>
        <p class="muted">{first.email}</p>
        {#if first.skills}<h3>Skills</h3>
          <p class="plain-text">{first.skills}</p>{/if}
        {#if first.experience}<h3>Experience</h3>
          <p class="plain-text">{first.experience}</p>{/if}
        {#if first.education}<h3>Education</h3>
          <p class="plain-text">{first.education}</p>{/if}
      </article>
    </div>
  {:else if tab === 'inbox' && first && second}
    <p class="page-intro">Link a recruiter’s reply to the application it belongs to.</p>
    <div class="workspace-grid">
      <div>
        {#each first as message (message.id)}
          <article class="panel workspace-card">
            <p class="muted">{second.find((item) => item.jobId === message.jobId)?.job.title}</p>
            <h3>{message.subject}</h3>
            <p class="muted">{message.sender}</p>
            <p class="plain-text">{message.body}</p>
          </article>
        {:else}<p class="empty">No recruiter messages have been added.</p>{/each}
      </div>
      {#if second.length}
        <form class="panel fields" onsubmit={addMessage}>
          <h2 class="subheading">Add a recruiter message</h2>
          <label>
            Application<select name="jobId" required>
              {#each second as item}<option value={item.jobId}>
                  {item.job.title} · {item.job.company}
                </option>{/each}
            </select>
          </label>
          <label>From<input name="sender" maxlength="254" /></label><label>
            Subject<input name="subject" required maxlength="300" />
          </label>
          <label>Message<textarea name="body" required maxlength="16000"></textarea></label><button
            class="button"
            disabled={pending}
          >
            Link message
          </button>
        </form>
      {:else}<p class="empty">Save a job or create an application before linking a message.</p>{/if}
    </div>
  {:else if tab === 'assistant' && first}
    <div class="workspace-grid">
      <form class="panel fields" onsubmit={ask}>
        <h2 class="subheading">Job search assistant</h2>
        <label>
          What do you need?<select
            name="mode"
            bind:value={assistantMode}
            onchange={() => (answer = null)}
          >
            <option value="search">Find jobs</option><option value="tailor">Tailor my CV</option><option
              value="interview"
            >
              Practice an interview
            </option>
          </select>
        </label>
        {#if assistantMode === 'search'}<label>
            Country<input name="country" value="India" placeholder="Blank for worldwide" />
          </label>{:else}
          <label>
            Role from your board<select name="jobId">
              <option value="">No role selected</option>{#each first as item}<option value={item.jobId}>
                  {item.job.title} · {item.job.company}
                </option>{/each}
            </select>
          </label>
          <small class="muted">
            Your request and selected role go to the configured AI provider. CV tailoring also shares
            your headline, skills, experience, and education.
          </small>
        {/if}
        <label>
          Request<textarea
            name="prompt"
            required
            maxlength="2500"
            placeholder={assistantMode === 'search'
              ? 'Backend fresher in Bengaluru'
              : 'What should we focus on?'}></textarea>
        </label>
        <button class="button" disabled={pending}>
          <Sparkles size={17} />
          {pending ? 'Working…' : 'Send request'}
        </button>
      </form>
      <div class="job-stack">
        {#if answer?.jobs}
          <p class="muted">{answer.total} matching {answer.total === 1 ? 'role' : 'roles'}</p>
          {#each answer.jobs as job (job.id)}<JobCard {job} />{:else}<p class="empty">
              Try fewer keywords or a different location.
            </p>{/each}
        {:else if answer?.answer}<div class="panel">
            <h2 class="subheading">Suggested next steps</h2>
            <p class="plain-text">{answer.answer}</p>
          </div>
        {:else}<p class="empty">Your results and suggestions appear here.</p>{/if}
      </div>
    </div>
  {:else if tab === 'market'}
    <div class="panel">
      <div class="result-bar">
        <h2 class="subheading">Open roles by city</h2>
        <label class="form-row">
          <input type="checkbox" bind:checked={marketDemo} /> Show demo data
        </label>
      </div>
      {#each market as row (row.city)}
        <div class="market-row">
          <a class="text-link" href={searchURL({ city: row.city, country: '' })}>{row.city}</a><meter
            aria-label={row.city + ' open roles'}
            min="0"
            max={market[0].count}
            value={row.count}
          ></meter><span>{row.count}</span>
        </div>
      {:else}<p class="empty">No listings are available for this view.</p>{/each}
    </div>
  {/if}
</section>
