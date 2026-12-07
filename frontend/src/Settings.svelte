<script lang="ts">
  import ClientForm from "./lib/ClientForm.svelte";
  import GuildList from "./lib/GuildList.svelte";
  import FolderList from "./lib/FolderList.svelte";
  import { onMount } from "svelte";
  import { AppService, errText, normalize, type AppInfo, type Config } from "./lib/api";

  let { config = $bindable() }: { config: Config } = $props();

  let message = $state("");
  let failed = $state(false);

  let info = $state<AppInfo | null>(null);
  let updateError = $state("");

  onMount(async () => {
    info = await AppService.GetAppInfo();
  });

  // The Store page offers Update when a newer version is out.
  async function checkForUpdates() {
    try {
      updateError = "";
      await AppService.OpenStorePage();
    } catch (e) {
      updateError = errText(e);
    }
  }

  async function save() {
    try {
      await AppService.SaveConfig(config);
      failed = false;
      message = "Settings saved.";
    } catch (e) {
      failed = true;
      message = errText(e);
    }
  }

  async function reload() {
    try {
      config = normalize(await AppService.GetConfig());
      failed = false;
      message = "Settings reloaded.";
    } catch (e) {
      failed = true;
      message = errText(e);
    }
  }
</script>

<div class="panel">
  <h2>Blizzard API client</h2>
  <ClientForm bind:clientId={config.client_id} />
</div>

<div class="panel">
  <h2>Guilds</h2>
  <GuildList bind:guilds={config.guilds} clientId={config.client_id} />
</div>

<div class="panel">
  <h2>SavedVariables folders</h2>
  <FolderList bind:folders={config.folders} bind:roots={config.wow_roots} />
</div>

<div class="panel stack">
  <h2>Options</h2>
  <label class="row"><input type="checkbox" bind:checked={config.backup} /> Back up the existing file before writing</label>
  <label class="row"><input type="checkbox" bind:checked={config.debug} /> Turn on the addon's login report (prints what loaded, for troubleshooting)</label>
  <label class="row"><input type="checkbox" bind:checked={config.auto_fetch} /> Fetch automatically when WoW closes</label>
  {#if config.auto_fetch}
    <p class="muted indent">
      While this app is open, it fetches as soon as you exit the game after playing. It never
      writes while the game is running.
    </p>
  {/if}
  <label class="row"><input type="checkbox" bind:checked={config.level_limit} /> Only fetch members in a level range</label>
  {#if config.level_limit}
    <div class="row indent">
      <span>From level</span>
      <input type="number" class="level" min="1" bind:value={config.min_level} aria-label="Lowest level to fetch" />
      <span>to</span>
      <input type="number" class="level" min="1" bind:value={config.max_level} aria-label="Highest level to fetch" />
    </div>
    <p class="muted indent">
      Members outside the range are not fetched. Data already saved for them is kept.
    </p>
  {/if}
</div>

<div class="panel stack">
  <h2>About</h2>
  <p>Version {info?.version || "unknown (development build)"}</p>
  {#if info?.from_store}
    <div class="row">
      <button onclick={checkForUpdates}>Check for updates</button>
      {#if updateError}<span class="error">{updateError}</span>{/if}
    </div>
    <p class="muted">
      Opens this app's page in the Microsoft Store, which shows an Update button when a newer
      version is out. The Store also updates the app by itself when App updates is on in its settings.
    </p>
  {:else if info}
    <p class="muted">This copy was not installed from the Microsoft Store, so it is not updated automatically.</p>
  {/if}
</div>

<div class="row">
  <button class="primary" onclick={save}>Save settings</button>
  <button onclick={reload}>Undo unsaved changes</button>
  {#if message}<span class={failed ? "error" : "ok"}>{message}</span>{/if}
</div>
