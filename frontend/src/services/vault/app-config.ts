/**
 * 应用配置、浮动栏（helper）配置与运行状态、日志上报、窗口关闭确认。
 */
import type {
  AppConfigDTO,
  ClearLogsRequest,
  ClearLogsResult,
  HelperConfigDTO,
  HelperStatusDTO,
  LogClientErrorRequest,
  LogClientEventRequest,
  PingResponse,
} from "../../../bindings/xinskillvault/internal/ipc/models.js";
import * as VaultService from "../../../bindings/xinskillvault/internal/vault/service.js";

import { captureServiceError } from "./shared";

/** 探测后端是否就绪；浏览器预览返回 null。 */
export async function pingBackend(): Promise<PingResponse | null> {
  try {
    return await VaultService.Ping();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 取走「待打开设置页」标记（托盘「配置」/ 第二实例 --settings 早于前端监听时兜底）。 */
export async function takePendingOpenSettings(): Promise<boolean> {
  try {
    return await VaultService.TakePendingOpenSettings();
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}

/** 本次启动带的一次性动作（--settings → "settings"）；没有返回 ""。 */
export async function getStartupAction(): Promise<string> {
  try {
    return await VaultService.StartupAction();
  } catch (error) {
    captureServiceError(error);
    return "";
  }
}

/** 当前运行平台（Go 的 runtime.GOOS："windows" / "darwin" / "linux"）。后端不可用时返回 ""。 */
export async function getRuntimePlatform(): Promise<string> {
  try {
    return await VaultService.RuntimePlatform();
  } catch (error) {
    captureServiceError(error);
    return "";
  }
}

/** 读取应用配置；后端不可用时返回 null。 */
export async function getAppConfig(): Promise<AppConfigDTO | null> {
  try {
    return await VaultService.GetConfig();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 保存应用配置；成功返回后端规范化结果。 */
export async function saveAppConfig(req: AppConfigDTO): Promise<AppConfigDTO | null> {
  try {
    return await VaultService.SaveConfig(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 读取「设置 → 浮动栏」配置（hud.json）；后端不可用时返回 null。 */
export async function getHelperConfig(): Promise<HelperConfigDTO | null> {
  try {
    return await VaultService.GetHelperConfig();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 保存「设置 → 浮动栏」配置；enabled 变成 true 时后端会拉起 xin-helper.exe，false 则让它退出。 */
export async function saveHelperConfig(req: HelperConfigDTO): Promise<HelperConfigDTO | null> {
  try {
    return await VaultService.SaveHelperConfig(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 读浮窗的运行期状态（热键注册结果等，来自 hud-status.json）。后端读不到时返回空对象。 */
export async function getHelperStatus(): Promise<HelperStatusDTO | null> {
  try {
    return await VaultService.GetHelperStatus();
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 清除日志；includeErrors 为 true 时同时删除 error.log。 */
export async function clearLogs(req: ClearLogsRequest): Promise<ClearLogsResult | null> {
  try {
    return await VaultService.ClearLogs(req);
  } catch (error) {
    captureServiceError(error);
    return null;
  }
}

/** 将前端未捕获错误写入 error.log；失败时静默，避免日志上报递归。 */
export async function logClientError(req: LogClientErrorRequest): Promise<void> {
  try {
    await VaultService.LogClientError(req);
  } catch {
    /* 日志上报失败不能再次触发上报 */
  }
}

/** 将前端关键阶段写入 app 日志；失败时静默，不影响主流程。 */
export async function logClientEvent(req: LogClientEventRequest): Promise<void> {
  try {
    await VaultService.LogClientEvent(req);
  } catch {
    /* 诊断日志失败不影响业务调用 */
  }
}

/**
 * 上报当前是否有弹窗挡住界面。
 *
 * 后端窗口关闭钩子据此把「点 × 」理解为「先关弹窗」，避免误退出程序。
 */
export async function reportModal(open: boolean): Promise<void> {
  try {
    await VaultService.ReportModal(open);
  } catch {
    // 上报失败不影响界面，静默忽略。
  }
}

/** 前端关闭确认：收起窗口或退出应用；可选记住本次选择。 */
export async function resolveClose(action: "tray" | "quit", remember: boolean): Promise<boolean> {
  try {
    await VaultService.ResolveClose(action, remember);
    return true;
  } catch (error) {
    captureServiceError(error);
    return false;
  }
}
