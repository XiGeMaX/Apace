import { execFile } from "node:child_process";
import { mkdir, readFile, readdir, rm, writeFile } from "node:fs/promises";
import { dirname, join, resolve } from "node:path";
import { promisify } from "node:util";
import { fileURLToPath } from "node:url";

const execFileAsync = promisify(execFile);
const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const sourceDir = join(root, "source");
const exportDir = join(root, "exports");
const publicDir = resolve(root, "../../frontend/public");
const sizes = [16, 24, 32, 48, 64, 128, 256, 512, 1024];
const appIconSizes = [16, 32, 48, 64, 128, 256, 512, 1024];
const appIconDir = join(exportDir, "app-icons");
const pngSignature = Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]);
const mode = process.argv[2] ?? "--write";

const files = (await readdir(sourceDir))
  .filter((file) => file.endsWith(".svg") && !file.includes("@"))
  .sort();

if (!["--check", "--write"].includes(mode)) {
  throw new Error(`unsupported mode ${mode}; use --write or --check`);
}

function pngDimensions(buffer, label) {
  if (buffer.length < 24 || !buffer.subarray(0, 8).equals(pngSignature)) {
    throw new Error(`${label} is not a valid PNG`);
  }
  if (buffer.toString("ascii", 12, 16) !== "IHDR") {
    throw new Error(`${label} is missing a PNG IHDR chunk`);
  }
  return {
    width: buffer.readUInt32BE(16),
    height: buffer.readUInt32BE(20),
  };
}

function assertSquare(buffer, expected, label) {
  const { width, height } = pngDimensions(buffer, label);
  if (width !== expected || height !== expected) {
    throw new Error(`${label} is ${width}x${height}; expected ${expected}x${expected}`);
  }
}

async function rasterize(svgPath, size, outputPath) {
  const attempts = [
    ["sips", ["-s", "format", "png", "--resampleHeightWidth", `${size}`, `${size}`, svgPath, "--out", outputPath]],
    ["rsvg-convert", ["-w", `${size}`, "-h", `${size}`, "-o", outputPath, svgPath]],
    ["magick", ["-background", "none", svgPath, "-resize", `${size}x${size}`, outputPath]],
    ["convert", ["-background", "none", svgPath, "-resize", `${size}x${size}`, outputPath]],
  ];
  const failures = [];

  for (const [command, args] of attempts) {
    try {
      await execFileAsync(command, args, { maxBuffer: 1024 * 1024 });
      const image = await readFile(outputPath);
      assertSquare(image, size, outputPath);
      return;
    } catch (error) {
      failures.push(`${command}: ${error.message}`);
    }
  }

  throw new Error(`unable to rasterize ${svgPath}\n${failures.join("\n")}`);
}

function makeIco(images) {
  const header = Buffer.alloc(6);
  header.writeUInt16LE(0, 0);
  header.writeUInt16LE(1, 2);
  header.writeUInt16LE(images.length, 4);

  let offset = header.length + images.length * 16;
  const entries = [];
  const payloads = [];
  for (const { size, buffer } of images) {
    const entry = Buffer.alloc(16);
    entry.writeUInt8(size === 256 ? 0 : size, 0);
    entry.writeUInt8(size === 256 ? 0 : size, 1);
    entry.writeUInt8(0, 2);
    entry.writeUInt8(0, 3);
    entry.writeUInt16LE(1, 4);
    entry.writeUInt16LE(32, 6);
    entry.writeUInt32LE(buffer.length, 8);
    entry.writeUInt32LE(offset, 12);
    entries.push(entry);
    payloads.push(buffer);
    offset += buffer.length;
  }

  return Buffer.concat([header, ...entries, ...payloads]);
}

function makeIcns(records) {
  const chunks = records.map(({ type, buffer }) => {
    const header = Buffer.alloc(8);
    header.write(type, 0, 4, "ascii");
    header.writeUInt32BE(buffer.length + 8, 4);
    return Buffer.concat([header, buffer]);
  });
  const header = Buffer.alloc(8);
  header.write("icns", 0, 4, "ascii");
  header.writeUInt32BE(8 + chunks.reduce((total, chunk) => total + chunk.length, 0), 4);
  return Buffer.concat([header, ...chunks]);
}

async function readPngBySize(size) {
  const path = join(appIconDir, `apace-${size}.png`);
  const buffer = await readFile(path);
  assertSquare(buffer, size, path);
  return buffer;
}

async function validateIco(images) {
  const path = join(appIconDir, "apace.ico");
  const buffer = await readFile(path);
  if (
    buffer.length < 6 ||
    buffer.readUInt16LE(0) !== 0 ||
    buffer.readUInt16LE(2) !== 1 ||
    buffer.readUInt16LE(4) !== images.length
  ) {
    throw new Error(`${path} has an invalid ICO header`);
  }

  for (const [index, expected] of images.entries()) {
    const entryOffset = 6 + index * 16;
    const size = buffer.readUInt8(entryOffset) || 256;
    const length = buffer.readUInt32LE(entryOffset + 8);
    const offset = buffer.readUInt32LE(entryOffset + 12);
    if (size !== expected.size || offset + length > buffer.length) {
      throw new Error(`${path} has an invalid entry for ${expected.size}px`);
    }
    assertSquare(buffer.subarray(offset, offset + length), expected.size, `${path} ${expected.size}px`);
  }
}

async function validateIcns() {
  const path = join(appIconDir, "apace.icns");
  const buffer = await readFile(path);
  if (buffer.length < 8 || buffer.toString("ascii", 0, 4) !== "icns" || buffer.readUInt32BE(4) !== buffer.length) {
    throw new Error(`${path} has an invalid ICNS header`);
  }

  const records = new Map();
  for (let offset = 8; offset < buffer.length; ) {
    if (offset + 8 > buffer.length) {
      throw new Error(`${path} has a truncated ICNS record`);
    }
    const type = buffer.toString("ascii", offset, offset + 4);
    const length = buffer.readUInt32BE(offset + 4);
    if (length < 8 || offset + length > buffer.length) {
      throw new Error(`${path} has an invalid ${type} record`);
    }
    records.set(type, buffer.subarray(offset + 8, offset + length));
    offset += length;
  }

  const expectedTypes = ["icp4", "icp5", "icp6", "ic07", "ic08", "ic09", "ic10", "ic11", "ic12", "ic13", "ic14"];
  for (const type of expectedTypes) {
    if (!records.has(type)) {
      throw new Error(`${path} is missing the ${type} record`);
    }
  }
}

async function checkGeneratedAssets() {
  for (const file of files) {
    const name = file.replace(/\.svg$/, "");
    for (const size of sizes) {
      const path = join(exportDir, name, `${name}-${size}.svg`);
      const svg = await readFile(path, "utf8");
      if (!svg.includes(`width="${size}"`) || !svg.includes(`height="${size}"`)) {
        throw new Error(`${path} does not declare ${size}x${size}`);
      }
    }
    await readFile(join(exportDir, name, `${name}.svg`), "utf8");
  }

  const images = [];
  for (const size of appIconSizes) {
    images.push({ size, buffer: await readPngBySize(size) });
  }
  await validateIco(images.filter(({ size }) => size <= 256));
  await validateIcns();
  assertSquare(await readFile(join(publicDir, "favicon-16.png")), 16, "frontend/public/favicon-16.png");
  assertSquare(await readFile(join(publicDir, "favicon-32.png")), 32, "frontend/public/favicon-32.png");
  assertSquare(await readFile(join(publicDir, "apple-touch-icon.png")), 180, "frontend/public/apple-touch-icon.png");
  if (!(await readFile(join(publicDir, "favicon.ico"))).equals(await readFile(join(appIconDir, "apace.ico")))) {
    throw new Error("frontend/public/favicon.ico is out of sync with the application ICO");
  }
  await readFile(join(publicDir, "favicon.svg"));
  await readFile(join(publicDir, "apace-logo.svg"));

  for (const arch of ["386", "amd64", "arm64"]) {
    const resource = await readFile(resolve(root, `../../cmd/apace-desktop/rsrc_windows_${arch}.syso`));
    if (resource.length === 0) {
      throw new Error(`Windows resource for ${arch} is empty`);
    }
  }
}

if (mode === "--check") {
  await checkGeneratedAssets();
  console.log("Verified logo exports and native app icons.");
  process.exit(0);
}

await rm(join(exportDir, "apace-logo"), { recursive: true, force: true });
await rm(join(exportDir, "app-icons"), { recursive: true, force: true });
await rm(join(exportDir, "manifest.json"), { force: true });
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
      small.replace("<svg ", '<svg width="64" height="64" '),
    );
  }
}

await mkdir(appIconDir, { recursive: true });
const appImages = [];
for (const size of appIconSizes) {
  const outputPath = join(appIconDir, `apace-${size}.png`);
  await rasterize(join(exportDir, "apace-logo", `apace-logo-${size}.svg`), size, outputPath);
  appImages.push({ size, buffer: await readFile(outputPath) });
}

const icoImages = appImages.filter(({ size }) => size <= 256);
await writeFile(join(appIconDir, "apace.ico"), makeIco(icoImages));
await validateIco(icoImages);

const icnsRecords = [
  { type: "icp4", size: 16 },
  { type: "icp5", size: 32 },
  { type: "icp6", size: 64 },
  { type: "ic07", size: 128 },
  { type: "ic08", size: 256 },
  { type: "ic09", size: 512 },
  { type: "ic10", size: 1024 },
  { type: "ic11", size: 32 },
  { type: "ic12", size: 64 },
  { type: "ic13", size: 256 },
  { type: "ic14", size: 512 },
].map(({ type, size }) => ({ type, buffer: appImages.find((image) => image.size === size).buffer }));
await writeFile(join(appIconDir, "apace.icns"), makeIcns(icnsRecords));
await validateIcns();

const appleTouchIcon = join(publicDir, "apple-touch-icon.png");
let appleTouchSource = join(sourceDir, "apace-logo@bleed.svg");
try {
  await readFile(appleTouchSource);
} catch {
  appleTouchSource = join(exportDir, "apace-logo", "apace-logo.svg");
}
await rasterize(appleTouchSource, 180, appleTouchIcon);
await writeFile(join(publicDir, "favicon.ico"), await readFile(join(appIconDir, "apace.ico")));
await writeFile(join(publicDir, "favicon-16.png"), await readFile(join(appIconDir, "apace-16.png")));
await writeFile(join(publicDir, "favicon-32.png"), await readFile(join(appIconDir, "apace-32.png")));

await writeFile(
  join(exportDir, "manifest.json"),
  `${JSON.stringify(
    {
      product: "Apace",
      logo: "apace-logo",
      design: "Manifold / 四路",
      generatedFrom: "brand/logo/scripts/build_identity.py",
      sizes,
      appIcons: {
        directory: "brand/logo/exports/app-icons",
        pngSizes: appIconSizes,
        windows: "apace.ico",
        macos: "apace.icns",
        runtime: "apace-512.png",
      },
      consumers: [
        "cmd/apace-desktop/main.go",
        "cmd/apace-desktop/rsrc_windows_386.syso",
        "cmd/apace-desktop/rsrc_windows_amd64.syso",
        "cmd/apace-desktop/rsrc_windows_arm64.syso",
        "scripts/package-release.sh",
        ".github/scripts/package-fnos.sh",
        "frontend/public/apace-logo.svg",
        "frontend/public/favicon.svg",
        "frontend/public/favicon.ico",
        "frontend/public/favicon-16.png",
        "frontend/public/favicon-32.png",
        "frontend/public/apple-touch-icon.png",
      ],
      palette: {
        routeBlue: "#2367c9",
        signalTeal: "#087a5b",
        ink: "#17232c",
        ground: "#e9eef1",
        surface: "#ffffff",
        darkMark: "#6ea8ff",
        darkInk: "#edf3f6",
      },
      identity: "brand/logo/exports/identity",
    },
    null,
    2,
  )}\n`,
);

await checkGeneratedAssets();
console.log(`Exported ${files.length} logo at ${sizes.join(", ")} px plus native app icons.`);
