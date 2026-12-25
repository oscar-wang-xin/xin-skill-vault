/**
 * 安装与市场动作：skills.sh / 站点 / 压缩包 / 市场条目，以及删除、启停与重建索引。
 *
 * 由 stores/vault.ts 展开进 Pinia actions。
 */
import { notifyVaultChanged } from "@/lib/vault-events";
import type { MarketItem } from "@/lib/types";
import {
  deleteSkill as deleteSkillBackend,
  deleteSkills as deleteSkillsBackend,
  installArchive as installArchiveBackend,
  installFromURL,
  installSiteSkill as installSiteSkillBackend,
  installSkillsSh as installSkillsShBackend,
  listSkillsStrict,
  rebuildIndex as rebuildIndexBackend,
  setSkillsEnabled as setSkillsEnabledBackend,
  uninstallSkill as uninstallSkillBackend,
  type DeleteSkillsRequest,
  type InstallArchiveRequest,
  type InstallResult,
  type InstallURLRequest,
  type ScanResult,
  type SetSkillsEnabledRequest,
  type SiteSkillInstallRequest,
  type SkillDTO,
  type SkillsShInstallRequest,
  type UninstallResult,
} from "@/services/vault";

export interface VaultInstallContext {
  backendLoaded: boolean;
  replaceSkills(list: SkillDTO[] | null): void;
  installSiteSkill(req: SiteSkillInstallRequest): Promise<InstallResult | null>;
  installSkillsSh(req: SkillsShInstallRequest): Promise<InstallResult | null>;
  installMarket(req: InstallURLRequest): Promise<InstallResult | null>;
  refreshProjects(): Promise<number>;
}

export const installActions = {
    /** 从 skills.sh 条目安装：按 owner/repo + skillId 找目录。 */
    async installSkillsSh(this: VaultInstallContext, req: SkillsShInstallRequest): Promise<InstallResult | null> {
      const result = await installSkillsShBackend(req);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        this.backendLoaded = true;
        notifyVaultChanged("skills");
      }
      return result;
    },

    /** 从 skills.sh 站点托管地址安装。 */
    async installSiteSkill(this: VaultInstallContext, req: SiteSkillInstallRequest): Promise<InstallResult | null> {
      const result = await installSiteSkillBackend(req);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        this.backendLoaded = true;
        notifyVaultChanged("skills");
      }
      return result;
    },

    /** 从本地 zip 导入技能；成功后刷新技能库。 */
    async importArchive(this: VaultInstallContext, archivePath: string): Promise<InstallResult | null> {
      const request: InstallArchiveRequest = { archivePath, slug: "", name: "", version: "", sourceUrl: "", source: "import", update: false };
      const result = await installArchiveBackend(request);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        this.backendLoaded = true;
        notifyVaultChanged("skills");
      }
      return result;
    },

    /** 从市场下载 ZIP 安装；成功后刷新技能库。 */
    async installMarket(this: VaultInstallContext, req: InstallURLRequest): Promise<InstallResult | null> {
      const result = await installFromURL(req);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        this.backendLoaded = true;
        notifyVaultChanged("skills");
      }
      return result;
    },

    /** 按市场条目更新一个已安装技能；返回是否成功。 */
    async updateMarketItem(this: VaultInstallContext, item: MarketItem): Promise<boolean> {
      const slug = item.slug || item.name;
      if (item.site) {
        return !!(await this.installSiteSkill({
          url: item.homepage || `https://skills.sh/site/${item.id}`,
          update: true,
        }));
      }
      if (item.repo) {
        return !!(await this.installSkillsSh({
          source: item.repo,
          skillId: slug,
          name: item.name,
          version: item.version === "—" ? "" : item.version,
          update: true,
          // 技能记录里的仓库路径：空串 = 仓库根。带上它，后端按路径定位目录，
          // 不再靠 slug 去猜（整仓安装的技能 slug 是仓库名，常对不上 SKILL.md 的 name）。
          // 市场列表条目没有这个字段（undefined），后端仍按旧逻辑找目录。
          path: item.path,
        }));
      }
      if (item.downloadUrl) {
        return !!(await this.installMarket({
          url: item.downloadUrl,
          slug,
          name: item.name,
          version: item.version,
          sourceUrl: item.homepage || item.source,
          update: true,
        }));
      }
      return false;
    },

    /** 从技能库删除任意技能；成功后刷新列表。 */
    async deleteSkill(this: VaultInstallContext, skillId: string): Promise<UninstallResult | null> {
      const result = await deleteSkillBackend(skillId);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        await this.refreshProjects();
        notifyVaultChanged("all");
      }
      return result;
    },

    /** 批量启停技能；停用会移动目录到 .disabled 并解除分发。 */
    async setSkillsEnabled(this: VaultInstallContext, ids: string[], enabled: boolean): Promise<UninstallResult | null> {
      const req: SetSkillsEnabledRequest = { skillIds: ids, enabled };
      const result = await setSkillsEnabledBackend(req);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        if (!enabled) await this.refreshProjects();
        notifyVaultChanged("all");
      }
      return result;
    },

    /** 批量删除技能。 */
    async deleteSkills(this: VaultInstallContext, ids: string[]): Promise<UninstallResult | null> {
      const req: DeleteSkillsRequest = { skillIds: ids };
      const result = await deleteSkillsBackend(req);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        await this.refreshProjects();
        notifyVaultChanged("all");
      }
      return result;
    },

    /** 卸载市场技能；成功后刷新技能库。 */
    async uninstallMarket(this: VaultInstallContext, skillId: string): Promise<UninstallResult | null> {
      const result = await uninstallSkillBackend(skillId);
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        await this.refreshProjects();
        notifyVaultChanged("all");
      }
      return result;
    },

    /** 重建技能索引；返回 null 表示后端不可用。 */
    async rebuildIndex(this: VaultInstallContext): Promise<ScanResult | null> {
      const result = await rebuildIndexBackend();
      if (result) {
        const list = await listSkillsStrict({ limit: -1 });
        this.replaceSkills(list);
        notifyVaultChanged("all");
      }
      return result;
    },
};
