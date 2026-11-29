<script lang="ts">
  import { onMount } from "svelte";
  import { WML } from "@wailsio/runtime";
  import { AppService, CLIENTS_URL, errText } from "./api";

  // clientId is bound to the caller's config; the secret goes straight to the
  // credential store and is never read back.
  let { clientId = $bindable("") }: { clientId: string } = $props();

  let secret = $state("");
  let hasSecret = $state(false);
  let message = $state("");
  let failed = $state(false);
  // Ticked when a Client ID is kept in the credential store, which outlives
  // the settings file (an uninstall of the Store app deletes that).
  let remember = $state(false);

  onMount(async () => {
    WML.Reload();
    try {
      hasSecret = await AppService.HasClientSecret();
      remember = (await AppService.RememberedClientID()) !== "";
    } catch (e) {
      failed = true;
      message = errText(e);
    }
  });

  // Keeps the credential store in step with the tick box and the field.
  async function saveRemembered() {
    try {
      await AppService.SetRememberedClientID(remember ? clientId : "");
    } catch (e) {
      failed = true;
      message = errText(e);
    }
  }

  async function saveSecret() {
    try {
      await AppService.SetClientSecret(secret);
      hasSecret = secret.trim() !== "";
      secret = "";
      failed = false;
      message = hasSecret ? "Secret saved to the Windows credential store." : "Secret removed.";
    } catch (e) {
      failed = true;
      message = errText(e);
    }
  }

  let testing = $state(false);

  async function test() {
    testing = true;
    try {
      await AppService.TestConnection(clientId);
      failed = false;
      message = "Blizzard accepted the client.";
    } catch (e) {
      failed = true;
      message = errText(e);
    } finally {
      testing = false;
    }
  }
</script>

<div class="stack">
  <p>
    The app reads guild data through Blizzard's API with your own free API client.
    Open <span class="link" data-wml-openURL={CLIENTS_URL}>develop.battle.net/access/clients</span>,
    sign in, click <b>Create Client</b>, give it any name, leave Redirect URLs empty, and save.
    Copy the <b>Client ID</b> and <b>Client Secret</b> it shows into the boxes below.
  </p>
  <label class="field">
    <span>Client ID</span>
    <input type="text" bind:value={clientId} onchange={() => remember && saveRemembered()}
      autocomplete="off" spellcheck="false" />
  </label>
  <label class="row">
    <input type="checkbox" bind:checked={remember} onchange={saveRemembered} />
    <span>Remember Client ID on this PC, so it is filled in again after a reinstall</span>
  </label>
  <label class="field">
    <span>Client Secret {hasSecret ? "(one is saved; paste a new one to replace it)" : ""}</span>
    <div class="row">
      <input class="grow" type="password" bind:value={secret} autocomplete="off" />
      <button onclick={saveSecret} disabled={secret.trim() === "" && !hasSecret}>
        {secret.trim() === "" && hasSecret ? "Remove" : "Save secret"}
      </button>
    </div>
  </label>
  <div class="row">
    <button onclick={test} disabled={testing || clientId.trim() === "" || !hasSecret}>
      {testing ? "Testing..." : "Test"}
    </button>
    <span class="muted">Asks Blizzard whether it accepts the Client ID and saved secret.</span>
  </div>
  {#if message}<p class={failed ? "error" : "ok"}>{message}</p>{/if}
</div>
