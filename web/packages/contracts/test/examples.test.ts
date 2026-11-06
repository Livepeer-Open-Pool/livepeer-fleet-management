// The Zod schemas must accept and reject exactly the examples the Go types do
// (contracts/contracts_test.go reads the same files).
import { readdirSync, readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import type { z } from "zod";
import * as contracts from "../src/index.ts";

const examplesDir = join(dirname(fileURLToPath(import.meta.url)), "../../../../contracts/examples");

// "usage-feed-page.empty.json" is an example of UsageFeedPage.
function schemaFor(file: string): z.ZodType {
  const prefix = file.split(".")[0] ?? "";
  const name = prefix
    .split("-")
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join("");
  const schema = (contracts as Record<string, unknown>)[name];
  if (schema === undefined) {
    throw new Error(`${file} names no known contract; name examples <contract>[.<case>].json`);
  }
  return schema as z.ZodType;
}

function read(kind: string, file: string): unknown {
  return JSON.parse(readFileSync(join(examplesDir, kind, file), "utf8"));
}

const valid = readdirSync(join(examplesDir, "valid")).filter((f) => f.endsWith(".json"));
const invalid = readdirSync(join(examplesDir, "invalid")).filter((f) => f.endsWith(".json"));

describe("valid examples", () => {
  it.each(valid)("%s parses to the same document", (file) => {
    const document = read("valid", file);
    expect(schemaFor(file).parse(document)).toEqual(document);
  });
});

describe("invalid examples", () => {
  it.each(invalid)("%s is refused", (file) => {
    expect(schemaFor(file).safeParse(read("invalid", file)).success).toBe(false);
  });
});
