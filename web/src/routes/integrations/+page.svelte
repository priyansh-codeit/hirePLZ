<script>
  import { ArrowUpRight, BriefcaseBusiness, Code2, Plug } from 'lucide-svelte';
  import { page } from '$app/state';
  let endpoint = $derived(page.url.origin + '/api/v1/mcp');
</script>

<svelte:head><title>Integrations · HirePLZ</title></svelte:head>
<section class="shell page-section">
  <p class="eyebrow">HIREPLZ INTEGRATIONS</p>
  <h1 class="page-title">Take your search with you.</h1>
  <p class="page-intro">
    Connect an MCP client, open a job in the Chrome side panel, or build against the public catalog.
  </p>
  <div class="integration-grid">
    <article id="assistant" class="panel integration-card">
      <span class="feature-icon lavender"><Plug size={23} /></span>
      <h3>AI assistant</h3>
      <p>
        Connect an MCP client that supports Streamable HTTP. The public tool searches the job catalog.
      </p>
      <ol class="setup-list">
        <li>Open your client’s MCP settings.</li>
        <li>Add this server URL using Streamable HTTP.</li>
        <li>Try asking for remote backend roles in India.</li>
      </ol>
      <div class="code">{endpoint}</div>
    </article>
    <article id="browser" class="panel integration-card">
      <span class="feature-icon moss"><BriefcaseBusiness size={23} /></span>
      <h3>Chrome extension</h3>
      <p>
        Inspect the current posting, compare keywords with your skills, and fill name and email fields
        when you choose.
      </p>
      <ol class="setup-list">
        <li>Get the source from GitHub and open Chrome Extensions.</li>
        <li>Enable Developer mode and choose Load unpacked.</li>
        <li>Select the repository’s <code>extension/</code> directory.</li>
      </ol>
      <a class="text-link" href="https://github.com/priyansh-codeit/hirePLZ">
        Get the source <ArrowUpRight size={16} />
      </a>
    </article>
    <article class="panel integration-card">
      <span class="feature-icon"><Code2 size={23} /></span>
      <h3>Public API</h3>
      <p>
        Search with <code>q</code>, <code>country</code>, <code>city</code>, <code>mode</code>,
        <code>level</code>, <code>posted</code>, and pagination.
      </p>
      <a class="text-link" href="/api/v1/jobs?country=India&limit=5">
        View JSON response <ArrowUpRight size={16} />
      </a>
    </article>
  </div>
</section>
