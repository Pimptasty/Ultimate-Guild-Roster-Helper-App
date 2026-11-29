<script lang="ts">
  import ClientForm from "./lib/ClientForm.svelte";
  import GuildList from "./lib/GuildList.svelte";
  import FolderList from "./lib/FolderList.svelte";
  import { AppService, errText, type Config } from "./lib/api";

  let { config = $bindable(), onfinish }: { config: Config; onfinish: () => void } = $props();

  const steps = ["Blizzard API client", "Guilds", "SavedVariables folders", "Finish"];
  let step = $state(0);
  let message = $state("");
  let hasSecret = $state(false);

  async function next() {
    message = "";
    if (step === 0) {
      hasSecret = await AppService.HasClientSecret().catch(() => false);
      if (config.client_id.trim() === "" || !hasSecret) {
        message = "Enter the Client ID and save the Client Secret first.";
        return;
      }
    }
    if (step === 1 && config.guilds.length === 0) {
      message = "Add at least one guild.";
      return;
    }
    if (step === 2 && config.folders.length === 0) {
      message = "Tick or add at least one folder.";
      return;
    }
    step++;
  }

  async function finish() {
    try {
      await AppService.SaveConfig(config);
      onfinish();
    } catch (e) {
      message = errText(e);
    }
  }
</script>

<div class="panel">
  <h1>Ultimate Guild Roster Helper setup</h1>
  <p class="muted">Step {step + 1} of {steps.length}: {steps[step]}</p>

  {#if step === 0}
    <ClientForm bind:clientId={config.client_id} />
  {:else if step === 1}
    <p>Which guilds should the app fetch? Every member's professions are downloaded.</p>
    <GuildList bind:guilds={config.guilds} clientId={config.client_id} />
  {:else if step === 2}
    <FolderList bind:folders={config.folders} bind:roots={config.wow_roots} preselect />
  {:else}
    <p>
      Ready. The app will fetch {config.guilds.length} guild(s) and write the addon's file into
      {config.folders.length} folder(s). Fetching runs from the Dashboard.
    </p>
    <p class="muted">
      WoW must be fully closed when the app writes: the game reads the file only at launch
      and overwrites it when you log out.
    </p>
  {/if}

  {#if message}<p class="error">{message}</p>{/if}

  <div class="row" style="margin-top: 1rem">
    <button onclick={() => (step = Math.max(0, step - 1))} disabled={step === 0}>Back</button>
    <span class="grow"></span>
    {#if step < steps.length - 1}
      <button class="primary" onclick={next}>Next</button>
    {:else}
      <button class="primary" onclick={finish}>Finish</button>
    {/if}
  </div>
</div>
