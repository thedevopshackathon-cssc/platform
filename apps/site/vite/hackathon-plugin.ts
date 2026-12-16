import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { extname, join, relative, sep } from 'node:path';
import type { Plugin, ResolvedConfig } from 'vite';
import { loadEventConfig } from '@hackathon/config';
import { buildSiteData, loadTheme, themeToCss, type SiteData } from '@hackathon/theme';

type PluginOptions = {
  repoRoot: string;
};

const photoExtensions = ['.jpg', '.jpeg', '.png', '.webp', '.avif'];
// The photos live in CSSC_PHOTOS at the repository root; they are published at <base>/event/cssc-photos/.
const photosFolder = 'cssc-photos';
const photosSourceFolder = 'CSSC_PHOTOS';

const virtualModuleId = 'virtual:site-data';
const resolvedVirtualModuleId = `\0${virtualModuleId}`;

const mimeTypes: Record<string, string> = {
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.jpg': 'image/jpeg',
  '.woff2': 'font/woff2',
  '.webp': 'image/webp',
  '.jpeg': 'image/jpeg',
  '.avif': 'image/avif',
};

// Collects every file under a folder, as paths relative to it.
function listFiles(directory: string): string[]
{
  const found: string[] = [];

  for (const entry of readdirSync(directory))
  {
    const fullPath = join(directory, entry);

    if (statSync(fullPath).isDirectory())
    {
      found.push(...listFiles(fullPath).map((child) => join(entry, child)));
    }
    else
    {
      found.push(entry);
    }
  }

  return found;
}

function escapeHtml(value: string): string
{
  return value.replace(/&/g, '&amp;').replace(/"/g, '&quot;').replace(/</g, '&lt;');
}

// Connects the static site to config/event.yaml and the active theme pack:
//   - serves them to the app as the virtual module "virtual:site-data"
//   - puts the theme CSS variables and page metadata into index.html
//   - publishes the theme's asset folder at <base>/theme/
// HACKATHON_THEME=<name> overrides the theme chosen in event.yaml, which is how
// CI proves that any pack builds.
export function hackathonPlugin(options: PluginOptions): Plugin
{
  const eventPath = join(options.repoRoot, 'config', 'event.yaml');
  const themesDirectory = join(options.repoRoot, 'themes');
  const eventAssetsDirectory = join(options.repoRoot, 'config', 'assets');
  const photosDirectory = join(options.repoRoot, photosSourceFolder);
  let viteConfig: ResolvedConfig;

  // Photos for the About CSSC gallery, sorted by file name.
  const listPhotos = (): string[] => existsSync(photosDirectory)
    ? readdirSync(photosDirectory).filter((name) => photoExtensions.includes(extname(name).toLowerCase())).sort((
      first,
      second,
    ) => first.localeCompare(second, undefined, { numeric: true }))
    : [];
  let cached: { data: SiteData; themeName: string } | null = null;

  const compute = (): { data: SiteData; themeName: string } =>
  {
    if (!cached)
    {
      const event = loadEventConfig(eventPath);
      const themeName = process.env.HACKATHON_THEME ?? event.theme;
      const theme = loadTheme(themesDirectory, themeName);

      const photoStems = listPhotos().map((name) => name.slice(0, name.length - extname(name).length));

      cached = { data: { ...buildSiteData(event, theme, new Date()), aboutPhotos: photoStems }, themeName };
    }

    return cached;
  };

  return {
    name: 'hackathon-site-data',

    configResolved(resolved)
    {
      viteConfig = resolved;
    },

    resolveId(id)
    {
      return id === virtualModuleId ? resolvedVirtualModuleId : undefined;
    },

    load(id)
    {
      if (id !== resolvedVirtualModuleId)
      {
        return undefined;
      }

      this.addWatchFile(eventPath);

      return `export default ${JSON.stringify(compute().data)};`;
    },

    // Fill index.html: theme variables, metadata, and the splash switch.
    transformIndexHtml:
    {
      order: 'pre',
      handler(html)
      {
        const { data, themeName } = compute();
        const theme = loadTheme(themesDirectory, themeName);
        const base = viteConfig.base;
        const siteUrl = data.event.urls.site.endsWith('/') ? data.event.urls.site : `${data.event.urls.site}/`;
        const displayFont = theme.fonts.find((font) => font.family.toLowerCase().includes('display'));

        const head = [
          `<title>${escapeHtml(data.pageTitle)}</title>`,
          `<meta name="description" content="${escapeHtml(data.theme.description)}" />`,
          `<meta name="theme-color" content="${theme.tokens.color.bg}" />`,
          `<link rel="canonical" href="${siteUrl}" />`,
          `<link rel="icon" type="${theme.assets.favicon.endsWith('.svg') ? 'image/svg+xml' : 'image/png'}" href="${base}theme/${theme.assets.favicon}" />`,
          `<meta property="og:type" content="website" />`,
          `<meta property="og:title" content="${escapeHtml(data.pageTitle)}" />`,
          `<meta property="og:description" content="${escapeHtml(data.theme.description)}" />`,
          `<meta property="og:url" content="${siteUrl}" />`,
          `<meta property="og:image" content="${siteUrl}theme/${theme.assets.social}" />`,
          `<meta name="twitter:card" content="summary_large_image" />`,
          displayFont
            ? `<link rel="preload" as="font" type="font/woff2" crossorigin href="${base}theme/fonts/${displayFont.file}" />`
            : '',
        ].join('\n    ');

        const css = themeToCss(theme, base);

        return html
          .replace('__THEME_NAME__', themeName)
          .replace('__THEME_MODE__', theme.mode)
          .replace('__SPLASH__', data.theme.effects.splash ? 'on' : 'off')
          .replace('<!--head-meta-->', head)
          .replace('<!--theme-css-->', css);
      },
    },

    // Dev server: serve the theme assets at <base>/theme/ and reload on edits.
    configureServer(server)
    {
      const themeName = compute().themeName;
      const assetsDirectory = join(themesDirectory, themeName, 'assets');
      const prefix = `${viteConfig.base}theme/`;
      const eventPrefix = `${viteConfig.base}event/`;

      server.watcher.add([eventPath, join(themesDirectory, themeName), photosDirectory]);

      const onPhotosChanged = (changedPath: string): void =>
      {
        if (changedPath.startsWith(photosDirectory))
        {
          cached = null;

          const module = server.moduleGraph.getModuleById(resolvedVirtualModuleId);

          if (module)
          {
            server.moduleGraph.invalidateModule(module);
          }

          server.ws.send({ type: 'full-reload' });
        }
      };

      server.watcher.on('add', onPhotosChanged);
      server.watcher.on('unlink', onPhotosChanged);

      server.watcher.on(
'change',
(changedPath) =>
      {
        if (changedPath === eventPath || changedPath.startsWith(join(themesDirectory, themeName)))
        {
          cached = null;

          const module = server.moduleGraph.getModuleById(resolvedVirtualModuleId);

          if (module)
          {
            server.moduleGraph.invalidateModule(module);
          }

          server.ws.send({ type: 'full-reload' });
        }
      }
);

      server.middlewares.use((
        request,
        response,
        next,
      ) =>
      {
        const url = (request.url ?? '').split('?')[0] ?? '';

        const isEvent = url.startsWith(eventPrefix);

        if (!url.startsWith(prefix) && !isEvent)
        {
          next();

          return;
        }

        const baseDirectory = isEvent ? eventAssetsDirectory : assetsDirectory;
        const relativeUrl = decodeURIComponent(url.slice((isEvent ? eventPrefix : prefix).length));
        let filePath = join(baseDirectory, relativeUrl);

        // In production photos are resized webp files; in dev serve the original with the same name.
        if (isEvent && relativeUrl.startsWith(`${photosFolder}/`))
        {
          const stem = relativeUrl.slice(photosFolder.length + 1).replace(/\.webp$/, '');
          const original = listPhotos().find((name) => name.slice(0, name.length - extname(name).length) === stem);

          filePath = original ? join(photosDirectory, original) : filePath;
        }

        if ((!filePath.startsWith(baseDirectory) && !filePath.startsWith(photosDirectory)) || !existsSync(filePath) || !statSync(filePath).isFile())
        {
          next();

          return;
        }

        response.setHeader('Content-Type', mimeTypes[extname(filePath)] ?? 'application/octet-stream');
        response.end(readFileSync(filePath));
      });
    },

    // Production build: copy the theme's asset folder into dist/theme/.
    async generateBundle()
    {
      if (viteConfig.build.ssr)
      {
        return;
      }

      const assetsDirectory = join(themesDirectory, compute().themeName, 'assets');

      if (existsSync(eventAssetsDirectory))
      {
        for (const file of listFiles(eventAssetsDirectory))
        {
          // Raw photos are never published; resized copies are emitted below.
          if (file.startsWith(photosFolder))
          {
            continue;
          }

          this.emitFile({
            type: 'asset',
            fileName: `event/${file.split(sep).join('/')}`,
            source: readFileSync(join(eventAssetsDirectory, file)),
          });
        }
      }

      const photos = listPhotos();

      if (photos.length > 0)
      {
        const { default: sharp } = await import('sharp');

        for (const name of photos)
        {
          const stem = name.slice(0, name.length - extname(name).length);
          const resized = await sharp(join(photosDirectory, name))
            .rotate()
            .resize({ width: 1600, withoutEnlargement: true })
            .webp({ quality: 80 })
            .toBuffer();

          this.emitFile({ type: 'asset', fileName: `event/${photosFolder}/${stem}.webp`, source: resized });
        }
      }

      for (const file of listFiles(assetsDirectory))
      {
        this.emitFile({
          type: 'asset',
          fileName: `theme/${relative(assetsDirectory, join(assetsDirectory, file)).split(sep).join('/')}`,
          source: readFileSync(join(assetsDirectory, file)),
        });
      }
    },
  };
}
