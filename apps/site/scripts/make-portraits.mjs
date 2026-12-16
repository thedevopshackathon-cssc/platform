// Turns the two pencil drawings in themes/Art (dark lines on paper) into line art with a
// transparent background, so the site can paint them in the accent colour and reveal them
// with the cursor. Run it again whenever a drawing changes:
//   pnpm --filter @hackathon/site exec node scripts/make-portraits.mjs
import { resolve } from 'node:path';
import sharp from 'sharp';

const repoRoot = resolve(import.meta.dirname, '../../..');
const artDirectory = resolve(repoRoot, 'themes/Art');
const outDirectory = resolve(repoRoot, 'themes/gotham/assets');

const jobs = [
  { source: 'gemini_bat.jpeg', output: 'portrait-left.webp' },
  { source: 'gemini_jk.jpeg', output: 'portrait-right.webp' },
];

// Output shape: 3 wide by 4 tall, so CSS can size it with a fixed aspect ratio.
const outputWidth = 660;
const outputHeight = 880;

for (const job of jobs)
{
  // Step 1: grey, stretch the contrast so the paper is white, then crop off the
  // spine shadow on the left and the page edges.
  const meta = await sharp(resolve(artDirectory, job.source)).metadata();
  const cropLeft = Math.round(meta.width * 0.09);
  const cropTop = Math.round(meta.height * 0.02);
  const cropWidth = meta.width - cropLeft - Math.round(meta.width * 0.02);
  const cropHeight = Math.min(meta.height - cropTop - Math.round(meta.height * 0.02), Math.round(cropWidth * (4 / 3)));

  const { data, info } = await sharp(resolve(artDirectory, job.source))
    .extract({ left: cropLeft, top: cropTop, width: cropWidth, height: cropHeight })
    .grayscale()
    .normalise()
    .resize({ width: outputWidth, height: outputHeight, fit: 'cover', position: 'top' })
    .raw()
    .toBuffer({ resolveWithObject: true });

  // Step 2: darkness becomes opacity. Paper turns fully transparent, ink fully solid.
  // The lowest 18 percent fades out so the shoulders dissolve instead of ending in a hard edge.
  const rgba = Buffer.alloc(info.width * info.height * 4);

  for (let row = 0; row < info.height; row += 1)
  {
    const fade = Math.min(1, (info.height - row) / (info.height * 0.18));

    for (let col = 0; col < info.width; col += 1)
    {
      const grey = data[row * info.width + col];
      const ink = Math.max(0, Math.min(1, (232 - grey) / (232 - 90)));
      const at = (row * info.width + col) * 4;

      rgba[at] = 255;
      rgba[at + 1] = 255;
      rgba[at + 2] = 255;
      rgba[at + 3] = Math.round(ink ** 0.85 * fade * 255);
    }
  }

  await sharp(rgba, { raw: { width: info.width, height: info.height, channels: 4 } })
    .webp({ quality: 70, alphaQuality: 70 })
    .toFile(resolve(outDirectory, job.output));

  console.log(`${job.source} -> ${job.output} (${meta.width}x${meta.height})`);
}
