import { execFileSync } from "node:child_process";
import { existsSync, readFileSync } from "node:fs";
import path from "node:path";

const ROOT_DIR = path.resolve(__dirname, "../..");
const REQUIRED_KEYS = [
  "TENANT_ID",
  "REGION_ID",
  "DEVICE_ID_HASH",
  "RESULT_ID",
  "COMMAND_ID",
  "RULE_ID",
] as const;
const OPTIONAL_KEYS = ["EVENT_ID", "ACTION_ID", "TRACE_ID", "AUDIT_RESOURCE"] as const;
const SAFE_VALUE = /^[A-Za-z0-9][A-Za-z0-9._:/@+-]*$/;

function parseValue(raw: string, file: string, lineNumber: number): string {
  const value = raw.trim();
  let parsed: string;
  if (value.startsWith("'")) {
    if (!/^'[^']*'$/.test(value)) {
      throw new Error(`${file}:${lineNumber} 单引号值格式无效`);
    }
    parsed = value.slice(1, -1);
  } else if (value.startsWith('"')) {
    try {
      const decoded: unknown = JSON.parse(value);
      if (typeof decoded !== "string") throw new Error("not a string");
      parsed = decoded;
    } catch {
      throw new Error(`${file}:${lineNumber} 双引号值格式无效`);
    }
  } else {
    parsed = value;
  }
  if (!SAFE_VALUE.test(parsed)) {
    throw new Error(`${file}:${lineNumber} 值为空或含未允许字符`);
  }
  return parsed;
}

function parseJourneyEnv(file: string): Record<string, string> {
  const values: Record<string, string> = {};
  const lines = readFileSync(file, "utf8").split(/\r?\n/);
  lines.forEach((line, index) => {
    const trimmed = line.trim();
    if (!trimmed || trimmed.startsWith("#")) return;
    const match = /^(?:export\s+)?([A-Z][A-Z0-9_]*)=(.*)$/.exec(trimmed);
    if (!match) throw new Error(`${file}:${index + 1} 不是严格的 KEY=VALUE 行`);
    const key = match[1].replace(/^(?:E2E_|JOURNEY_)/, "");
    const value = parseValue(match[2], file, index + 1);
    if (values[key] && values[key] !== value) {
      throw new Error(`${file}:${index + 1} ${key} 的前缀与普通形式冲突`);
    }
    values[key] = value;
  });
  for (const key of REQUIRED_KEYS) {
    if (!values[key]) throw new Error(`${file} 缺少必需关联标识 ${key}`);
  }
  return values;
}

export default async function globalSetup() {
  const configured = process.env.JOURNEY_ENV;
  const journeyEnv = configured
    ? path.resolve(ROOT_DIR, configured)
    : path.join(ROOT_DIR, ".artifacts", "e2e", "journey.env");

  if (!existsSync(journeyEnv)) {
    execFileSync("make", ["smoke"], {
      cwd: ROOT_DIR,
      env: { ...process.env, JOURNEY_ENV: journeyEnv },
      stdio: "inherit",
      timeout: 30 * 60_000,
    });
  }
  if (!existsSync(journeyEnv)) {
    throw new Error(`make smoke 结束后仍未生成 ${journeyEnv}`);
  }

  const values = parseJourneyEnv(journeyEnv);
  for (const key of [...REQUIRED_KEYS, ...OPTIONAL_KEYS]) {
    if (values[key]) process.env[`WEB_JOURNEY_${key}`] = values[key];
  }
  process.env.WEB_JOURNEY_ENV_FILE = journeyEnv;
}
