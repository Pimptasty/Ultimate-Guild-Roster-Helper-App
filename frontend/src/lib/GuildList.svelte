<script lang="ts">
  import { AppService, REGIONS, errText, type Guild } from "./api";

  // clientId is needed to look the guild up with Blizzard before adding it.
  let { guilds = $bindable([]), clientId }: { guilds: Guild[]; clientId: string } = $props();

  let name = $state("");
  let region = $state<string>("us");
  let message = $state("");
  let failed = $state(false);
  let looking = $state(false);

  // Add looks the guild up first, so a misspelt name is caught here rather
  // than at the first fetch.
  async function add() {
    const trimmed = name.trim();
    if (trimmed === "") return;
    looking = true;
    try {
      const found = await AppService.LookUpGuild(clientId, region, trimmed);
      if (guilds.some((g) => g.slug === found.slug && g.region === region)) {
        failed = true;
        message = `${trimmed} (${region.toUpperCase()}) is already in the list.`;
        return;
      }
      guilds = [...guilds, { name: trimmed, slug: found.slug, region }];
      name = "";
      failed = false;
      message = `Found ${trimmed}: ${found.members} member(s).`;
    } catch (e) {
      failed = true;
      message = errText(e);
    } finally {
      looking = false;
    }
  }

  function remove(i: number) {
    guilds = guilds.filter((_, j) => j !== i);
  }
</script>

<div class="stack">
  <div class="row">
    <select bind:value={region} aria-label="Region">
      {#each REGIONS as r}<option value={r}>{r.toUpperCase()}</option>{/each}
    </select>
    <input class="grow" type="text" placeholder="Guild name" bind:value={name}
      onkeydown={(e) => e.key === "Enter" && add()} />
    <button onclick={add} disabled={looking || name.trim() === ""}>
      {looking ? "Looking up..." : "Add guild"}
    </button>
  </div>
  {#if message}<p class={failed ? "error" : "ok"}>{message}</p>{/if}
  {#if guilds.length === 0}
    <p class="muted">No guilds yet.</p>
  {:else}
    <table>
      <thead><tr><th>Guild</th><th>Region</th><th>API name</th><th></th></tr></thead>
      <tbody>
        {#each guilds as g, i}
          <tr>
            <td>{g.name}</td>
            <td>{g.region.toUpperCase()}</td>
            <td class="path">{g.slug}</td>
            <td><button onclick={() => remove(i)}>Remove</button></td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
  <p class="muted">Adding a guild checks with Blizzard that it exists on WoW Forever.</p>
</div>
