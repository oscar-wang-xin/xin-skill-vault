/**
 * 临时彩蛋：点击页面空白处，放一场写着「2027」的烟花。
 *
 * 与业务代码零耦合：不 import 任何应用模块，只往 document 上挂一个点击监听，
 * 自己在 body 上建一块全屏 canvas，画完即删。
 *
 * 下个版本要去掉时：删掉本文件 + main.ts 里的 `import "./lib/fireworks-2027";` 一行即可。
 */

// 落在这些元素里（交互控件、文本选择、弹层/菜单）的点击不算「空白页面」。
const BLOCKING_SELECTOR = [
  "a",
  "button",
  "input",
  "textarea",
  "select",
  "option",
  "label",
  "summary",
  "svg",
  "canvas",
  "img",
  "video",
  "audio",
  "iframe",
  "tr",
  "td",
  "th",
  "li",
  "[role='button']",
  "[role='link']",
  "[role='tab']",
  "[role='menuitem']",
  "[role='checkbox']",
  "[role='switch']",
  "[role='radio']",
  "[role='textbox']",
  "[contenteditable='true']",
  "[contenteditable='']",
  "[role='dialog']",
  ".overlay",
  ".modal",
  ".dialog",
  ".drawer",
  ".inspector",
  ".toast",
  ".menu",
  ".pop",
].join(",");

/** 这次点击是否落在「空白页面」上：交互控件、文本选取、弹层/菜单里的都不算。 */
export function isBlankClickTarget(target: EventTarget | null): boolean {
  if (!target || !(target instanceof Element)) return false;
  if (target.closest(BLOCKING_SELECTOR)) return false;
  const cursor = getComputedStyle(target).cursor;
  if (cursor === "pointer" || cursor === "text") return false;
  const selection = typeof window !== "undefined" ? window.getSelection?.()?.toString() : "";
  if (selection) return false;
  return true;
}

type Glyph = { ox: number; oy: number };

/** 把一段文字画到离屏 canvas 上，按步长采样出不透明的像素点（坐标相对中心）。 */
function sampleTextPoints(text: string, fontSize: number): { pts: Glyph[]; width: number } | null {
  const probe = document.createElement("canvas").getContext("2d");
  if (!probe) return null;
  const font = `900 ${fontSize}px "Segoe UI", "Microsoft YaHei", system-ui, sans-serif`;
  probe.font = font;
  const width = Math.ceil(probe.measureText(text).width) + 12;
  const height = Math.ceil(fontSize * 1.3) + 12;
  const off = document.createElement("canvas");
  off.width = width;
  off.height = height;
  const c = off.getContext("2d");
  if (!c) return null;
  c.font = font;
  c.textAlign = "center";
  c.textBaseline = "middle";
  c.fillStyle = "#fff";
  c.fillText(text, width / 2, height / 2);
  const data = c.getImageData(0, 0, width, height).data;
  const step = Math.max(3, Math.round(fontSize / 64));
  const pts: Glyph[] = [];
  for (let y = 0; y < height; y += step) {
    for (let x = 0; x < width; x += step) {
      if (data[(y * width + x) * 4 + 3] > 140) pts.push({ ox: x - width / 2, oy: y - height / 2 });
    }
  }
  return { pts, width };
}

type TextParticle = {
  ox: number;
  oy: number;
  vx: number;
  vy: number;
  delay: number;
  hue: number;
  r: number;
};

type Spark = {
  x0: number;
  y0: number;
  vx: number;
  vy: number;
  born: number;
  life: number;
  hue: number;
  r: number;
};

type Burst = { at: number; x: number; y: number };

let stopActive: (() => void) | null = null;

function launch(cx: number, cy: number): void {
  if (stopActive) return; // 一场没放完就忽略连点，别叠成一团
  if (typeof window === "undefined") return;
  if (typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches) return;

  const W = window.innerWidth;
  const H = window.innerHeight;
  const dpr = Math.min(window.devicePixelRatio || 1, 2);
  const canvas = document.createElement("canvas");
  canvas.setAttribute("aria-hidden", "true");
  canvas.style.cssText =
    `position:fixed;left:0;top:0;width:${W}px;height:${H}px;pointer-events:none;z-index:2147483000;`;
  canvas.width = Math.round(W * dpr);
  canvas.height = Math.round(H * dpr);
  const ctx = canvas.getContext("2d");
  if (!ctx) return; // 无 2d 上下文（测试环境）→ 什么也不做
  ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
  document.body.appendChild(canvas);

  const fontSize = Math.max(72, Math.min(220, Math.floor(Math.min(W * 0.2, H * 0.34))));
  const sampled = sampleTextPoints("2027", fontSize);
  if (!sampled) {
    canvas.remove();
    return;
  }

  const textParticles: TextParticle[] = sampled.pts.map(({ ox, oy }) => {
    const ang = Math.random() * Math.PI * 2;
    const sp = 120 + Math.random() * 260;
    return {
      ox,
      oy,
      vx: Math.cos(ang) * sp,
      vy: Math.sin(ang) * sp,
      delay: Math.random() * 0.18,
      hue: 35 + ((ox + sampled.width / 2) / sampled.width) * 300,
      r: 1.2 + Math.random() * 1.1,
    };
  });

  const sparks: Spark[] = [];
  const bursts: Burst[] = [0.12, 0.48, 0.86, 1.24].map((at) => ({
    at,
    x: W * (0.12 + Math.random() * 0.76),
    y: H * (0.12 + Math.random() * 0.6),
  }));

  const start = performance.now();
  let raf = 0;
  let stopped = false;

  const stop = () => {
    if (stopped) return;
    stopped = true;
    cancelAnimationFrame(raf);
    canvas.remove();
    stopActive = null;
  };
  stopActive = stop;

  const draw = (now: number) => {
    const t = (now - start) / 1000;

    // 尾迹：把上一帧的像素慢慢擦掉（destination-out），粒子用 lighter 叠加。
    ctx.globalCompositeOperation = "destination-out";
    ctx.fillStyle = "rgba(0,0,0,0.24)";
    ctx.fillRect(0, 0, W, H);
    ctx.globalCompositeOperation = "lighter";

    for (let i = 0; i < bursts.length; i++) {
      const b = bursts[i];
      if (b.at < 0) continue;
      if (t >= b.at) {
        b.at = -1; // 这一朵已经炸过
        const hue = Math.random() * 360;
        const n = 34 + Math.floor(Math.random() * 22);
        for (let k = 0; k < n; k++) {
          const a = Math.random() * Math.PI * 2;
          const s = 60 + Math.random() * 220;
          sparks.push({
            x0: b.x,
            y0: b.y,
            vx: Math.cos(a) * s,
            vy: Math.sin(a) * s,
            born: t,
            life: 0.8 + Math.random() * 0.5,
            hue: hue + Math.random() * 40 - 20,
            r: 1 + Math.random(),
          });
        }
      }
    }

    for (const p of textParticles) {
      const lt = t - p.delay;
      if (lt < 0) continue;
      let x: number;
      let y: number;
      let alpha: number;
      if (lt < 0.45) {
        // 第一阶段：从点击点炸开
        const e = 1 - Math.pow(1 - lt / 0.45, 2);
        x = cx + p.vx * e * 0.45;
        y = cy + p.vy * e * 0.45;
        alpha = 1;
      } else if (lt < 1.35) {
        // 第二阶段：收拢成「2027」
        const k = (lt - 0.45) / 0.9;
        const e = k < 0.5 ? 4 * k * k * k : 1 - Math.pow(-2 * k + 2, 3) / 2;
        const fx = cx + p.vx * 0.45;
        const fy = cy + p.vy * 0.45;
        x = fx + (cx + p.ox - fx) * e;
        y = fy + (cy + p.oy - fy) * e;
        alpha = 1;
      } else if (lt < 2.4) {
        // 第三阶段：停在字上闪烁、淡出
        const k = (lt - 1.35) / 1.05;
        x = cx + p.ox;
        y = cy + p.oy;
        alpha = (1 - k) * (0.72 + 0.28 * Math.sin(lt * 30 + p.ox));
      } else {
        continue;
      }
      ctx.fillStyle = `hsla(${p.hue}, 95%, 66%, ${Math.max(0, Math.min(1, alpha))})`;
      ctx.beginPath();
      ctx.arc(x, y, p.r, 0, Math.PI * 2);
      ctx.fill();
    }

    for (const s of sparks) {
      const lt = t - s.born;
      if (lt < 0 || lt > s.life) continue;
      const k = lt / s.life;
      const x = s.x0 + s.vx * lt;
      const y = s.y0 + s.vy * lt + 180 * lt * lt;
      ctx.fillStyle = `hsla(${s.hue}, 95%, 68%, ${Math.max(0, 1 - k)})`;
      ctx.beginPath();
      ctx.arc(x, y, s.r, 0, Math.PI * 2);
      ctx.fill();
    }

    if (t < 3.0) raf = requestAnimationFrame(draw);
    else stop();
  };
  raf = requestAnimationFrame(draw);
}

/** 挂上「点空白页面 → 放 2027 烟花」的监听；返回卸载函数。 */
export function installFireworks2027(doc: Document = document): () => void {
  const onClick = (e: MouseEvent) => {
    if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
    if (!isBlankClickTarget(e.target)) return;
    launch(e.clientX, e.clientY);
  };
  doc.addEventListener("click", onClick, true);
  return () => doc.removeEventListener("click", onClick, true);
}

if (typeof document !== "undefined") {
  installFireworks2027(document);
}
