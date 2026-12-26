<script lang="ts">
  import { ArrowUpRight, Monitor, Smartphone } from "@lucide/svelte";
  import { preferencesStore } from "../../stores/preferences";
  const releases = "https://github.com/dockers-x/smarticky/releases/latest";
  const packages = [
    { name: "Linux", format: "x86-64 · DEB", file: "linux-x64.deb" },
    { name: "Windows", format: "x64 · Setup.exe", file: "windows-x64-setup.exe" },
    { name: "macOS", format: "Apple Silicon + Intel · DMG", file: "macos-universal.dmg" },
  ];
  const origin = window.location.origin;
  $: zh = $preferencesStore.language === "zh";
</script>

<section>
  <h2>Smarticky Notes</h2>
  <p>{zh ? "不登录也能记录。笔记先保存在本机，连接后自动双向同步普通笔记的标题和正文。" : "Write offline without an account. Connect to sync titles and text of unprotected notes in both directions."}</p>
  {#each packages as pkg}
    <a href={`${releases}/download/smarticky-client-${pkg.file}`}>
      <Monitor size={21} aria-hidden="true" />
      <span>{pkg.name}<small>{pkg.format}</small></span>
      <ArrowUpRight size={18} aria-hidden="true" />
    </a>
  {/each}
  <a href={releases} target="_blank" rel="noopener noreferrer">
    <Smartphone size={21} aria-hidden="true" />
    <span>Android<small>{zh ? "前往发布页查看签名 APK；也可用手机浏览器访问本站" : "Check releases for a signed APK or use the mobile web app"}</small></span>
    <ArrowUpRight size={18} aria-hidden="true" />
  </a>
  <h3>{zh ? "连接当前服务器" : "Connect to this server"}</h3>
  <code>{origin}</code>
  <p>{zh ? "在客户端的「同步」中输入服务器地址。跨设备连接需要 HTTPS。" : "Enter this address under Sync. Remote connections require HTTPS."}</p>
</section>

<style>
  section { max-width: 640px; margin: 0 auto; padding: 20px 8px; }
  p, small { color: var(--color-text-secondary); line-height: 1.6; }
  a { display: flex; align-items: center; gap: 14px; padding: 18px 8px; color: inherit; text-decoration: none; border-bottom: 1px solid var(--color-divider); }
  a:hover, a:focus-visible { color: var(--color-ink-accent); }
  span { flex: 1; font-weight: 600; }
  small { display: block; font-weight: 400; margin-top: 3px; }
  h3 { margin-top: 30px; font-size: 16px; }
  code { user-select: all; overflow-wrap: anywhere; }
</style>
