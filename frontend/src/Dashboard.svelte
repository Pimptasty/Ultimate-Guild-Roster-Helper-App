<script lang="ts">
  import { onMount } from "svelte";
  import { Events } from "@wailsio/runtime";
  import { AppService, errText, type Config } from "./lib/api";
  import type { AutoFetchResult, FetchSummary } from "../bindings/github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/models.js";
  import type { Progress } from "../bindings/github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/fetch/models.js";

  let { config }: { config: Config } = $props();

  let running = $state(false);
  let progress = $state<Progress | null>(null);
  let summary = $state<FetchSummary | null>(null);
  let error = $state("");
  // The shown fetch was started by WoW closing, not by the button.
  let auto = $state(false);

  onMount(() => {
    const offs = [
      Events.On("fetch-progress", (ev: { data: Progress }) => (progress = ev.data)),
      Events.On("auto-fetch-start", () => {
        start();
        auto = true;
      }),
      Events.On("auto-fetch-done", (ev: { data: AutoFetchResult }) => {
        if (ev.data.error) error = ev.data.error;
        else summary = ev.data.summary;
        running = false;
      }),
    ];
    return () => offs.forEach((off) => off());
  });

  function start() {
    running = true;
    auto = false;
    error = "";
    summary = null;
    progress = null;
  }

  async function fetchNow() {
    start();
    try {
      summary = await AppService.FetchNow();
    } catch (e) {
      error = errText(e);
    } finally {
      running = false;
    }
  }
</script>

<div class="panel stack">
  <div class="row">
    <h2 class="grow">Fetch</h2>
    {#if running}
      <button onclick={() => AppService.StopFetch()}>Stop</button>
    {/if}
    <button class="primary" onclick={fetchNow} disabled={running}>
      {running ? "Fetching..." : "Fetch now"}
    </button>
  </div>
  {#if auto}<p class="muted">Fetched automatically because WoW was closed.</p>{/if}
  <p class="muted">
    Exit WoW completely before fetching: the game reads the file only when it starts,
    and rewrites it when you log out. Profiles update on Blizzard's side when a
    character logs out, so very recent changes may not show yet.
  </p>
  {#if running && progress}
    <p>
      {progress.guild}: {progress.done} of {progress.total} members
      ({progress.skipped} skipped, {progress.failed} failed)
    </p>
  {/if}
  {#if error}<p class="error">{error}</p>{/if}
</div>

{#if summary}
  <div class="panel">
    <h2>{summary.stopped ? "Stopped: nothing was written" : "Last fetch"}</h2>
    <table>
      <thead><tr><th>Guild</th><th>Members</th><th>Fetched</th><th>Skipped</th><th>Failed</th></tr></thead>
      <tbody>
        {#each summary.guilds as g}
          <tr>
            <td>{g.name}{#if g.error}<div class="error">{g.error}</div>{/if}</td>
            <td>{g.members}</td>
            <td>{g.fetched}</td>
            <td>{(g.skipped ?? []).length + (g.outOfRange ?? []).length}</td>
            <td>{(g.failed ?? []).length}</td>
          </tr>
        {/each}
      </tbody>
    </table>
    {#each summary.guilds as g}
      {@const skipped = g.skipped ?? []}
      {@const outside = g.outOfRange ?? []}
      {#if skipped.length > 0}
        <!-- One reason for every row, said once: the API gives no reason and
             the app does not guess one (operator, 2026-11-21). -->
        <details>
          <summary class="muted">
            {skipped.length} skipped in {g.name}: Blizzard's data for them isn't available
          </summary>
          <table>
            <thead><tr><th>Character</th><th>Level</th></tr></thead>
            <tbody>
              {#each skipped as s}<tr><td>{s.name}</td><td>{s.level}</td></tr>{/each}
            </tbody>
          </table>
        </details>
      {/if}
      {#if outside.length > 0}
        <details>
          <summary class="muted">
            {outside.length} not fetched in {g.name}: outside your level range
          </summary>
          <table>
            <thead><tr><th>Character</th><th>Level</th></tr></thead>
            <tbody>
              {#each outside as s}<tr><td>{s.name}</td><td>{s.level}</td></tr>{/each}
            </tbody>
          </table>
        </details>
      {/if}
    {/each}
    {#each summary.guilds as g}
      {@const failed = g.failed ?? []}
      {#if failed.length > 0}
        <h3 class="error">{failed.length} failed in {g.name}</h3>
        <table>
          <thead><tr><th>Character</th><th>Reason</th></tr></thead>
          <tbody>
            {#each failed as f}<tr><td>{f.name}</td><td class="error">{f.reason}</td></tr>{/each}
          </tbody>
        </table>
      {/if}
    {/each}

    {#if (summary.writes ?? []).length > 0}
      <h3>Files written</h3>
      <table>
        <thead><tr><th>File</th><th>Characters</th><th>Updated</th><th>Removed (over 30 days)</th></tr></thead>
        <tbody>
          {#each summary.writes ?? [] as w}
            <tr><td class="path">{w.path}</td><td>{w.written}</td><td>{w.updated}</td><td>{w.dropped}</td></tr>
          {/each}
        </tbody>
      </table>
      <p class="ok">
        Done. Log in to WoW now: the addon loads this data when the game starts.
      </p>
    {/if}
    {#each summary.errors ?? [] as e}<p class="error">{e}</p>{/each}
    {#if summary.spellsError}
      <p class="error">Recipe spells were not added: {summary.spellsError}</p>
    {/if}
  </div>
{/if}

<div class="panel">
  <h2>Set up</h2>
  <p>
    {config.guilds.length} guild(s): {config.guilds.map((g) => `${g.name} (${g.region.toUpperCase()})`).join(", ")}
  </p>
  <p>{config.folders.length} folder(s) to write. Change them on the Settings tab.</p>
</div>
