<script>
  import '@fontsource-variable/inter';
  import '../app.css';
  import { ArrowUpRight, Menu, X } from 'lucide-svelte';
  import { page } from '$app/state';
  let { data, children } = $props();
  let menuOpen = $state(false);
</script>

<a class="skip" href="#main">Skip to content</a>
<header class="masthead">
  <div class="shell mast-inner">
    <a class="brand" href="/" aria-label="HirePLZ home">
      <img src="/mark.svg" alt="" width="32" height="32" />hire<span>plz</span><b>.</b>
    </a>
    <button
      class="icon-button mobile-menu"
      type="button"
      aria-expanded={menuOpen}
      aria-label={menuOpen ? 'Close menu' : 'Open menu'}
      onclick={() => (menuOpen = !menuOpen)}
    >
      {#if menuOpen}<X size={20} />{:else}<Menu size={20} />{/if}
    </button>
    <nav class:open={menuOpen} aria-label="Main navigation">
      <a
        class:current={page.url.pathname.startsWith('/jobs')}
        href="/jobs"
        onclick={() => (menuOpen = false)}
      >
        Explore jobs
      </a>
      <a
        class:current={page.url.pathname === '/workspace'}
        href="/workspace"
        onclick={() => (menuOpen = false)}
      >
        Workspace
      </a>
      <a
        class:current={page.url.pathname === '/integrations'}
        href="/integrations"
        onclick={() => (menuOpen = false)}
      >
        Integrations
      </a>
    </nav>
    <a class="button small nav-action" href={data.user ? '/workspace' : '/signin'}>
      {data.user ? 'My board' : 'Sign in'}
      <ArrowUpRight size={15} />
    </a>
  </div>
</header>
<main id="main" tabindex="-1">{@render children()}</main>
<footer class="site-footer">
  <div class="shell footer-inner">
    <a class="brand" href="/">
      <img src="/mark.svg" alt="" width="28" height="28" />hire<span>plz</span><b>.</b>
    </a>
    <p>From the careers page to your shortlist.</p>
    <nav aria-label="Footer">
      <a href="/jobs">Jobs</a><a href="/integrations">Integrations</a><a
        href="https://github.com/priyansh-codeit/hirePLZ"
      >
        GitHub <ArrowUpRight size={13} />
      </a>
    </nav>
  </div>
</footer>
