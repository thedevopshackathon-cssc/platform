import { existsSync, readFileSync, readdirSync, statSync } from 'node:fs';
import { extname, join, relative, sep } from 'node:path';
import type { Plugin, ResolvedConfig } from 'vite';
import { loadEventConfig } from '@hackathon/config';
import { loadTheme, themeToCss } from '@hackathon/theme';

type Options = {
  repoRoot: string;
  // The browser tab title, for example "Portal".
  title: string;
};

const virtualModuleId = 'virtual:app-theme';
const resolvedVirtualModuleId = `\0${virtualModuleId}`;

const mimeTypes: Record<string, string> = {
  '.svg': 'image/svg+xml',
  '.png': 'image/png',
  '.webp': 'image/webp',
  '.woff2': 'font/woff2',
  '.jpg': 'image/jpeg',
};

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

// Gives an app the active theme: CSS variables and fonts in index.html, the theme's files at /theme/, and a small
// virtual module "virtual:app-theme" with the names an app shows (event name, logo file).
export function appKitPlugin(options: Options): Plugin
{
  const eventPath = join(options.repoRoot, 'config', 'event.yaml');
  const themesDirectory = join(options.repoRoot, 'themes');
  let viteConfig: ResolvedConfig;

  const compute = () =>
  {
    const event = loadEventConfig(eventPath);
    const themeName = process.env.HACKATHON_THEME ?? event.theme;

    return { event, themeName, theme: loadTheme(themesDirectory, themeName) };
  };

  return {
    name: 'hackathon-app-kit',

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

      const { event, theme } = compute();
      const data = {
        eventName: event.event.name,
        label: theme.label,
        brandLine: theme.copy.brandLine,
        tagline: theme.tagline,
        committee: {
          name: event.event.committee.name,
          logo: event.event.committee.logo ?? '',
          logoAspect: event.event.committee.logoAspect ?? 2.2,
        },
        mesh: theme.assets.mesh,
        logo: theme.assets.logo,
        logoAspect: theme.assets.logoAspect,
        // The addresses in config/event.yaml are placeholders until the event is real: a stack can set its own at build time.
        urls: {
          site: process.env.HK_URL_SITE || event.urls.site,
          portal: process.env.HK_URL_PORTAL || event.urls.portal,
          leaderboard: process.env.HK_URL_LEADERBOARD || event.urls.leaderboard,
          // The WhatsApp group (links.community in config/event.yaml); empty hides the links to it.
          whatsapp: event.links.community || '',
        },
      };

      return `export default ${JSON.stringify(data)};`;
    },

    transformIndexHtml:
    {
      order: 'pre',
      handler(html)
      {
        const { event, themeName, theme } = compute();
        const base = viteConfig.base;
        const head = [
          `<title>${options.title} | ${event.event.name}</title>`,
          `<meta name="theme-color" content="${theme.tokens.color.bg}" />`,
          `<link rel="icon" type="${theme.assets.favicon.endsWith('.svg') ? 'image/svg+xml' : 'image/png'}" href="${base}theme/${theme.assets.favicon}" />`,
        ].join('\n    ');

        return html
          .replace('__THEME_NAME__', themeName)
          .replace('__THEME_MODE__', theme.mode)
          .replace('<!--head-meta-->', head)
          .replace('<!--theme-css-->', themeToCss(theme, base));
      },
    },

    // Dev server: serve the theme assets at /theme/ and the event's own images (the committee logo) at /event/.
    configureServer(server)
    {
      const eventAssets = join(options.repoRoot, 'config', 'assets');

      server.middlewares.use((
        request,
        response,
        next,
      ) =>
      {
        const url = (request.url ?? '').split('?')[0] ?? '';
        const eventPrefix = `${viteConfig.base}event/`;

        if (!url.startsWith(eventPrefix))
        {
          next();

          return;
        }

        const filePath = join(eventAssets, decodeURIComponent(url.slice(eventPrefix.length)));

        if (!filePath.startsWith(eventAssets) || !existsSync(filePath) || !statSync(filePath).isFile())
        {
          next();

          return;
        }

        response.setHeader('Content-Type', mimeTypes[extname(filePath)] ?? 'application/octet-stream');
        response.end(readFileSync(filePath));
      });

      const assetsDirectory = join(themesDirectory, compute().themeName, 'assets');
      const prefix = `${viteConfig.base}theme/`;

      server.middlewares.use((
        request,
        response,
        next,
      ) =>
      {
        const url = (request.url ?? '').split('?')[0] ?? '';

        if (!url.startsWith(prefix))
        {
          next();

          return;
        }

        const filePath = join(assetsDirectory, decodeURIComponent(url.slice(prefix.length)));

        if (!filePath.startsWith(assetsDirectory) || !existsSync(filePath) || !statSync(filePath).isFile())
        {
          next();

          return;
        }

        response.setHeader('Content-Type', mimeTypes[extname(filePath)] ?? 'application/octet-stream');
        response.end(readFileSync(filePath));
      });
    },

    // Production build: copy the theme's asset folder into dist/theme/.
    generateBundle()
    {
      const { event } = compute();
      const committeeLogo = event.event.committee.logo;
      const logoPath = committeeLogo ? join(options.repoRoot, 'config', 'assets', committeeLogo) : '';

      if (logoPath && existsSync(logoPath))
      {
        this.emitFile({ type: 'asset', fileName: `event/${committeeLogo}`, source: readFileSync(logoPath) });
      }

      const assetsDirectory = join(themesDirectory, compute().themeName, 'assets');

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
