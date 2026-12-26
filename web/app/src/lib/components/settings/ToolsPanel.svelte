<script lang="ts">
  import {
    DatabaseBackup,
    Download,
    FolderTree,
    FileUp,
    Link,
    LogOut,
    Type,
    User as UserIcon,
    Users,
    X,
  } from "@lucide/svelte";
  import { onMount, tick } from "svelte";
  import { dialog } from "../../actions/dialog";
  import type { ImportResult } from "../../api/imports";
  import type { User } from "../../api/types";
  import { getVersionInfo, type VersionInfo } from "../../api/version";
  import ImportCenter from "../import/ImportCenter.svelte";
  import DownloadPanel from "./DownloadPanel.svelte";
  import BackupPanel from "./BackupPanel.svelte";
  import ConnectedAccountsPanel from "./ConnectedAccountsPanel.svelte";
  import FontPanel from "./FontPanel.svelte";
  import FolderSettingsPanel from "./FolderSettingsPanel.svelte";
  import ProfilePanel from "./ProfilePanel.svelte";
  import UserManagementPanel from "./UserManagementPanel.svelte";
  import { authStore } from "../../stores/auth";
  import { confirmDialog, notify } from "../../stores/dialogs";
  import { importsStore } from "../../stores/imports";
  import { notesStore } from "../../stores/notes";
  import { preferencesStore, t, type MessageKey } from "../../stores/preferences";

  export let user: User | null = null;
  export let onClose: () => void = () => {};

  type ToolsView =
    | "import"
    | "downloads"
    | "backup"
    | "connections"
    | "folders"
    | "fonts"
    | "profile"
    | "users";

  interface ToolNavItem {
    labelKey: MessageKey;
    view: ToolsView;
    adminOnly?: boolean;
  }

  let view: ToolsView = "profile";
  let versionInfo: VersionInfo | null = null;
  let versionLoadFailed = false;
  let contentElement: HTMLDivElement;

  onMount(() => {
    let active = true;
    void getVersionInfo()
      .then((info) => {
        if (active) versionInfo = info;
      })
      .catch(() => {
        if (active) versionLoadFailed = true;
      });

    return () => {
      active = false;
    };
  });

  async function selectView(nextView: ToolsView, focusContent = false): Promise<void> {
    if (view === nextView) return;
    if (nextView === "import") importsStore.reset();
    view = nextView;
    await tick();
    contentElement.scrollTop = 0;
    if (focusContent) contentElement.focus({ preventScroll: true });
  }

  async function handleImported(result: ImportResult): Promise<void> {
    await notesStore.setFilter("all");
    await notesStore.setSearch("");
    notify(
      result.failed_count > 0
        ? t("importCompletedPartial", $preferencesStore.language)
        : t("importCompleted", $preferencesStore.language),
      result.failed_count > 0 ? "info" : "success",
    );
  }

  async function logout(): Promise<void> {
    const confirmed = await confirmDialog({
      title: t("logout", $preferencesStore.language),
      message: t("logoutConfirm", $preferencesStore.language),
      confirmLabel: t("logout", $preferencesStore.language),
      cancelLabel: t("cancel", $preferencesStore.language),
    });
    if (confirmed) authStore.logout();
  }

  function displayValue(value: string | undefined): string {
    return value && value !== "unknown"
      ? value
      : t("unknown", $preferencesStore.language);
  }

  function displayBuildTime(value: string | undefined): string {
    if (!value || value === "unknown") {
      return t("unknown", $preferencesStore.language);
    }

    const parsed = new Date(value);
    if (Number.isNaN(parsed.getTime())) return value;

    return parsed.toLocaleString(
      $preferencesStore.language === "zh" ? "zh-CN" : "en-US",
      {
        year: "numeric",
        month: "2-digit",
        day: "2-digit",
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
        hour12: false,
      },
    );
  }

  function displayCommit(value: string | undefined): string {
    if (!value || value === "unknown") {
      return t("unknown", $preferencesStore.language);
    }
    return value.length > 8 ? value.slice(0, 8) : value;
  }

  const navItems: ToolNavItem[] = [
    {
      labelKey: "personalProfile",
      view: "profile",
    },
    { labelKey: "downloads", view: "downloads" },
    {
      labelKey: "import",
      view: "import",
    },
    {
      labelKey: "backup",
      view: "backup",
    },
    {
      labelKey: "noteConnections",
      view: "connections",
    },
    {
      labelKey: "folderSettings",
      adminOnly: true,
      view: "folders",
    },
    {
      labelKey: "fontManagement",
      view: "fonts",
    },
    {
      labelKey: "userManagement",
      adminOnly: true,
      view: "users",
    },
  ];

  $: visibleNavItems = navItems.filter((item) => !item.adminOnly || user?.role === "admin");
  $: panelTitle =
    view === "downloads" ? t("downloads", $preferencesStore.language) : view === "import"
      ? t("import", $preferencesStore.language)
      : view === "backup"
        ? t("backupTitle", $preferencesStore.language)
        : view === "connections"
          ? t("noteConnections", $preferencesStore.language)
          : view === "folders"
            ? t("folderSettings", $preferencesStore.language)
            : view === "fonts"
              ? t("fontManagement", $preferencesStore.language)
              : view === "profile"
                ? t("personalProfile", $preferencesStore.language)
                : t("userManagement", $preferencesStore.language);
</script>

<div
  class="tools-panel-backdrop"
  role="presentation"
>
  <div
    class="tools-panel"
    role="dialog"
    aria-modal="true"
    aria-labelledby="settings-dialog-title"
    aria-describedby="settings-section-title"
    tabindex="-1"
    use:dialog={{ onDismiss: onClose, initialFocus: ".tools-panel__close" }}
  >
    <div class="tools-panel__header">
      <div>
        <h2 id="settings-dialog-title">{t("settings", $preferencesStore.language)}</h2>
        <p id="settings-section-title">
          {panelTitle}
          {#if versionInfo}
            - {t("appVersion", $preferencesStore.language)} {displayValue(versionInfo.version)}
          {/if}
        </p>
      </div>
      <button class="tools-panel__close" type="button" aria-label={t("closeSettings", $preferencesStore.language)} on:click={onClose}>
        <X size={20} strokeWidth={1.8} aria-hidden="true" />
      </button>
    </div>

    <div class="tools-panel__body">
      <div class="tools-panel__mobile-nav">
        <label for="settings-section-select">
          {$preferencesStore.language === "zh" ? "设置分类" : "Settings section"}
        </label>
        <div>
          <select id="settings-section-select" value={view} on:change={(event) => void selectView(event.currentTarget.value as ToolsView)}>
            {#each visibleNavItems as item}
              <option value={item.view}>{t(item.labelKey, $preferencesStore.language)}</option>
            {/each}
          </select>
          <button class="danger" type="button" on:click={() => void logout()}>
            <LogOut size={17} strokeWidth={1.8} aria-hidden="true" />
            {t("logout", $preferencesStore.language)}
          </button>
        </div>
      </div>
      <nav class="tools-panel__nav" aria-label={t("settings", $preferencesStore.language)}>
        {#each visibleNavItems as item}
          <button
            class:active={view === item.view}
            type="button"
            aria-current={view === item.view ? "page" : undefined}
            aria-controls="settings-section-content"
            on:click={(event) => void selectView(item.view, event.detail === 0)}
          >
            {#if item.view === "import"}
              <FileUp size={17} strokeWidth={1.8} aria-hidden="true" />
            {:else if item.view === "downloads"}
              <Download size={17} strokeWidth={1.8} aria-hidden="true" />
            {:else if item.view === "backup"}
              <DatabaseBackup size={17} strokeWidth={1.8} aria-hidden="true" />
            {:else if item.view === "connections"}
              <Link size={17} strokeWidth={1.8} aria-hidden="true" />
            {:else if item.view === "folders"}
              <FolderTree size={17} strokeWidth={1.8} aria-hidden="true" />
            {:else if item.view === "fonts"}
              <Type size={17} strokeWidth={1.8} aria-hidden="true" />
            {:else if item.view === "profile"}
              <UserIcon size={17} strokeWidth={1.8} aria-hidden="true" />
            {:else}
              <Users size={17} strokeWidth={1.8} aria-hidden="true" />
            {/if}
            {t(item.labelKey, $preferencesStore.language)}
          </button>
        {/each}
        <button
          class="danger"
          type="button"
          on:click={() => {
            void logout();
          }}
        >
          <LogOut size={17} strokeWidth={1.8} aria-hidden="true" />
          {t("logout", $preferencesStore.language)}
        </button>

        <div class="tools-panel__version" aria-label={t("appVersion", $preferencesStore.language)}>
          {#if versionInfo}
            <div>
              <span>{t("appVersion", $preferencesStore.language)}</span>
              <strong>{displayValue(versionInfo.version)}</strong>
            </div>
            <div>
              <span>{t("buildTime", $preferencesStore.language)}</span>
              <strong>{displayBuildTime(versionInfo.build_time)}</strong>
            </div>
            <div>
              <span>{t("gitCommit", $preferencesStore.language)}</span>
              <strong title={displayValue(versionInfo.git_commit)}>
                {displayCommit(versionInfo.git_commit)}
              </strong>
            </div>
          {:else if versionLoadFailed}
            <span>{t("versionUnavailable", $preferencesStore.language)}</span>
          {:else}
            <span>{t("loading", $preferencesStore.language)}</span>
          {/if}
        </div>
      </nav>

      <div class="tools-panel__content" id="settings-section-content" role="region" aria-labelledby="settings-section-title" tabindex="-1" bind:this={contentElement}>
        {#if view === "import"}
          <ImportCenter showBack={false} onBack={() => selectView("profile")} onImported={handleImported} />
        {:else if view === "downloads"}
          <DownloadPanel />
        {:else if view === "backup"}
          <BackupPanel />
        {:else if view === "connections"}
          <ConnectedAccountsPanel />
        {:else if view === "folders"}
          <FolderSettingsPanel />
        {:else if view === "fonts"}
          <FontPanel {user} />
        {:else if view === "profile"}
          <ProfilePanel {user} />
        {:else if view === "users"}
          <UserManagementPanel {user} />
        {/if}
      </div>
    </div>
  </div>
</div>
