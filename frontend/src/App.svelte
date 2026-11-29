<script lang="ts">
  import { onMount } from "svelte";
  import Wizard from "./Wizard.svelte";
  import Dashboard from "./Dashboard.svelte";
  import Settings from "./Settings.svelte";
  import { AppService, errText, normalize, type Config } from "./lib/api";

  let config = $state<Config | null>(null);
  let setUp = $state(false);
  let tab = $state<"dashboard" | "settings">("dashboard");
  let loadError = $state("");

  onMount(async () => {
    try {
      config = normalize(await AppService.GetConfig());
      setUp = await AppService.IsSetUp();
    } catch (e) {
      // A settings file that cannot be read is reported, never replaced.
      loadError = errText(e);
    }
  });
</script>

<main>
  {#if loadError}
    <div class="panel">
      <h2 class="error">Could not load settings</h2>
      <p>{loadError}</p>
    </div>
  {:else if config === null}
    <p class="muted">Loading...</p>
  {:else if !setUp}
    <Wizard bind:config onfinish={() => (setUp = true)} />
  {:else}
    <nav class="row">
      <button class:primary={tab === "dashboard"} onclick={() => (tab = "dashboard")}>Dashboard</button>
      <button class:primary={tab === "settings"} onclick={() => (tab = "settings")}>Settings</button>
    </nav>
    <!-- The Dashboard stays mounted while Settings is open: it owns the running
         fetch's progress and the summary the fetch returns, and unmounting it
         would drop both while the fetch carries on. -->
    <div style:display={tab === "dashboard" ? null : "none"}>
      <Dashboard {config} />
    </div>
    {#if tab === "settings"}
      <Settings bind:config />
    {/if}
  {/if}
</main>

<style>
  main { max-width: 960px; margin: 0 auto; padding: 1.2rem; }
  nav { margin-bottom: 1rem; }
</style>
