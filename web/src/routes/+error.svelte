<script>
  import { page } from '$app/state';
</script>

<svelte:head><title>{page.status} · HirePLZ</title></svelte:head>
<section class="shell page-section">
  <h1 class="page-title">{page.status === 404 ? 'Page not found.' : 'Something went wrong.'}</h1>
  <p class="page-intro">{page.error?.message}</p>
  <a class="button" href="/jobs">Explore jobs</a>
</section>
