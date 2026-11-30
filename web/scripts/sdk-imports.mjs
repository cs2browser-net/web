import { readdirSync, readFileSync, writeFileSync } from "node:fs";

const dir = new URL("../src/lib/sdk/", import.meta.url);
for (const name of readdirSync(dir)) {
    const file = new URL(name, dir);
    const src = readFileSync(file, "utf8");
    writeFileSync(file, src.replace(/(from "\.\/[\w-]+)\.js"/g, '$1"'));
}
