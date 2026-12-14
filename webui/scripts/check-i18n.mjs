import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const translationsDir = path.resolve(__dirname, "../src/lib/i18n/translations");

const flattenKeys = (obj, prefix = "") => {
  const keys = [];
  for (const [key, value] of Object.entries(obj)) {
    const fullKey = prefix ? `${prefix}.${key}` : key;
    if (value && typeof value === "object" && !Array.isArray(value)) {
      keys.push(...flattenKeys(value, fullKey));
    } else {
      keys.push(fullKey);
    }
  }
  return keys;
};

const files = fs
  .readdirSync(translationsDir)
  .filter((f) => f.endsWith(".json"))
  .sort();

if (!files.includes("en.json")) {
  console.error("Missing base translation file en.json");
  process.exit(1);
}

const enData = JSON.parse(
  fs.readFileSync(path.join(translationsDir, "en.json"), "utf8"),
);
const enKeys = new Set(flattenKeys(enData));

let hasErrors = false;
for (const file of files) {
  const fullPath = path.join(translationsDir, file);
  try {
    const data = JSON.parse(fs.readFileSync(fullPath, "utf8"));
    const keys = flattenKeys(data);
    const unknownKeys = keys.filter((k) => !enKeys.has(k));
    if (unknownKeys.length > 0) {
      console.warn(
        `[i18n] ${file} has ${unknownKeys.length} extra key(s) not in en.json`,
      );
    }
  } catch (err) {
    console.error(`[i18n] Failed to parse ${file}:`, err);
    hasErrors = true;
  }
}

if (hasErrors) {
  process.exit(1);
}

console.log(
  `[i18n] Verified ${files.length} locale files (${enKeys.size} base keys in en.json).`,
);
