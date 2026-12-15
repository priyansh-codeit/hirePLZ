<script>
  import { ArrowRight } from 'lucide-svelte';
  import { goto, invalidateAll } from '$app/navigation';
  import { page } from '$app/state';
  import { request } from '$lib/api';
  let email = $state('');
  let password = $state('');
  let create = $state(false);
  let pending = $state(false);
  let failure = $state('');
  async function submit(event) {
    event.preventDefault();
    pending = true;
    failure = '';
    try {
      await request('/auth/' + (create ? 'register' : 'login'), {
        method: 'POST',
        body: { email, password },
      });
      const url = new URL(page.url.searchParams.get('next') || '/workspace', page.url.origin);
      await invalidateAll();
      await goto(url.origin === page.url.origin ? url.pathname + url.search : '/workspace');
    } catch (error) {
      failure = error.message;
    } finally {
      pending = false;
    }
  }
</script>

<svelte:head><title>Sign in · HirePLZ</title></svelte:head>
<section class="shell page-section">
  <div class="panel signin-panel">
    <p class="eyebrow">YOUR WORKSPACE</p>
    <h1 class="page-title">{create ? 'Create an account.' : 'Welcome back.'}</h1>
    <p class="page-intro">Save roles, manage your CV, and track applications from any device.</p>
    <form class="fields" onsubmit={submit}>
      <label>
        Email<input type="email" bind:value={email} autocomplete="email" required maxlength="254" />
      </label>
      <label>
        Password<input
          type="password"
          bind:value={password}
          autocomplete={create ? 'new-password' : 'current-password'}
          minlength={create ? 10 : undefined}
          maxlength="72"
          required
        />
      </label>
      {#if create}<small class="muted">Use at least 10 characters.</small>{/if}
      {#if failure}<p class="notice error" role="alert">{failure}</p>{/if}
      <button class="button" disabled={pending}>
        {create ? 'Create account' : 'Sign in'}
        <ArrowRight size={17} />
      </button>
      <button
        type="button"
        class="button secondary"
        onclick={() => {
          create = !create;
          failure = '';
        }}
      >
        {create ? 'Use an existing account' : 'Create an account instead'}
      </button>
    </form>
  </div>
</section>
