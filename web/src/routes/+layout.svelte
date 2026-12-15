<script>
  import './app.css';
  let { children } = $props();
</script>

<svelte:head>
  <link rel="icon" href="/mark.svg" />
  <meta name="description" content="Find tech jobs, compare your CV and track applications with hireplz." />
</svelte:head>

{@render children()}
