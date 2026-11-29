<script lang="ts">
  import { onMount } from "svelte";
  import { AppService, errText, type Folder } from "./api";

  // folders: the chosen SavedVariables folders. roots: extra WoW install
  // folders the user browsed to. Both are bound to the caller's config.
  let {
    folders = $bindable([]),
    roots = $bindable([]),
    preselect = false,
  }: { folders: string[]; roots: string[]; preselect?: boolean } = $props();

  let found = $state<Folder[]>([]);
  let message = $state("");
  let searched = $state(false);

  async function search() {
    try {
      found = (await AppService.DiscoverFolders(roots)) ?? [];
      searched = true;
      message = "";
      // First visit (the wizard): tick the suggested ones if nothing is chosen.
      if (preselect && folders.length === 0) {
        folders = found.filter((f) => f.suggested).map((f) => f.path);
      }
    } catch (e) {
      message = errText(e);
    }
  }

  onMount(search);

  function toggle(path: string, on: boolean) {
    folders = on ? [...folders, path] : folders.filter((p) => p !== path);
  }

  async function browseRoot() {
    try {
      const dir = await AppService.PickFolder("Choose your World of Warcraft folder");
      if (dir && !roots.includes(dir)) {
        roots = [...roots, dir];
        await search();
      }
    } catch (e) {
      message = errText(e);
    }
  }

  async function addFolder() {
    try {
      const dir = await AppService.PickFolder("Choose a SavedVariables folder");
      if (dir && !folders.includes(dir)) folders = [...folders, dir];
    } catch (e) {
      message = errText(e);
    }
  }

  // Chosen folders the search did not find (picked by hand, or the install moved).
  let extra = $derived(folders.filter((p) => !found.some((f) => f.path === p)));
</script>

<div class="stack">
  <p>
    Tick every account folder the addon should get the data in. Forever folders with the
    Ultimate Guild Roster Helper addon installed are suggested, because only WoW Forever's
    armory has profession data.
  </p>
  <div class="row">
    <button onclick={browseRoot}>Add WoW install folder...</button>
    <button onclick={addFolder}>Add SavedVariables folder...</button>
    <button onclick={search}>Search again</button>
  </div>
  {#if message}<p class="error">{message}</p>{/if}
  {#if searched && found.length === 0}
    <p class="muted">
      No WoW accounts found. Use <b>Add WoW install folder</b> to point at your install
      (on Linux, the World of Warcraft folder inside your Wine, Lutris or Proton prefix).
    </p>
  {/if}
  {#if found.length > 0 || extra.length > 0}
    <table>
      <thead><tr><th></th><th>Game</th><th>Account</th><th>Addon</th><th>Folder</th></tr></thead>
      <tbody>
        {#each found as f (f.path)}
          <tr>
            <td><input type="checkbox" checked={folders.includes(f.path)}
              onchange={(e) => toggle(f.path, e.currentTarget.checked)} /></td>
            <td>{f.game}</td>
            <td>{f.account}</td>
            <td>{f.addon_installed ? "Installed" : "Not installed"}</td>
            <td class="path">{f.path}</td>
          </tr>
        {/each}
        {#each extra as p (p)}
          <tr>
            <td><input type="checkbox" checked onchange={() => toggle(p, false)} /></td>
            <td colspan="3" class="muted">Added by hand</td>
            <td class="path">{p}</td>
          </tr>
        {/each}
      </tbody>
    </table>
  {/if}
</div>
