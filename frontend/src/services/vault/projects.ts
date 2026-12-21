/**
 * 项目：增删改、项目内的 Agent/技能编排、分发与差异对比。
 */
import type {
  AgentSkillResult,
  CreateProjectRequest,
  DistributeResult,
  ImportProjectSkillRequest,
  ProjectDistributeRequest,
  ProjectDTO,
  ProjectRemoveRequest,
  ProjectSkillDiffDTO,
  ProjectSkillDiffRequest,
  ProjectSkillDTO,
  RemoveDistributionResult,
  UpdateProjectRequest,
} from "../../../bindings/xinskillvault/internal/ipc/models.js";
import * as VaultService from "../../../bindings/xinskillvault/internal/vault/service.js";

import { captureServiceError } from "./shared";

export async function listProjects(): Promise<ProjectDTO[] | null> {
  try {
    return await VaultService.ListProjects();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function createProject(req: CreateProjectRequest): Promise<ProjectDTO | null> {
  try {
    return await VaultService.CreateProject(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function updateProject(req: UpdateProjectRequest): Promise<ProjectDTO | null> {
  try {
    return await VaultService.UpdateProject(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function deleteProject(id: string): Promise<boolean> {
  try {
    await VaultService.DeleteProject(id);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}

export async function setProjectAgents(id: string, agents: string[]): Promise<boolean> {
  try {
    await VaultService.SetProjectAgents(id, agents);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}

export async function setProjectSkills(id: string, skills: ProjectSkillDTO[]): Promise<boolean> {
  try {
    await VaultService.SetProjectSkills(id, skills);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}

export async function distributeProject(req: ProjectDistributeRequest): Promise<DistributeResult | null> {
  try {
    return await VaultService.DistributeProject(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function removeProjectDistribution(req: ProjectRemoveRequest): Promise<RemoveDistributionResult | null> {
  try {
    return await VaultService.RemoveProjectDistribution(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

export async function importProjectSkill(req: ImportProjectSkillRequest): Promise<AgentSkillResult | null> {
  try { return await VaultService.ImportProjectSkill(req); } catch (error) { captureServiceError(error); return null; }
}

export async function compareProjectSkill(req: ProjectSkillDiffRequest): Promise<ProjectSkillDiffDTO | null> {
  try { return await VaultService.CompareProjectSkill(req); } catch (error) { captureServiceError(error); return null; }
}

export async function compareProjectSkills(projectId: string): Promise<ProjectSkillDiffDTO[] | null> {
  try { return await VaultService.CompareProjectSkills(projectId); } catch (error) { captureServiceError(error); return null; }
}
