import { mkdir, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const sourceDir = join(root, "source");
const exportDir = join(root, "exports");
const publicDir = resolve(root, "../../frontend/public");
const sizes = [16, 24, 32, 48, 64, 128, 256, 512, 1024];

const files = (await readdir(sourceDir))
  .filter((file) => file.endsWith(".svg") && !file.includes("@"))
  .sort();

await rm(exportDir, { recursive: true, force: true });
await mkdir(exportDir, { recursive: true });

for (const file of files) {
  const name = file.replace(/\.svg$/, "");
  const master = await readFile(join(sourceDir, file), "utf8");
  const smallPath = join(sourceDir, `${name}@16.svg`);
  let small = master;
  try {
    small = await readFile(smallPath, "utf8");
  } catch {
    // A separate 16px source is optional.
  }

  const outDir = join(exportDir, name);
  await mkdir(outDir, { recursive: true });

  for (const size of sizes) {
    const art = size === 16 ? small : master;
    const withSize = art
      .replace("<svg ", `<svg width="${size}" height="${size}" `)
      .replace(/<title[^>]*>.*?<\/title>/, size === 16 ? `<title>${name} small</title>` : `<title>${name}</title>`);
    await writeFile(join(outDir, `${name}-${size}.svg`), withSize);
  }

  const masterWithSize = master.replace("<svg ", '<svg width="1024" height="1024" ');
  await writeFile(join(outDir, `${name}.svg`), masterWithSize);

  if (name === "apace-logo") {
    await mkdir(publicDir, { recursive: true });
    await writeFile(join(publicDir, "apace-logo.svg"), masterWithSize);
    await writeFile(
      join(publicDir, "favicon.svg"),
      master.replace("<svg ", '<svg width="64" height="64" '),
    );
  }
}

await writeFile(
  join(exportDir, "manifest.json"),
  `${JSON.stringify(
    {
      product: "Apace",
      logo: "apace-logo",
      design: "Signal Ledger",
      generatedFrom: "brand/logo/source",
      sizes,
      consumers: [
        "frontend/public/apace-logo.svg",
        "frontend/public/favicon.svg",
      ],
      palette: {
        ink: "#102a32",
        ivory: "#f0f6f3",
        teal: "#087f75",
      },
    },
    null,
    2,
  )}\n`,
);

console.log(`Exported ${files.length} logo at ${sizes.join(", ")} px.`);
